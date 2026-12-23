package controller

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
	"agentrelay/internal/wsutil"
)

// Client maintains a paired WebSocket session to a target agent through the relay.
type Client struct {
	mu           sync.Mutex
	conn         *wsutil.Conn
	done         chan struct{}
	target       protocol.PairOKPayload
	profile      Profile
	seq          atomic.Uint64
	manualClose  bool
	onDisconnect func(reason string)

	pendMu  sync.Mutex
	pending map[string]chan protocol.Envelope
}

// SetOnDisconnect registers a callback invoked when the remote session ends unexpectedly
// (including when the target machine kicks or disconnects).
func (c *Client) SetOnDisconnect(fn func(reason string)) {
	c.mu.Lock()
	c.onDisconnect = fn
	c.mu.Unlock()
}

// New creates a new un-connected controller Client.
func New() *Client {
	return &Client{
		pending: make(map[string]chan protocol.Envelope),
	}
}

// Connect pairs with the target machine using the given profile.
func (c *Client) Connect(ctx context.Context, p Profile) (protocol.PairOKPayload, error) {
	c.Close()

	if strings.TrimSpace(p.Server) == "" {
		return protocol.PairOKPayload{}, errors.New("server URL is required")
	}
	id := protocol.NormalizeDeviceID(p.DeviceID)
	if err := protocol.ValidateDeviceID(id); err != nil {
		return protocol.PairOKPayload{}, fmt.Errorf("invalid pairing ID: %w", err)
	}
	code := protocol.NormalizeAccessCode(p.AccessCode)
	if code == "" {
		return protocol.PairOKPayload{}, errors.New("access code is required")
	}
	if p.ClientName == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			p.ClientName = h
		} else {
			p.ClientName = "agentrelay-ctrl"
		}
	}

	wsURL := normalizeCtrlURL(p.Server)
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: p.InsecureTLS,
		},
	}
	if err := netutil.ConfigureWSDialer(&dialer, netutil.OutboundOptions{
		ProxyMode: p.ProxyMode,
		ProxyURL:  p.ProxyURL,
		LocalAddr: p.LocalAddr,
	}); err != nil {
		return protocol.PairOKPayload{}, err
	}
	raw, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return protocol.PairOKPayload{}, fmt.Errorf("connect relay: %w", err)
	}
	conn := wsutil.Wrap(raw, protocol.MaxFrameBytes)

	// Step 1: pair_init
	initPayload, _ := protocol.MarshalPayload(protocol.PairInitPayload{
		DeviceID:   id,
		ClientName: p.ClientName,
		ServerKey:  p.ServerKey,
	})
	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypePairInit,
		Payload: initPayload,
	}); err != nil {
		_ = conn.Close()
		return protocol.PairOKPayload{}, err
	}

	// Step 2: challenge
	var chEnv protocol.Envelope
	if err := conn.ReadJSON(&chEnv); err != nil {
		_ = conn.Close()
		return protocol.PairOKPayload{}, err
	}
	if chEnv.Type == protocol.TypeError {
		_ = conn.Close()
		return protocol.PairOKPayload{}, errors.New(chEnv.Error)
	}
	if chEnv.Type != protocol.TypePairChallenge {
		_ = conn.Close()
		return protocol.PairOKPayload{}, fmt.Errorf("unexpected challenge message: %s", chEnv.Type)
	}
	var ch protocol.PairChallengePayload
	if err := json.Unmarshal(chEnv.Payload, &ch); err != nil {
		_ = conn.Close()
		return protocol.PairOKPayload{}, err
	}

	// Step 3: HMAC auth proof
	codeHash := protocol.ComputeCodeHash(id, code)
	proof := protocol.ComputeAuthProof(codeHash, ch.Nonce)
	authPayload, _ := protocol.MarshalPayload(protocol.PairAuthPayload{Proof: proof})
	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypePairAuth,
		Payload: authPayload,
	}); err != nil {
		_ = conn.Close()
		return protocol.PairOKPayload{}, err
	}

	// Step 4: wait for pair_ok (may block while target user confirms)
	var okEnv protocol.Envelope
	if err := conn.ReadJSON(&okEnv); err != nil {
		_ = conn.Close()
		return protocol.PairOKPayload{}, err
	}
	if okEnv.Type == protocol.TypeError {
		_ = conn.Close()
		return protocol.PairOKPayload{}, errors.New(okEnv.Error)
	}
	if okEnv.Type != protocol.TypePairOK {
		_ = conn.Close()
		return protocol.PairOKPayload{}, fmt.Errorf("unexpected pair response: %s", okEnv.Type)
	}
	var target protocol.PairOKPayload
	if err := json.Unmarshal(okEnv.Payload, &target); err != nil {
		_ = conn.Close()
		return protocol.PairOKPayload{}, err
	}

	done := make(chan struct{})
	conn.StartPinger(done)

	c.mu.Lock()
	c.conn = conn
	c.done = done
	c.target = target
	c.manualClose = false
	p.DeviceID = id
	p.AccessCode = code
	c.profile = p
	c.mu.Unlock()

	go c.readLoop(conn, done)
	return target, nil
}

