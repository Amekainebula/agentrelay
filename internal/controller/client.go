package controller

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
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
	checkpoints  sync.Map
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
	return c.ConnectWithStatus(ctx, p, nil)
}
func (c *Client) ConnectWithStatus(ctx context.Context, p Profile, await func(bool)) (protocol.PairOKPayload, error) {
	c.Close()

	if strings.TrimSpace(p.Server) == "" {
		return protocol.PairOKPayload{}, errors.New("server URL is required")
	}
	id := protocol.NormalizeDeviceID(p.DeviceID)
	if err := protocol.ValidateDeviceID(id); err != nil {
		return protocol.PairOKPayload{}, fmt.Errorf("invalid pairing ID: %w", err)
	}
	authMode := strings.ToLower(strings.TrimSpace(p.AuthMode))
	code := protocol.NormalizeAccessCode(p.AccessCode)
	var (
		privKey ed25519.PrivateKey
		pubHex  string
		keyID   string
	)
	if strings.TrimSpace(p.IdentitySeed) != "" {
		var kerr error
		privKey, pubHex, keyID, kerr = protocol.IdentityFromSeedHex(p.IdentitySeed)
		if kerr != nil {
			return protocol.PairOKPayload{}, fmt.Errorf("invalid controller identity key: %w", kerr)
		}
	}
	switch authMode {
	case protocol.AuthModeTrusted:
		if len(privKey) == 0 {
			return protocol.PairOKPayload{}, errors.New("trusted direct connect requires controller identity key")
		}
	case protocol.AuthModeBind:
		if len(privKey) == 0 {
			return protocol.PairOKPayload{}, errors.New("device binding requires controller identity key")
		}
		if strings.TrimSpace(p.BindToken) == "" {
			return protocol.PairOKPayload{}, errors.New("binding token is required")
		}
	case protocol.AuthModeCode:
		if code == "" && p.grant == "" {
			return protocol.PairOKPayload{}, errors.New("access code is required")
		}
	default:
		return protocol.PairOKPayload{}, fmt.Errorf("unsupported auth mode: %q", authMode)
	}
	if p.ClientName == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			p.ClientName = h
		} else {
			p.ClientName = "agentrelay-ctrl"
		}
	}

	wsURL := normalizeCtrlURL(p.Server)
	tlsConfig, err := netutil.RelayTLS(wsURL, p.TLSPin)
	if err != nil {
		return protocol.PairOKPayload{}, err
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		TLSClientConfig:  tlsConfig,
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
		AuthMode:   authMode,
		KeyID:      keyID,
		PubKeyHex:  pubHex,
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

	// Step 3: auth proof (code HMAC, Ed25519 trusted signature, or single-use bind token + Ed25519 signature)
	var authMsg protocol.PairAuthPayload
	switch authMode {
	case protocol.AuthModeTrusted:
		authMsg.Proof = protocol.SignTrustChallenge(privKey, protocol.TrustDomainAuth, id, ch.Nonce)
	case protocol.AuthModeBind:
		bindHash := protocol.ComputeBindTokenHash(id, p.BindToken)
		authMsg.Proof = protocol.ComputeAuthProof(bindHash, ch.Nonce)
		authMsg.PeerSig = protocol.SignTrustChallenge(privKey, protocol.TrustDomainBind, id, ch.Nonce)
	default:
		codeHash := protocol.ComputeCodeHash(id, code)
		proof := protocol.ComputeAuthProof(codeHash, ch.Nonce)
		if p.grant != "" {
			proof, err = p.redeem(ctx, ch.Nonce)
			if err != nil {
				_ = conn.Close()
				return protocol.PairOKPayload{}, err
			}
			p.grant = ""
		}
		authMsg.Proof = proof
		if len(privKey) > 0 {
			authMsg.PeerSig = protocol.SignTrustChallenge(privKey, protocol.TrustDomainPeer, id, ch.Nonce)
		}
	}
	authPayload, _ := protocol.MarshalPayload(authMsg)
	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypePairAuth,
		Payload: authPayload,
	}); err != nil {
		_ = conn.Close()
		return protocol.PairOKPayload{}, err
	}

	// Step 4: wait for pair_ok (may block while target user confirms)
	if ch.RequireConfirm && await != nil {
		await(true)
		defer await(false)
	}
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
	c.failAllPending(errors.New("session closed"))
	c.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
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
		reason := localizeDisconnectReason(unpairReason)
		if isCurrent {
			c.failAllPending(errors.New(reason))
		}
		c.mu.Unlock()
		if isCurrent && !manual && cb != nil {
			cb(reason)
		}
	}()
	for {
		var msg protocol.Envelope
		if err := conn.ReadEnvelope(&msg); err != nil {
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
	_, err := c.callBinary(ctx, action, reqPayload, nil, respOut)
	return err
}

func (c *Client) callBinary(ctx context.Context, action string, reqPayload any, reqBin []byte, respOut any) ([]byte, error) {
	wait, err := c.beginBinary(ctx, action, reqPayload, reqBin, respOut)
	if err != nil {
		return nil, err
	}
	return wait()
}

// beginBinary registers the response and completes the write before returning.
// The caller must invoke the returned function exactly once, even on shutdown.
func (c *Client) beginBinary(ctx context.Context, action string, reqPayload any, reqBin []byte, respOut any) (func() ([]byte, error), error) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return nil, errors.New("not connected to any target device")
	}

	raw, err := protocol.MarshalPayload(reqPayload)
	if err != nil {
		return nil, err
	}
	id := fmt.Sprintf("r%d", c.seq.Add(1))
	ch := make(chan protocol.Envelope, 1)

	c.mu.Lock()
	if c.conn != conn || (ctx.Value(boundSession{}) != nil && ctx.Value(boundSession{}) != conn) {
		c.mu.Unlock()
		return nil, errors.New("传输连接已改变")
	}
	if err := ctx.Err(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	c.pendMu.Lock()
	c.pending[id] = ch
	c.pendMu.Unlock()
	c.mu.Unlock()

	if err := conn.WriteEnvelope(protocol.Envelope{
		Type:    protocol.TypeReq,
		ID:      id,
		Action:  action,
		Payload: raw,
		Binary:  reqBin,
	}); err != nil {
		c.pendMu.Lock()
		delete(c.pending, id)
		c.pendMu.Unlock()
		return nil, err
	}

	return func() ([]byte, error) {
		select {
		case resp := <-ch:
			if resp.Error != "" {
				if action == protocol.ActionCopyPath || action == protocol.ActionMovePath {
					var fe protocol.FileError
					if json.Unmarshal(resp.Payload, &fe) == nil && fe.Code != "" {
						fe.Message = resp.Error
						return nil, &fe
					}
				}
				return nil, errors.New(resp.Error)
			}
			if respOut != nil && len(resp.Payload) > 0 {
				if err := json.Unmarshal(resp.Payload, respOut); err != nil {
					return nil, err
				}
			}
			return resp.Binary, nil
		case <-ctx.Done():
			_ = conn.WriteJSON(protocol.Envelope{
				Type: protocol.TypeCancel,
				ID:   id,
			})
			c.pendMu.Lock()
			delete(c.pending, id)
			c.pendMu.Unlock()
			return nil, ctx.Err()
		}
	}, nil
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

// CopyPath copies a remote file or directory on the target machine.
func (c *Client) CopyPath(ctx context.Context, req protocol.CopyReq) (protocol.CopyResp, error) {
	var out protocol.CopyResp
	err := c.Call(ctx, protocol.ActionCopyPath, req, &out)
	return out, err
}

// MovePath moves or renames a remote file or directory on the target machine.
func (c *Client) MovePath(ctx context.Context, req protocol.MoveReq) (protocol.MoveResp, error) {
	var out protocol.MoveResp
	err := c.Call(ctx, protocol.ActionMovePath, req, &out)
	return out, err
}

// UploadFile transfers a local file to the target with chunking and SHA-256 verification.
func (c *Client) UploadFile(ctx context.Context, localPath, remotePath string) (protocol.UploadCommitResp, error) {
	return c.UploadFileWithProgress(ctx, localPath, remotePath, nil)
}

// ListScreens retrieves monitor layout and live cursor position on the target machine.
func (c *Client) ListScreens(ctx context.Context) (protocol.ScreenListResp, error) {
	var resp protocol.ScreenListResp
	err := c.Call(ctx, protocol.ActionScreenList, map[string]any{}, &resp)
	return resp, err
}

func decodeScreenPayload(img *protocol.ScreenCaptureResp, rawBin []byte) ([]byte, error) {
	if img == nil {
		return rawBin, nil
	}
	if img.Binary && len(rawBin) > 0 {
		return rawBin, nil
	}
	if img.DataBase64 != "" {
		dec, err := base64.StdEncoding.DecodeString(img.DataBase64)
		if err != nil {
			return nil, fmt.Errorf("解码截图数据失败: %w", err)
		}
		img.DataBase64 = ""
		return dec, nil
	}
	return rawBin, nil
}

// beginCaptureScreen writes a screen_capture RPC request immediately and returns
// a wait function that blocks until the matching response arrives or ctx ends.
// Callers must invoke the returned wait function exactly once when err == nil.
func (c *Client) beginCaptureScreen(ctx context.Context, req protocol.ScreenCaptureReq) (func() (protocol.ScreenCaptureResp, []byte, error), error) {
	c.mu.Lock()
	binOK := c.target.BinaryFrames
	c.mu.Unlock()
	req.Binary = binOK
	var resp protocol.ScreenCaptureResp
	wait, err := c.beginBinary(ctx, protocol.ActionScreenCapture, req, nil, &resp)
	if err != nil {
		return nil, err
	}
	return func() (protocol.ScreenCaptureResp, []byte, error) {
		rawBin, err := wait()
		if err != nil {
			return protocol.ScreenCaptureResp{}, nil, err
		}
		data, err := decodeScreenPayload(&resp, rawBin)
		if err != nil {
			return protocol.ScreenCaptureResp{}, nil, err
		}
		return resp, data, nil
	}, nil
}

// CaptureScreen grabs a screenshot from the target machine, preferring binary frames when supported.
func (c *Client) CaptureScreen(ctx context.Context, req protocol.ScreenCaptureReq) (protocol.ScreenCaptureResp, []byte, error) {
	wait, err := c.beginCaptureScreen(ctx, req)
	if err != nil {
		return protocol.ScreenCaptureResp{}, nil, err
	}
	return wait()
}

// MouseInput executes a mouse action on the target desktop.
func (c *Client) MouseInput(ctx context.Context, req protocol.MouseInputReq) (protocol.MouseInputResp, error) {
	var resp protocol.MouseInputResp
	err := c.Call(ctx, protocol.ActionMouseInput, req, &resp)
	return resp, err
}

// KeyboardInput executes text typing or key presses on the target desktop.
func (c *Client) KeyboardInput(ctx context.Context, req protocol.KeyboardInputReq) (protocol.KeyboardInputResp, error) {
	var resp protocol.KeyboardInputResp
	err := c.Call(ctx, protocol.ActionKeyboardInput, req, &resp)
	return resp, err
}

// DesktopBatch executes a sequence of mouse/keyboard/wait/focus steps and an optional trailing screenshot in one RPC.
func (c *Client) DesktopBatch(ctx context.Context, req protocol.DesktopBatchReq) (protocol.DesktopBatchResp, []byte, error) {
	if req.Screenshot != nil {
		c.mu.Lock()
		binOK := c.target.BinaryFrames
		c.mu.Unlock()
		cp := *req.Screenshot
		cp.Binary = binOK
		req.Screenshot = &cp
	}
	var resp protocol.DesktopBatchResp
	rawBin, err := c.callBinary(ctx, protocol.ActionDesktopBatch, req, nil, &resp)
	if err != nil {
		return protocol.DesktopBatchResp{}, nil, err
	}
	data, err := decodeScreenPayload(resp.Screenshot, rawBin)
	if err != nil {
		return protocol.DesktopBatchResp{}, nil, err
	}
	return resp, data, nil
}

// ReleaseDesktop notifies the target agent that the controller stopped viewing/controlling the desktop,
// allowing the target to hide its active desktop-control HUD immediately without dropping the session.
func (c *Client) ReleaseDesktop(ctx context.Context) error {
	var resp map[string]any
	return c.Call(ctx, protocol.ActionDesktopRelease, map[string]any{}, &resp)
}

// UITree returns visible windows and accessible UI Automation elements of the target window.
func (c *Client) UITree(ctx context.Context, req protocol.UITreeReq) (protocol.UITreeResp, error) {
	var resp protocol.UITreeResp
	err := c.Call(ctx, protocol.ActionUITree, req, &resp)
	return resp, err
}

// RequestElevation requests temporary one-time elevated permissions for the active session.
// Blocks until the host user approves, rejects, or times out.
func (c *Client) RequestElevation(ctx context.Context, req protocol.ElevateReq) (protocol.ElevateResp, error) {
	var resp protocol.ElevateResp
	err := c.Call(ctx, protocol.ActionElevateRequest, req, &resp)
	return resp, err
}

// AudioPull pulls the next PCM16 stereo audio chunk (or disables host audio capture when Enable is false).
func (c *Client) AudioPull(ctx context.Context, req protocol.AudioPullReq) (protocol.AudioPullResp, []byte, error) {
	c.mu.Lock()
	req.Binary = c.target.BinaryFrames
	c.mu.Unlock()
	var resp protocol.AudioPullResp
	bin, err := c.callBinary(ctx, protocol.ActionAudioPull, req, nil, &resp)
	if err != nil {
		return protocol.AudioPullResp{}, nil, err
	}
	if resp.Silent || !req.Enable {
		return resp, nil, nil
	}
	if resp.Binary && len(bin) > 0 {
		return resp, bin, nil
	}
	if resp.DataBase64 != "" {
		raw, decErr := base64.StdEncoding.DecodeString(resp.DataBase64)
		if decErr != nil {
			return protocol.AudioPullResp{}, nil, fmt.Errorf("invalid base64 audio data: %w", decErr)
		}
		resp.DataBase64 = ""
		return resp, raw, nil
	}
	return resp, nil, nil
}

// DownloadFile transfers a remote file to localPath with chunking and SHA-256 verification.
func (c *Client) DownloadFile(ctx context.Context, remotePath, localPath string) (protocol.UploadCommitResp, error) {
	return c.DownloadFileWithProgress(ctx, remotePath, localPath, nil)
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

func relayProbeURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.HasPrefix(u, "wss://") {
		u = "https://" + strings.TrimPrefix(u, "wss://")
	} else if strings.HasPrefix(u, "ws://") {
		u = "http://" + strings.TrimPrefix(u, "ws://")
	} else if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	u = strings.TrimSuffix(u, "/ws/agent")
	u = strings.TrimSuffix(u, "/ws/ctrl")
	return u + "/api/probe-trusted"
}

// ProbeTrustedDevices queries the relay for live online/busy status of candidate device IDs.
// The relay verifies our Ed25519 signature against each target's whitelist before disclosing status.
func ProbeTrustedDevices(ctx context.Context, profile Profile, deviceIDs []string) ([]protocol.ProbeDeviceStatus, error) {
	if strings.TrimSpace(profile.Server) == "" {
		return nil, errors.New("中继服务器地址不能为空")
	}
	if strings.TrimSpace(profile.IdentitySeed) == "" {
		return nil, errors.New("本机设备身份密钥未初始化")
	}
	priv, _, keyID, err := protocol.IdentityFromSeedHex(profile.IdentitySeed)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(deviceIDs))
	norm := make([]string, 0, len(deviceIDs))
	for _, raw := range deviceIDs {
		id := protocol.NormalizeDeviceID(raw)
		if len(id) != 9 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		norm = append(norm, id)
		if len(norm) >= 30 {
			break
		}
	}
	if len(norm) == 0 {
		return nil, nil
	}
	tlsCfg, err := netutil.RelayTLS(profile.Server, profile.TLSPin)
	if err != nil {
		return nil, err
	}
	tr, err := netutil.NewHTTPTransport(netutil.OutboundOptions{
		ProxyMode: profile.ProxyMode,
		ProxyURL:  profile.ProxyURL,
		LocalAddr: profile.LocalAddr,
	}, tlsCfg)
	if err != nil {
		return nil, err
	}
	defer tr.CloseIdleConnections()

	now := time.Now().Unix()
	payload := protocol.ProbeTrustedReq{
		KeyID:     keyID,
		Timestamp: now,
		DeviceIDs: norm,
		Sig:       protocol.SignProbeRequest(priv, keyID, now, norm),
		ServerKey: profile.ServerKey,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, relayProbeURL(profile.Server), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Transport:     tr,
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("中继服务器尚未升级状态探测接口，请更新部署新版 relay-server")
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("中继状态探测失败 (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out protocol.ProbeTrustedResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&out); err != nil {
		return nil, err
	}
	return out.Statuses, nil
}
