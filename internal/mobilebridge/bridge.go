package mobilebridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"agentrelay/internal/controller"
	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
)

// Config holds optional defaults injected from Android secure storage via stdin.
type Config struct {
	DefaultServer      string `json:"server"`
	DefaultServerKey   string `json:"server_key,omitempty"`
	DefaultTLSPin      string `json:"tls_pin,omitempty"`
	DefaultDownloadDir string `json:"default_dir,omitempty"`
	TempDir            string `json:"temp_dir,omitempty"`
	IdentitySeed       string `json:"identity_seed,omitempty"`
	ClientName         string `json:"client_name,omitempty"`
}

// TransferTask tracks one remote upload or download initiated from the mobile controller.
type TransferTask struct {
	ID         string  `json:"id"`
	Dir        string  `json:"dir"` // "download" | "upload"
	Name       string  `json:"name"`
	RemotePath string  `json:"remote_path"`
	LocalPath  string  `json:"local_path"`
	Size       int64   `json:"size"`
	Bytes      int64   `json:"bytes"`
	SpeedBps   float64 `json:"speed_bps"`
	Status     string  `json:"status"` // "running" | "done" | "error" | "cancelled"
	Error      string  `json:"error,omitempty"`
	UpdatedAt  int64   `json:"updated_at"`
}

type activeTransfer struct {
	task       TransferTask
	cancel     context.CancelFunc
	lastSpeedT time.Time
	lastSpeedB int64
}

// Bridge runs a loopback-only HTTP + WebSocket controller bridge for Android WebView.
type Bridge struct {
	cfg           Config
	token         string
	ctrl          *controller.Client
	desktopStream *controller.DesktopStreamManager

	mu              sync.Mutex
	waitingConfirm  bool
	sysInfo         protocol.SysInfoResp
	lastInfoRefresh time.Time
	transfers       []*activeTransfer
	seq             atomic.Uint64
}

// New creates a Bridge with a fresh per-launch cryptographic token.
func New(cfg Config) *Bridge {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	if strings.TrimSpace(cfg.DefaultDownloadDir) == "" {
		cfg.DefaultDownloadDir = "/sdcard/Download"
	}
	return &Bridge{
		cfg:           cfg,
		token:         hex.EncodeToString(raw[:]),
		ctrl:          controller.New(),
		desktopStream: controller.NewDesktopStreamManager(true),
	}
}

// Token returns the per-launch secret token required by all HTTP and WS calls.
func (b *Bridge) Token() string { return b.token }

// Handler returns the HTTP handler for testing or serving.
func (b *Bridge) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", b.wrap(b.handleStatus))
	mux.HandleFunc("/api/connect", b.wrap(b.handleConnect))
	mux.HandleFunc("/api/connect-trusted", b.wrap(b.handleConnectTrusted))
	mux.HandleFunc("/api/connect-bind", b.wrap(b.handleConnectBind))
	mux.HandleFunc("/api/probe-devices", b.wrap(b.handleProbeDevices))
	mux.HandleFunc("/api/elevate", b.wrap(b.handleElevate))
	mux.HandleFunc("/api/disconnect", b.wrap(b.handleDisconnect))
	mux.HandleFunc("/api/desktop/ws", b.wrap(b.handleDesktopWS))
	mux.HandleFunc("/api/fs/ls", b.wrap(b.handleListDir))
	mux.HandleFunc("/api/fs/mkdir", b.wrap(b.handleMkdir))
	mux.HandleFunc("/api/fs/delete", b.wrap(b.handleDelete))
	mux.HandleFunc("/api/fs/copy", b.wrap(b.handleCopy))
	mux.HandleFunc("/api/fs/move", b.wrap(b.handleMove))
	mux.HandleFunc("/api/fs/download", b.wrap(b.handleDownload))
	mux.HandleFunc("/api/fs/upload", b.wrap(b.handleUpload))
	mux.HandleFunc("/api/fs/transfer/cancel", b.wrap(b.handleTransferCancel))
	mux.HandleFunc("/api/fs/transfer/clear", b.wrap(b.handleTransferClear))
	return mux
}