// Connected reports whether a paired session is currently open.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

// Target returns the paired target info.
func (c *Client) Target() protocol.PairOKPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.target
}

// Close disconnects the current session intentionally (does not trigger unexpected disconnect callback).
func (c *Client) Close() {
	c.mu.Lock()
	conn := c.conn
	c.conn = nil
	if conn != nil {
		c.manualClose = true
	}
	c.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	c.failAllPending(errors.New("session closed"))
}

func (c *Client) readLoop(conn *wsutil.Conn, done chan struct{}) {
	var unpairReason string
	defer func() {
		close(done)
		c.mu.Lock()
		isCurrent := c.conn == conn
		if isCurrent {
			c.conn = nil
		}
		manual := c.manualClose
		cb := c.onDisconnect
		c.mu.Unlock()

		reason := localizeDisconnectReason(unpairReason)
		c.failAllPending(errors.New(reason))
		if isCurrent && !manual && cb != nil {
			cb(reason)
		}
	}()
	for {
		var msg protocol.Envelope
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		switch msg.Type {
		case protocol.TypeResp:
			c.pendMu.Lock()
			ch, ok := c.pending[msg.ID]
			if ok {
				delete(c.pending, msg.ID)
			}
			c.pendMu.Unlock()
			if ok {
				ch <- msg
			}
		case protocol.TypeUnpaired:
			unpairReason = msg.Error
			return
		}
	}
}

func localizeDisconnectReason(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "target user"), strings.Contains(s, "disconnected by target"):
		return "被控端已主动解除控制"
	case strings.Contains(s, "went offline"), strings.Contains(s, "offline"):
		return "被控端已离线，控制已解除"
	case raw != "":
		return "连接已解除：" + raw
	default:
		return "与被控端的连接已断开，控制已解除"
	}
}

func (c *Client) failAllPending(err error) {
	c.pendMu.Lock()
	p := c.pending
	c.pending = make(map[string]chan protocol.Envelope)
	c.pendMu.Unlock()
	for id, ch := range p {
		ch <- protocol.Envelope{Type: protocol.TypeResp, ID: id, Error: err.Error()}
	}
}

// Call invokes an RPC action on the paired target machine.
func (c *Client) Call(ctx context.Context, action string, reqPayload any, respOut any) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return errors.New("not connected to any target device")
	}

	raw, err := protocol.MarshalPayload(reqPayload)
	if err != nil {
		return err
	}
	id := fmt.Sprintf("r%d", c.seq.Add(1))
	ch := make(chan protocol.Envelope, 1)

	c.pendMu.Lock()
	c.pending[id] = ch
	c.pendMu.Unlock()

	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypeReq,
		ID:      id,
		Action:  action,
		Payload: raw,
	}); err != nil {
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return err
	}

	select {
	case resp := <-ch:
		if resp.Error != "" {
			return errors.New(resp.Error)
		}
		if respOut != nil && len(resp.Payload) > 0 {
			return json.Unmarshal(resp.Payload, respOut)
		}
		return nil
	case <-ctx.Done():
		_ = conn.WriteJSON(protocol.Envelope{
			Type: protocol.TypeCancel,
			ID:   id,
		})
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return ctx.Err()
	}
}

