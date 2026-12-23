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

// Delete removes a remote file or directory.
func (c *Client) Delete(ctx context.Context, path string, recursive bool) (protocol.DeleteResp, error) {
	var out protocol.DeleteResp
	err := c.Call(ctx, protocol.ActionDeletePath, protocol.DeleteReq{Path: path, Recursive: recursive}, &out)
	return out, err
}

// UploadFile transfers a local file to the target with chunking and SHA-256 verification.
func (c *Client) UploadFile(ctx context.Context, localPath, remotePath string) (protocol.UploadCommitResp, error) {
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

	var begin protocol.UploadBeginResp
	if err := c.Call(ctx, protocol.ActionUploadBegin, protocol.UploadBeginReq{
		Path:         remotePath,
		Size:         info.Size(),
		MkdirParents: true,
	}, &begin); err != nil {
		return protocol.UploadCommitResp{}, err
	}

	chunkSize := begin.ChunkSize
	if chunkSize <= 0 || chunkSize > protocol.DefaultChunkBytes {
		chunkSize = protocol.DefaultChunkBytes
	}
	buf := make([]byte, chunkSize)
	h := sha256.New()
	var offset int64

	abort := func() {
		_ = c.Call(context.Background(), protocol.ActionUploadAbort, protocol.UploadAbortReq{
			TransferID: begin.TransferID,
		}, nil)
	}

	for {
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
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			abort()
			return protocol.UploadCommitResp{}, rerr
		}
	}

	sha := hex.EncodeToString(h.Sum(nil))
	var committed protocol.UploadCommitResp
	if err := c.Call(ctx, protocol.ActionUploadCommit, protocol.UploadCommitReq{
		TransferID: begin.TransferID,
		SHA256:     sha,
	}, &committed); err != nil {
		return protocol.UploadCommitResp{}, err
	}
	return committed, nil
}

// DownloadFile transfers a remote file to localPath with chunking and SHA-256 verification.
func (c *Client) DownloadFile(ctx context.Context, remotePath, localPath string) (protocol.UploadCommitResp, error) {
	var begin protocol.DownloadBeginResp
	if err := c.Call(ctx, protocol.ActionDownloadBegin, protocol.DownloadBeginReq{
		Path: remotePath,
	}, &begin); err != nil {
		return protocol.UploadCommitResp{}, err
	}
	defer func() {
		_ = c.Call(context.Background(), protocol.ActionDownloadEnd, protocol.DownloadEndReq{
			TransferID: begin.TransferID,
		}, nil)
	}()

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

	h := sha256.New()
	var offset int64
	var remoteSHA string

	for {
		var chunk protocol.DownloadChunkResp
		if err := c.Call(ctx, protocol.ActionDownloadChunk, protocol.DownloadChunkReq{
			TransferID: begin.TransferID,
			Offset:     offset,
			Limit:      begin.ChunkSize,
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
		}
		if chunk.EOF {
			remoteSHA = strings.ToLower(chunk.SHA256)
			break
		}
	}

	if err := tmp.Close(); err != nil {
		return protocol.UploadCommitResp{}, err
	}
	gotSHA := hex.EncodeToString(h.Sum(nil))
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
	return protocol.UploadCommitResp{
		Path:   localPath,
		Size:   offset,
		SHA256: gotSHA,
	}, nil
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