// Run starts listening on 127.0.0.1:0, writes the startup JSON line to readyOut,
// and serves until ctx is cancelled.
func (b *Bridge) Run(ctx context.Context, readyOut io.Writer) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()

	srv := &http.Server{
		Handler:           b.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	port := ln.Addr().(*net.TCPAddr).Port
	readyLine, _ := json.Marshal(map[string]any{
		"port":  port,
		"token": b.token,
	})
	if readyOut != nil {
		_, _ = fmt.Fprintln(readyOut, string(readyLine))
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case <-ctx.Done():
	case err = <-errCh:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
	}

	b.Shutdown()
	shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(shCtx)
	return nil
}

// Shutdown cancels active desktop streams, active transfers, and closes the controller connection.
func (b *Bridge) Shutdown() {
	b.desktopStream.Cancel()
	b.cancelAllTransfers()
	b.ctrl.Close()
	b.ctrl.ForgetTransfers("")
}

func isAllowedMobileOrigin(origin string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" || origin == "null" || strings.HasPrefix(origin, "file://") {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func (b *Bridge) wrap(fn func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && isAllowedMobileOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-AgentRelay-Token")
		}
		if r.Method == http.MethodOptions {
			if origin != "" && !isAllowedMobileOrigin(origin) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		tok := r.Header.Get("X-AgentRelay-Token")
		if tok == "" {
			tok = r.URL.Query().Get("token")
		}
		if len(tok) != len(b.token) || subtle.ConstantTimeCompare([]byte(tok), []byte(b.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		fn(w, r)
	}
}

func (b *Bridge) handleStatus(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	waiting := b.waitingConfirm
	info := b.sysInfo
	lastRefresh := b.lastInfoRefresh
	tx := make([]TransferTask, 0, len(b.transfers))
	for _, t := range b.transfers {
		tx = append(tx, t.task)
	}
	b.mu.Unlock()

	connected := b.ctrl.Connected()
	if connected && time.Since(lastRefresh) >= 3*time.Second {
		infoCtx, icancel := context.WithTimeout(r.Context(), 2500*time.Millisecond)
		fresh, ferr := b.ctrl.SysInfo(infoCtx)
		icancel()
		b.mu.Lock()
		b.lastInfoRefresh = time.Now()
		if ferr == nil {
			b.sysInfo = fresh
			info = fresh
		}
		b.mu.Unlock()
	}
	keyID := ""
	if strings.TrimSpace(b.cfg.IdentitySeed) != "" {
		if _, _, kid, err := protocol.IdentityFromSeedHex(b.cfg.IdentitySeed); err == nil {
			keyID = kid
		}
	}
	out := map[string]any{
		"connected":       connected,
		"waiting_confirm": waiting,
		"transfers":       tx,
		"identity_key_id": keyID,
	}
	if connected {
		out["target"] = b.ctrl.Target()
		out["sys_info"] = info
	}
	writeJSON(w, http.StatusOK, out)
}

func (b *Bridge) finishConnect(w http.ResponseWriter, r *http.Request, profile controller.Profile) {
	b.desktopStream.Cancel()
	b.cancelAllTransfers()

	if profile.IdentitySeed == "" {
		profile.IdentitySeed = strings.TrimSpace(b.cfg.IdentitySeed)
	}
	if profile.ClientName == "" {
		profile.ClientName = strings.TrimSpace(b.cfg.ClientName)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	await := func(wait bool) {
		b.mu.Lock()
		b.waitingConfirm = wait
		b.mu.Unlock()
	}
	target, err := b.ctrl.ConnectWithStatus(ctx, profile, await)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	infoCtx, icancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer icancel()
	info, infoErr := b.ctrl.SysInfo(infoCtx)
	if infoErr != nil {
		info.ReadOnly = true
		info.FilesOnly = true
	}
	b.mu.Lock()
	b.sysInfo = info
	b.lastInfoRefresh = time.Now()
	b.waitingConfirm = false
	b.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"target":   target,
		"sys_info": info,
		"server":   profile.Server,
		"tls_pin":  profile.TLSPin,
	})
}

func (b *Bridge) resolveRelay(srv, key, pin string) (string, string, string, error) {
	srv = strings.TrimSpace(srv)
	if srv == "" {
		srv = strings.TrimSpace(b.cfg.DefaultServer)
	}
	if srv == "" {
		return "", "", "", fmt.Errorf("请先在设置页填写中继服务器地址")
	}
	key = strings.TrimSpace(key)
	pin = strings.TrimSpace(pin)
	if netutil.SameRelay(srv, b.cfg.DefaultServer) {
		if key == "" {
			key = b.cfg.DefaultServerKey
		}
		if pin == "" {
			pin = b.cfg.DefaultTLSPin
		}
	}
	return srv, key, pin, nil
}