// SysInfo fetches remote target metadata.
func (c *Client) SysInfo(ctx context.Context) (protocol.SysInfoResp, error) {
	var out protocol.SysInfoResp
	err := c.Call(ctx, protocol.ActionSysInfo, nil, &out)
	return out, err
}

// Exec runs a command on the target machine.
func (c *Client) Exec(ctx context.Context, req protocol.ExecReq) (protocol.ExecResp, error) {
	var out protocol.ExecResp
	err := c.Call(ctx, protocol.ActionExec, req, &out)
	return out, err
}

// ListDir lists a remote directory.
func (c *Client) ListDir(ctx context.Context, path string) (protocol.ListDirResp, error) {
	var out protocol.ListDirResp
	err := c.Call(ctx, protocol.ActionListDir, protocol.ListDirReq{Path: path}, &out)
	return out, err
}

// Stat fetches metadata for a remote path.
func (c *Client) Stat(ctx context.Context, path string) (protocol.StatResp, error) {
	var out protocol.StatResp
	err := c.Call(ctx, protocol.ActionStatFile, protocol.StatReq{Path: path}, &out)
	return out, err
}

// ReadFile reads a slice of a remote file.
func (c *Client) ReadFile(ctx context.Context, req protocol.ReadFileReq) (protocol.ReadFileResp, error) {
	var out protocol.ReadFileResp
	err := c.Call(ctx, protocol.ActionReadFile, req, &out)
	return out, err
}

// WriteFile writes or appends UTF-8 text to a remote file.
func (c *Client) WriteFile(ctx context.Context, req protocol.WriteFileReq) (protocol.WriteFileResp, error) {
	var out protocol.WriteFileResp
	err := c.Call(ctx, protocol.ActionWriteFile, req, &out)
	return out, err
}

// Mkdir creates a remote directory.
func (c *Client) Mkdir(ctx context.Context, path string) (protocol.MkdirResp, error) {
	var out protocol.MkdirResp
	err := c.Call(ctx, protocol.ActionMkdir, protocol.MkdirReq{Path: path}, &out)
	return out, err
}

// Delete removes a remote file or directory (moves to Recycle Bin on supported Windows targets).
func (c *Client) Delete(ctx context.Context, path string, recursive bool) (protocol.DeleteResp, error) {
	return c.DeleteWithOptions(ctx, protocol.DeleteReq{Path: path, Recursive: recursive})
}

// DeleteWithOptions removes a remote file or directory with explicit options.
func (c *Client) DeleteWithOptions(ctx context.Context, req protocol.DeleteReq) (protocol.DeleteResp, error) {
	var out protocol.DeleteResp
	err := c.Call(ctx, protocol.ActionDeletePath, req, &out)
	return out, err
}

// UploadFile transfers a local file to the target with chunking and SHA-256 verification.
func (c *Client) UploadFile(ctx context.Context, localPath, remotePath string) (protocol.UploadCommitResp, error) {
	return c.UploadFileWithProgress(ctx, localPath, remotePath, nil)
}