func (b *Bridge) handleProbeDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Server    string   `json:"server"`
		ServerKey string   `json:"server_key"`
		TLSPin    string   `json:"tls_pin"`
		DeviceIDs []string `json:"device_ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	srv, key, pin, err := b.resolveRelay(body.Server, body.ServerKey, body.TLSPin)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	statuses, err := controller.ProbeTrustedDevices(ctx, controller.Profile{
		Server:       srv,
		ServerKey:    key,
		TLSPin:       pin,
		IdentitySeed: strings.TrimSpace(b.cfg.IdentitySeed),
	}, body.DeviceIDs)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"statuses": statuses,
		"server":   srv,
		"tls_pin":  pin,
	})
}

func (b *Bridge) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Server    string `json:"server"`
		ID        string `json:"id"`
		Code      string `json:"code"`
		ServerKey string `json:"server_key"`
		TLSPin    string `json:"tls_pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	srv, key, pin, err := b.resolveRelay(body.Server, body.ServerKey, body.TLSPin)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	b.finishConnect(w, r, controller.Profile{
		Server:     srv,
		ServerKey:  key,
		TLSPin:     pin,
		DeviceID:   strings.TrimSpace(body.ID),
		AccessCode: strings.TrimSpace(body.Code),
	})
}

func (b *Bridge) handleConnectTrusted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Server    string `json:"server"`
		ID        string `json:"id"`
		ServerKey string `json:"server_key"`
		TLSPin    string `json:"tls_pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	srv, key, pin, err := b.resolveRelay(body.Server, body.ServerKey, body.TLSPin)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	b.finishConnect(w, r, controller.Profile{
		Server:    srv,
		ServerKey: key,
		TLSPin:    pin,
		DeviceID:  strings.TrimSpace(body.ID),
		AuthMode:  protocol.AuthModeTrusted,
	})
}

func (b *Bridge) handleConnectBind(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Invite    string `json:"invite"`
		Server    string `json:"server"`
		ServerKey string `json:"server_key"`
		TLSPin    string `json:"tls_pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	inv, err := protocol.DecodeBindInvite(body.Invite)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	srvRaw := strings.TrimSpace(body.Server)
	if srvRaw == "" {
		srvRaw = inv.Server
	}
	pinRaw := strings.TrimSpace(body.TLSPin)
	if pinRaw == "" {
		pinRaw = inv.TLSPin
	}
	srv, key, pin, err := b.resolveRelay(srvRaw, body.ServerKey, pinRaw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	b.finishConnect(w, r, controller.Profile{
		Server:    srv,
		ServerKey: key,
		TLSPin:    pin,
		DeviceID:  inv.DeviceID,
		AuthMode:  protocol.AuthModeBind,
		BindToken: inv.Token,
	})
}

func (b *Bridge) handleElevate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !b.ctrl.Connected() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未连接到目标设备"})
		return
	}
	var req protocol.ElevateReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 38*time.Second)
	defer cancel()
	resp, err := b.ctrl.RequestElevation(ctx, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if resp.Approved {
		infoCtx, icancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer icancel()
		if info, ierr := b.ctrl.SysInfo(infoCtx); ierr == nil {
			b.mu.Lock()
			b.sysInfo = info
			b.mu.Unlock()
		}
	}
	b.mu.Lock()
	curInfo := b.sysInfo
	b.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"approved":    resp.Approved,
		"permissions": resp.Permissions,
		"message":     resp.Message,
		"sys_info":    curInfo,
	})
}

func (b *Bridge) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	b.Shutdown()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (b *Bridge) handleDesktopWS(w http.ResponseWriter, r *http.Request) {
	b.desktopStream.ServeWS(w, r, b.ctrl)
}

func (b *Bridge) handleListDir(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	resp, err := b.ctrl.ListDir(ctx, p)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (b *Bridge) handleMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || strings.TrimSpace(body.Path) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少目录路径"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	resp, err := b.ctrl.Mkdir(ctx, strings.TrimSpace(body.Path))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (b *Bridge) handleDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
		Permanent bool   `json:"permanent"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || strings.TrimSpace(body.Path) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少目标路径"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	resp, err := b.ctrl.DeleteWithOptions(ctx, protocol.DeleteReq{
		Path:      strings.TrimSpace(body.Path),
		Recursive: body.Recursive,
		Permanent: body.Permanent,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (b *Bridge) handleCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !b.ctrl.Connected() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未连接到目标设备"})
		return
	}
	var body protocol.CopyReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || strings.TrimSpace(body.Src) == "" || strings.TrimSpace(body.Dst) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少源路径或目标路径"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	resp, err := b.ctrl.CopyPath(ctx, protocol.CopyReq{
		Src:        strings.TrimSpace(body.Src),
		Dst:        strings.TrimSpace(body.Dst),
		Overwrite:  body.Overwrite,
		AutoRename: body.AutoRename,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (b *Bridge) handleMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !b.ctrl.Connected() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未连接到目标设备"})
		return
	}
	var body protocol.MoveReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || strings.TrimSpace(body.Src) == "" || strings.TrimSpace(body.Dst) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少源路径或目标路径"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	resp, err := b.ctrl.MovePath(ctx, protocol.MoveReq{
		Src:        strings.TrimSpace(body.Src),
		Dst:        strings.TrimSpace(body.Dst),
		Overwrite:  body.Overwrite,
		AutoRename: body.AutoRename,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func remoteBaseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimRight(p, "/")
	base := path.Base(p)
	if base == "" || base == "." || base == "/" {
		return "download.bin"
	}
	return base
}

func uniqueLocalPath(dir, name string) string {
	base := filepath.Base(name)
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "download.bin"
	}
	cand := filepath.Join(dir, base)
	if _, err := os.Stat(cand); os.IsNotExist(err) {
		return cand
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i <= 999; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().Unix(), ext))
}

func joinRemotePath(dir, name string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return name
	}
	if strings.Contains(dir, "\\") && !strings.Contains(dir, "/") {
		return strings.TrimRight(dir, "\\") + "\\" + name
	}
	return strings.TrimRight(dir, "/") + "/" + name
}

func (b *Bridge) handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !b.ctrl.Connected() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未连接到目标设备"})
		return
	}
	var body struct {
		RemotePath string `json:"remote_path"`
		LocalDir   string `json:"local_dir"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || strings.TrimSpace(body.RemotePath) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少远程文件路径"})
		return
	}
	localDir := strings.TrimSpace(body.LocalDir)
	if localDir == "" {
		localDir = b.cfg.DefaultDownloadDir
	}
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法创建下载目录: " + err.Error()})
		return
	}
	name := remoteBaseName(body.RemotePath)
	localPath := uniqueLocalPath(localDir, name)

	tctx, tcancel := context.WithCancel(context.Background())
	entry := &activeTransfer{
		task: TransferTask{
			ID:         fmt.Sprintf("dl-%d", b.seq.Add(1)),
			Dir:        "download",
			Name:       name,
			RemotePath: body.RemotePath,
			LocalPath:  localPath,
			Status:     "running",
			UpdatedAt:  time.Now().UnixMilli(),
		},
		cancel:     tcancel,
		lastSpeedT: time.Now(),
	}
	b.appendTransfer(entry)

	go func() {
		defer tcancel()
		resp, err := b.ctrl.DownloadFileWithProgress(tctx, body.RemotePath, localPath, func(done, total int64) {
			b.updateProgress(entry, done, total)
		})
		b.finishTransfer(entry, resp.Size, err, tctx.Err() != nil)
	}()

	writeJSON(w, http.StatusOK, map[string]any{"task": entry.task})
}