// UploadFileWithProgress transfers a local file to the target with chunking, SHA-256 verification,
// cancellation (aborting the remote temp file), and per-chunk acknowledged progress callbacks.
func (c *Client) UploadFileWithProgress(ctx context.Context, localPath, remotePath string, onProgress func(sent, total int64)) (protocol.UploadCommitResp, error) {
	f, err := os.Open(localPath)
	if err != nil {
		return protocol.UploadCommitResp{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return protocol.UploadCommitResp{}, err
	}
	if info.IsDir() {
		return protocol.UploadCommitResp{}, fmt.Errorf("%q is a directory", localPath)
	}
	total := info.Size()

	var begin protocol.UploadBeginResp
	if err := c.Call(ctx, protocol.ActionUploadBegin, protocol.UploadBeginReq{
		Path:         remotePath,
		Size:         total,
		MkdirParents: true,
	}, &begin); err != nil {
		return protocol.UploadCommitResp{}, err
	}
	if onProgress != nil {
		onProgress(0, total)
	}

	chunkSize := begin.ChunkSize
	maxAllowed := protocol.DefaultChunkBytes
	if begin.Parallel {
		maxAllowed = protocol.FastChunkBytes
	}
	if chunkSize <= 0 || chunkSize > maxAllowed {
		chunkSize = maxAllowed
	}

	abort := func() {
		actx, acancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer acancel()
		_ = c.Call(actx, protocol.ActionUploadAbort, protocol.UploadAbortReq{
			TransferID: begin.TransferID,
		}, nil)
	}

	window := c.transferWindow()
	var sha string
	if begin.Parallel && window > 1 && total > int64(chunkSize) {
		// Pre-hash once locally so chunks can stream concurrently across the relay.
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			abort()
			return protocol.UploadCommitResp{}, err
		}
		sha = hex.EncodeToString(h.Sum(nil))

		var (
			sentBytes atomic.Int64
			firstErr  error
			errOnce   sync.Once
			wg        sync.WaitGroup
		)
		pctx, pcancel := context.WithCancel(ctx)
		defer pcancel()
		recordErr := func(e error) {
			if e == nil {
				return
			}
			errOnce.Do(func() {
				firstErr = e
				pcancel()
			})
		}

		numChunks := (total + int64(chunkSize) - 1) / int64(chunkSize)
		jobs := make(chan int64)
		workers := window
		if int64(workers) > numChunks {
			workers = int(numChunks)
		}
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				buf := make([]byte, chunkSize)
				for off := range jobs {
					if pctx.Err() != nil {
						return
					}
					want := int64(chunkSize)
					if off+want > total {
						want = total - off
					}
					n, rerr := f.ReadAt(buf[:want], off)
					if rerr != nil && !errors.Is(rerr, io.EOF) {
						recordErr(rerr)
						return
					}
					if err := c.Call(pctx, protocol.ActionUploadChunk, protocol.UploadChunkReq{
						TransferID: begin.TransferID,
						Offset:     off,
						DataBase64: base64.StdEncoding.EncodeToString(buf[:n]),
					}, nil); err != nil {
						recordErr(err)
						return
					}
					cur := sentBytes.Add(int64(n))
					if onProgress != nil {
						onProgress(cur, total)
					}
				}
			}()
		}

	feedUpload:
		for off := int64(0); off < total; off += int64(chunkSize) {
			select {
			case jobs <- off:
			case <-pctx.Done():
				break feedUpload
			}
		}
		close(jobs)
		wg.Wait()
		if firstErr != nil {
			abort()
			return protocol.UploadCommitResp{}, firstErr
		}
		if err := ctx.Err(); err != nil {
			abort()
			return protocol.UploadCommitResp{}, err
		}
	} else {
		buf := make([]byte, chunkSize)
		h := sha256.New()
		var offset int64
		for {
			if err := ctx.Err(); err != nil {
				abort()
				return protocol.UploadCommitResp{}, err
			}
			n, rerr := f.Read(buf)
			if n > 0 {
				chunk := buf[:n]
				_, _ = h.Write(chunk)
				if err := c.Call(ctx, protocol.ActionUploadChunk, protocol.UploadChunkReq{
					TransferID: begin.TransferID,
					Offset:     offset,
					DataBase64: base64.StdEncoding.EncodeToString(chunk),
				}, nil); err != nil {
					abort()
					return protocol.UploadCommitResp{}, err
				}
				offset += int64(n)
				if onProgress != nil {
					onProgress(offset, total)
				}
			}
			if errors.Is(rerr, io.EOF) {
				break
			}
			if rerr != nil {
				abort()
				return protocol.UploadCommitResp{}, rerr
			}
		}
		if err := ctx.Err(); err != nil {
			abort()
			return protocol.UploadCommitResp{}, err
		}
		sha = hex.EncodeToString(h.Sum(nil))
	}

	var committed protocol.UploadCommitResp
	if err := c.Call(ctx, protocol.ActionUploadCommit, protocol.UploadCommitReq{
		TransferID: begin.TransferID,
		SHA256:     sha,
	}, &committed); err != nil {
		abort()
		return protocol.UploadCommitResp{}, err
	}
	if onProgress != nil {
		onProgress(total, total)
	}
	return committed, nil
}