func (b *Bridge) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !b.ctrl.Connected() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未连接到目标设备"})
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的上传请求: " + err.Error()})
		return
	}
	var remoteDir, fileName, tmpPath string
	var fileSize int64
	for {
		part, perr := mr.NextPart()
		if perr == io.EOF {
			break
		}
		if perr != nil {
			if tmpPath != "" {
				_ = os.Remove(tmpPath)
			}
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": perr.Error()})
			return
		}
		switch part.FormName() {
		case "remote_dir":
			raw, _ := io.ReadAll(io.LimitReader(part, 4096))
			remoteDir = strings.TrimSpace(string(raw))
			_ = part.Close()
		case "file":
			fileName = filepath.Base(part.FileName())
			if fileName == "" || fileName == "." {
				fileName = fmt.Sprintf("upload-%d.bin", time.Now().Unix())
			}
			tf, terr := b.createTempUploadFile()
			if terr != nil {
				_ = part.Close()
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": terr.Error()})
				return
			}
			tmpPath = tf.Name()
			n, cerr := io.Copy(tf, part)
			_ = tf.Close()
			_ = part.Close()
			if cerr != nil {
				_ = os.Remove(tmpPath)
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": cerr.Error()})
				return
			}
			fileSize = n
		default:
			_ = part.Close()
		}
	}
	if tmpPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未收到上传文件"})
		return
	}
	remotePath := joinRemotePath(remoteDir, fileName)
	tctx, tcancel := context.WithCancel(context.Background())
	entry := &activeTransfer{
		task: TransferTask{
			ID:         fmt.Sprintf("ul-%d", b.seq.Add(1)),
			Dir:        "upload",
			Name:       fileName,
			RemotePath: remotePath,
			LocalPath:  tmpPath,
			Size:       fileSize,
			Status:     "running",
			UpdatedAt:  time.Now().UnixMilli(),
		},
		cancel:     tcancel,
		lastSpeedT: time.Now(),
	}
	b.appendTransfer(entry)

	go func() {
		defer tcancel()
		defer os.Remove(tmpPath)
		resp, uerr := b.ctrl.UploadFileWithProgress(tctx, tmpPath, remotePath, func(done, total int64) {
			b.updateProgress(entry, done, total)
		})
		b.finishTransfer(entry, resp.Size, uerr, tctx.Err() != nil)
	}()

	writeJSON(w, http.StatusOK, map[string]any{"task": entry.task})
}

func (b *Bridge) handleTransferCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&body); err != nil || body.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing transfer id"})
		return
	}
	b.mu.Lock()
	var fn context.CancelFunc
	for _, t := range b.transfers {
		if t.task.ID == body.ID && t.task.Status == "running" {
			fn = t.cancel
			break
		}
	}
	b.mu.Unlock()
	if fn != nil {
		fn()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (b *Bridge) handleTransferClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	b.mu.Lock()
	kept := b.transfers[:0]
	for _, t := range b.transfers {
		if t.task.Status == "running" {
			kept = append(kept, t)
		}
	}
	b.transfers = kept
	b.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (b *Bridge) appendTransfer(entry *activeTransfer) {
	b.mu.Lock()
	b.transfers = append([]*activeTransfer{entry}, b.transfers...)
	if len(b.transfers) > 30 {
		b.transfers = b.transfers[:30]
	}
	b.mu.Unlock()
}

func (b *Bridge) updateProgress(entry *activeTransfer, done, total int64) {
	now := time.Now()
	b.mu.Lock()
	entry.task.Bytes = done
	if total > 0 {
		entry.task.Size = total
	}
	dt := now.Sub(entry.lastSpeedT).Seconds()
	if dt >= 0.4 {
		delta := done - entry.lastSpeedB
		if delta >= 0 {
			entry.task.SpeedBps = float64(delta) / dt
		}
		entry.lastSpeedT = now
		entry.lastSpeedB = done
	}
	entry.task.UpdatedAt = now.UnixMilli()
	b.mu.Unlock()
}

func (b *Bridge) finishTransfer(entry *activeTransfer, finalSize int64, err error, cancelled bool) {
	b.mu.Lock()
	entry.task.SpeedBps = 0
	entry.task.UpdatedAt = time.Now().UnixMilli()
	if err == nil {
		entry.task.Status = "done"
		if finalSize > 0 {
			entry.task.Size = finalSize
			entry.task.Bytes = finalSize
		}
	} else if cancelled {
		entry.task.Status = "cancelled"
		entry.task.Error = "已取消"
	} else {
		entry.task.Status = "error"
		entry.task.Error = err.Error()
	}
	b.mu.Unlock()
}

func (b *Bridge) createTempUploadFile() (*os.File, error) {
	candidates := []string{
		strings.TrimSpace(b.cfg.TempDir),
		os.TempDir(),
		".",
	}
	var lastErr error
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			lastErr = err
			continue
		}
		f, err := os.CreateTemp(dir, "agentrelay-mobile-up-*")
		if err == nil {
			return f, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("无法创建上传临时文件")
	}
	return nil, lastErr
}

func (b *Bridge) cancelAllTransfers() {
	b.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(b.transfers))
	for _, t := range b.transfers {
		if t.task.Status == "running" && t.cancel != nil {
			cancels = append(cancels, t.cancel)
		}
	}
	b.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