// DownloadFile transfers a remote file to localPath with chunking and SHA-256 verification.
func (c *Client) DownloadFile(ctx context.Context, remotePath, localPath string) (protocol.UploadCommitResp, error) {
	return c.DownloadFileWithProgress(ctx, remotePath, localPath, nil)
}

// DownloadFileWithProgress transfers a remote file to localPath with chunking, SHA-256 verification,
// cancellation (cleaning up the partial local file), and per-chunk progress callbacks.
func (c *Client) DownloadFileWithProgress(ctx context.Context, remotePath, localPath string, onProgress func(got, total int64)) (protocol.UploadCommitResp, error) {
	var begin protocol.DownloadBeginResp
	if err := c.Call(ctx, protocol.ActionDownloadBegin, protocol.DownloadBeginReq{
		Path: remotePath,
	}, &begin); err != nil {
		return protocol.UploadCommitResp{}, err
	}
	defer func() {
		ectx, ecancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer ecancel()
		_ = c.Call(ectx, protocol.ActionDownloadEnd, protocol.DownloadEndReq{
			TransferID: begin.TransferID,
		}, nil)
	}()

	if onProgress != nil {
		onProgress(0, begin.Size)
	}

	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return protocol.UploadCommitResp{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(localPath), ".agentrelay-dl-*")
	if err != nil {
		return protocol.UploadCommitResp{}, err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	var offset int64
	var remoteSHA string
	var gotSHA string

	chunkSize := begin.ChunkSize
	if chunkSize <= 0 {
		chunkSize = protocol.DefaultChunkBytes
	}
	window := c.transferWindow()

	if begin.Parallel && window > 1 && begin.Size > int64(chunkSize) {
		var (
			gotBytes atomic.Int64
			shaMu    sync.Mutex
			firstErr error
			errOnce  sync.Once
			wg       sync.WaitGroup
		)
		pctx, pcancel := context.WithCancel(ctx)
		defer pcancel()
		recordErr := func(e error) {
			if e == nil {
				return
			}
			errOnce.Do(func() {
				firstErr = e
				pcancel()
			})
		}

		numChunks := (begin.Size + int64(chunkSize) - 1) / int64(chunkSize)
		jobs := make(chan int64)
		workers := window
		if int64(workers) > numChunks {
			workers = int(numChunks)
		}
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for off := range jobs {
					if pctx.Err() != nil {
						return
					}
					var chunk protocol.DownloadChunkResp
					if err := c.Call(pctx, protocol.ActionDownloadChunk, protocol.DownloadChunkReq{
						TransferID: begin.TransferID,
						Offset:     off,
						Limit:      chunkSize,
					}, &chunk); err != nil {
						recordErr(err)
						return
					}
					data, err := base64.StdEncoding.DecodeString(chunk.DataBase64)
					if err != nil {
						recordErr(err)
						return
					}
					if len(data) > 0 {
						if _, err := tmp.WriteAt(data, off); err != nil {
							recordErr(err)
							return
						}
						cur := gotBytes.Add(int64(len(data)))
						if onProgress != nil {
							onProgress(cur, begin.Size)
						}
					}
					if chunk.EOF && chunk.SHA256 != "" {
						shaMu.Lock()
						remoteSHA = strings.ToLower(chunk.SHA256)
						shaMu.Unlock()
					}
				}
			}()
		}

	feedDownload:
		for off := int64(0); off < begin.Size; off += int64(chunkSize) {
			select {
			case jobs <- off:
			case <-pctx.Done():
				break feedDownload
			}
		}
		close(jobs)
		wg.Wait()
		if firstErr != nil {
			return protocol.UploadCommitResp{}, firstErr
		}
		if err := ctx.Err(); err != nil {
			return protocol.UploadCommitResp{}, err
		}
		offset = gotBytes.Load()
		if err := tmp.Close(); err != nil {
			return protocol.UploadCommitResp{}, err
		}
		gotSHA, err = localFileSHA256(tmpPath)
		if err != nil {
			return protocol.UploadCommitResp{}, err
		}
	} else {
		h := sha256.New()
		for {
			if err := ctx.Err(); err != nil {
				return protocol.UploadCommitResp{}, err
			}
			var chunk protocol.DownloadChunkResp
			if err := c.Call(ctx, protocol.ActionDownloadChunk, protocol.DownloadChunkReq{
				TransferID: begin.TransferID,
				Offset:     offset,
				Limit:      chunkSize,
			}, &chunk); err != nil {
				return protocol.UploadCommitResp{}, err
			}
			data, err := base64.StdEncoding.DecodeString(chunk.DataBase64)
			if err != nil {
				return protocol.UploadCommitResp{}, err
			}
			if len(data) > 0 {
				if _, err := tmp.Write(data); err != nil {
					return protocol.UploadCommitResp{}, err
				}
				_, _ = h.Write(data)
				offset += int64(len(data))
				if onProgress != nil {
					onProgress(offset, begin.Size)
				}
			}
			if chunk.EOF {
				remoteSHA = strings.ToLower(chunk.SHA256)
				break
			}
		}
		if err := ctx.Err(); err != nil {
			return protocol.UploadCommitResp{}, err
		}
		if err := tmp.Close(); err != nil {
			return protocol.UploadCommitResp{}, err
		}
		gotSHA = hex.EncodeToString(h.Sum(nil))
	}
	if remoteSHA != "" && remoteSHA != gotSHA {
		return protocol.UploadCommitResp{}, fmt.Errorf("sha256 mismatch: local=%s remote=%s", gotSHA, remoteSHA)
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		_ = os.Remove(localPath)
		if err2 := os.Rename(tmpPath, localPath); err2 != nil {
			return protocol.UploadCommitResp{}, err2
		}
	}
	cleanup = false
	if onProgress != nil {
		total := begin.Size
		if total <= 0 {
			total = offset
		}
		onProgress(offset, total)
	}
	return protocol.UploadCommitResp{
		Path:   localPath,
		Size:   offset,
		SHA256: gotSHA,
	}, nil
}

// SetTransferWindow updates the controller's chunk concurrency window immediately
// (applies to subsequent uploads/downloads without reconnecting).
func (c *Client) SetTransferWindow(w int) {
	if w < 1 {
		w = protocol.DefaultTransferWindow
	}
	if w > protocol.MaxTransferWindow {
		w = protocol.MaxTransferWindow
	}
	c.mu.Lock()
	c.profile.TransferWindow = w
	c.mu.Unlock()
}

func (c *Client) transferWindow() int {
	c.mu.Lock()
	w := c.profile.TransferWindow
	c.mu.Unlock()
	if w <= 0 {
		return protocol.DefaultTransferWindow
	}
	if w > protocol.MaxTransferWindow {
		return protocol.MaxTransferWindow
	}
	return w
}

func localFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func normalizeCtrlURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.HasPrefix(u, "https://") {
		u = "wss://" + strings.TrimPrefix(u, "https://")
	} else if strings.HasPrefix(u, "http://") {
		u = "ws://" + strings.TrimPrefix(u, "http://")
	} else if !strings.HasPrefix(u, "ws://") && !strings.HasPrefix(u, "wss://") {
		u = "wss://" + u
	}
	if !strings.HasSuffix(u, "/ws/ctrl") {
		u += "/ws/ctrl"
	}
	return u
}
