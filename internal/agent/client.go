package agent

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/executil"
	"agentrelay/internal/fsutil"
	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
	"agentrelay/internal/wsutil"
)

// Config configures the target machine agent.
type Config struct {
	ServerURL      string
	ServerKey      string
	DeviceID       string // optional preferred ID
	StaticCode     string // optional fixed access code
	RootDir        string // optional sandbox root
	ReadOnly       bool
	RequireConfirm bool
	Shell          string
	InsecureTLS    bool
	NoInteractive  bool
	LogFile        string // optional path for persistent audit log
	ProxyMode      string // "" / "default" | "direct" | "custom"
	ProxyURL       string // e.g. http://127.0.0.1:7897 or socks5://127.0.0.1:1080
	LocalAddr      string // optional local outbound bind IP or ip:port
}

const maxAuditLogBytes = 5 << 20 // 5 MiB rotation cap

// ConfirmRequest describes a pending interactive pairing approval.
type ConfirmRequest struct {
	ClientName string `json:"client_name"`
	RemoteAddr string `json:"remote_addr"`
	RequestedAt string `json:"requested_at"`
}

// LogEntry records one activity event for the UI/log viewer.
type LogEntry struct {
	Time    string `json:"time"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// Snapshot captures a thread-safe view of the agent state.
type Snapshot struct {
	Connected      bool            `json:"connected"`
	Ready          bool            `json:"ready"`
	DeviceID       string          `json:"device_id"`
	FormattedID    string          `json:"formatted_id"`
	AccessCode     string          `json:"access_code"`
	FormattedCode  string          `json:"formatted_code"`
	ServerURL      string          `json:"server_url"`
	Paired         string          `json:"paired"`
	ReadOnly       bool            `json:"read_only"`
	RootDir        string          `json:"root_dir"`
	Shell          string          `json:"shell"`
	RequireConfirm bool            `json:"require_confirm"`
	HasStaticCode  bool            `json:"has_static_code"`
	LastError      string          `json:"last_error,omitempty"`
	PendingConfirm *ConfirmRequest `json:"pending_confirm,omitempty"`
	LogFile        string          `json:"log_file,omitempty"`
	Logs           []LogEntry      `json:"logs"`
}

// Client manages the target machine connection and RPC dispatch.
type Client struct {
	cfg      Config
	fs       *fsutil.Manager
	hostname string
	username string
	homeDir  string
	shell    string

	mu             sync.Mutex
	deviceID       string
	accessCode     string
	conn           *wsutil.Conn
	connected      bool
	ready          bool
	paired         string
	lastError      string
	pendingConfirm *ConfirmRequest
	logs           []LogEntry
	onChange       func()
	cancels        map[string]context.CancelFunc
	confirmCh      chan bool
	waitingYes     bool

	quitCh    chan struct{}
	once      sync.Once
	out       io.Writer
	logFileMu sync.Mutex
}

// New creates a new target agent Client.
func New(cfg Config) (*Client, error) {
	fsMgr, err := fsutil.New(cfg.RootDir, cfg.ReadOnly)
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "unknown"
	}
	u, err := user.Current()
	username := "unknown"
	homeDir := ""
	if err == nil && u != nil {
		username = u.Username
		homeDir = u.HomeDir
	}
	code := protocol.NormalizeAccessCode(cfg.StaticCode)
	if code == "" {
		code, err = protocol.GenerateAccessCode(protocol.AccessCodeLength)
		if err != nil {
			return nil, err
		}
	}
	return &Client{
		cfg:        cfg,
		fs:         fsMgr,
		hostname:   host,
		username:   username,
		homeDir:    homeDir,
		shell:      executil.DefaultShell(cfg.Shell),
		deviceID:   protocol.NormalizeDeviceID(cfg.DeviceID),
		accessCode: code,
		cancels:    make(map[string]context.CancelFunc),
		confirmCh:  make(chan bool, 1),
		quitCh:     make(chan struct{}),
		out:        os.Stdout,
	}, nil
}

// DeviceID returns the currently assigned pairing ID.
func (c *Client) DeviceID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.deviceID
}

// AccessCode returns the current access code.
func (c *Client) AccessCode() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.accessCode
}

// Ready reports whether the agent is registered and its access code is active on the relay.
func (c *Client) Ready() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready
}

// SetOnChange registers a callback invoked whenever state or logs update.
func (c *Client) SetOnChange(fn func()) {
	c.mu.Lock()
	c.onChange = fn
	c.mu.Unlock()
}

// SetOutput overrides console output (use io.Discard in GUI mode).
func (c *Client) SetOutput(w io.Writer) {
	if w == nil {
		w = io.Discard
	}
	c.mu.Lock()
	c.out = w
	c.mu.Unlock()
}

// Snapshot returns a copy of the current agent status and recent logs.
func (c *Client) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	logs := make([]LogEntry, len(c.logs))
	copy(logs, c.logs)
	var pend *ConfirmRequest
	if c.pendingConfirm != nil {
		cp := *c.pendingConfirm
		pend = &cp
	}
	return Snapshot{
		Connected:      c.connected,
		Ready:          c.ready,
		DeviceID:       c.deviceID,
		FormattedID:    protocol.FormatDeviceID(c.deviceID),
		AccessCode:     c.accessCode,
		FormattedCode:  protocol.FormatAccessCode(c.accessCode),
		ServerURL:      c.cfg.ServerURL,
		Paired:         c.paired,
		ReadOnly:       c.fs.ReadOnly(),
		RootDir:        c.fs.RootDir(),
		Shell:          c.shell,
		RequireConfirm: c.cfg.RequireConfirm,
		HasStaticCode:  c.cfg.StaticCode != "",
		LastError:      c.lastError,
		PendingConfirm: pend,
		LogFile:        c.cfg.LogFile,
		Logs:           logs,
	}
}

// ClearLogs clears the in-memory activity log ring buffer.
func (c *Client) ClearLogs() {
	c.mu.Lock()
	c.logs = nil
	c.mu.Unlock()
	c.notify()
}

// RespondConfirm approves or rejects a pending pairing request.
func (c *Client) RespondConfirm(allow bool) bool {
	c.mu.Lock()
	waiting := c.waitingYes
	c.mu.Unlock()
	if !waiting {
		return false
	}
	select {
	case c.confirmCh <- allow:
		return true
	default:
		return false
	}
}

func (c *Client) notify() {
	c.mu.Lock()
	fn := c.onChange
	c.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Run starts the agent reconnect loop (and optional stdin shortcuts) until ctx is canceled or Stop is called.
func (c *Client) Run(ctx context.Context) error {
	if !c.cfg.NoInteractive {
		go c.readStdinLoop()
	}

	backoff := time.Second
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.quitCh:
			return nil
		default:
		}

		err := c.runOnce(ctx)
		c.fs.CleanupAll()
		c.cancelAll()

		c.mu.Lock()
		c.connected = false
		c.ready = false
		c.paired = ""
		c.pendingConfirm = nil
		c.waitingYes = false
		c.conn = nil
		c.lastError = fmt.Sprintf("%v", err)
		c.mu.Unlock()
		c.notify()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.quitCh:
			return nil
		default:
		}

		c.logf("连接断开: %v，%s 后重连...", err, backoff)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return ctx.Err()
		case <-c.quitCh:
			return nil
		}
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

// Stop shuts down the agent cleanly.
func (c *Client) Stop() {
	c.once.Do(func() {
		close(c.quitCh)
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
	})
}

// RefreshCode rotates the access code (unless static) and updates the relay.
func (c *Client) RefreshCode() {
	newCode, err := protocol.GenerateAccessCode(protocol.AccessCodeLength)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.accessCode = newCode
	id := c.deviceID
	conn := c.conn
	c.mu.Unlock()
	if conn != nil && id != "" {
		c.sendSetAuth(conn, id, newCode)
	}
	c.printCard()
	c.notify()
}

// Kick disconnects the active controller and rotates the access code.
func (c *Client) Kick() {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn != nil {
		_ = conn.WriteJSON(protocol.Envelope{Type: protocol.TypeKick})
	}
	c.cancelAll()
	c.fs.CleanupAll()
	if c.cfg.StaticCode == "" {
		c.RefreshCode()
	} else {
		c.logf("已断开当前主控连接")
	}
	c.notify()
}

func (c *Client) runOnce(ctx context.Context) error {
	wsURL := normalizeAgentURL(c.cfg.ServerURL)
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: c.cfg.InsecureTLS,
		},
	}
	if err := netutil.ConfigureWSDialer(&dialer, netutil.OutboundOptions{
		ProxyMode: c.cfg.ProxyMode,
		ProxyURL:  c.cfg.ProxyURL,
		LocalAddr: c.cfg.LocalAddr,
	}); err != nil {
		return err
	}
	raw, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return err
	}
	conn := wsutil.Wrap(raw, protocol.MaxFrameBytes)
	defer conn.Close()

	done := make(chan struct{})
	defer close(done)
	conn.StartPinger(done)

	c.mu.Lock()
	preferredID := c.deviceID
	c.conn = conn
	c.mu.Unlock()

	regPayload, _ := protocol.MarshalPayload(protocol.RegisterPayload{
		ServerKey:      c.cfg.ServerKey,
		DeviceID:       preferredID,
		Hostname:       c.hostname,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		RequireConfirm: c.cfg.RequireConfirm,
	})
	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypeRegister,
		Payload: regPayload,
	}); err != nil {
		return err
	}

	var regResp protocol.Envelope
	if err := conn.ReadJSON(&regResp); err != nil {
		return err
	}
	if regResp.Type == protocol.TypeError {
		return fmt.Errorf("register rejected: %s", regResp.Error)
	}
	if regResp.Type != protocol.TypeRegistered {
		return fmt.Errorf("unexpected register response: %s", regResp.Type)
	}
	var regInfo protocol.RegisteredPayload
	if err := json.Unmarshal(regResp.Payload, &regInfo); err != nil {
		return err
	}

	c.mu.Lock()
	c.deviceID = regInfo.DeviceID
	c.connected = true
	c.lastError = ""
	code := c.accessCode
	c.mu.Unlock()

	c.sendSetAuth(conn, regInfo.DeviceID, code)
	c.printCard()
	c.notify()

	// Close WS cleanly if ctx or quitCh fires.
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-c.quitCh:
			_ = conn.Close()
		case <-done:
		}
	}()

	for {
		var msg protocol.Envelope
		if err := conn.ReadJSON(&msg); err != nil {
			return err
		}
		switch msg.Type {
		case protocol.TypeAuthUpdated:
			c.mu.Lock()
			c.ready = true
			c.mu.Unlock()
			c.notify()

		case protocol.TypePaired:
			var p protocol.PairedPayload
			_ = json.Unmarshal(msg.Payload, &p)
			c.mu.Lock()
			c.paired = fmt.Sprintf("%s (%s)", p.ClientName, p.RemoteAddr)
			c.mu.Unlock()
			c.logf("已连接主控端: %s (%s)", p.ClientName, p.RemoteAddr)

		case protocol.TypeUnpaired:
			c.mu.Lock()
			c.paired = ""
			c.mu.Unlock()
			c.cancelAll()
			c.fs.CleanupAll()
			if msg.Error != "" {
				c.logf("主控端已断开: %s", msg.Error)
			} else {
				c.logf("主控端已断开")
			}

		case protocol.TypeAuthFailed:
			var p protocol.AuthFailedPayload
			_ = json.Unmarshal(msg.Payload, &p)
			if p.Locked {
				c.logf("[安全] 来自 %s 连续验证码错误，已锁定 60 秒", p.RemoteAddr)
				if c.cfg.StaticCode == "" {
					c.RefreshCode()
				}
			} else {
				c.logf("[安全] 来自 %s 验证码错误 (%d/5)", p.RemoteAddr, p.Attempts)
			}

		case protocol.TypePairConfirm:
			var p protocol.PairConfirmPayload
			_ = json.Unmarshal(msg.Payload, &p)
			go c.handlePairConfirm(conn, p)

		case protocol.TypeCancel:
			c.cancelReq(msg.ID)

		case protocol.TypeReq:
			go c.handleReq(ctx, conn, msg)

		case protocol.TypeError:
			c.logf("中继提示: %s", msg.Error)
		}
	}
}

func (c *Client) sendSetAuth(conn *wsutil.Conn, deviceID, code string) {
	p, _ := protocol.MarshalPayload(protocol.SetAuthPayload{
		CodeHash: protocol.ComputeCodeHash(deviceID, code),
	})
	_ = conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypeSetAuth,
		Payload: p,
	})
}

func (c *Client) handlePairConfirm(conn *wsutil.Conn, p protocol.PairConfirmPayload) {
	c.mu.Lock()
	c.waitingYes = true
	c.pendingConfirm = &ConfirmRequest{
		ClientName:  p.ClientName,
		RemoteAddr:  p.RemoteAddr,
		RequestedAt: time.Now().Format("15:04:05"),
	}
	c.mu.Unlock()
	c.notify()
	fmt.Fprintf(c.out, "\n[确认] 主控端 %s (%s) 请求连接，输入 y 允许 / n 拒绝\n", p.ClientName, p.RemoteAddr)
	allow := false
	select {
	case allow = <-c.confirmCh:
	case <-time.After(28 * time.Second):
		c.logf("确认超时，已自动拒绝")
	}
	c.mu.Lock()
	c.waitingYes = false
	c.pendingConfirm = nil
	c.mu.Unlock()
	c.notify()
	dec, _ := protocol.MarshalPayload(protocol.PairDecisionPayload{Allow: allow})
	_ = conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypePairDecision,
		Payload: dec,
	})
}

func (c *Client) handleReq(parentCtx context.Context, conn *wsutil.Conn, msg protocol.Envelope) {
	reqCtx, cancel := context.WithCancel(parentCtx)
	c.mu.Lock()
	c.cancels[msg.ID] = cancel
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		delete(c.cancels, msg.ID)
		c.mu.Unlock()
	}()

	var (
		res any
		err error
	)

	switch msg.Action {
	case protocol.ActionSysInfo:
		res = protocol.SysInfoResp{
			Hostname: c.hostname,
			OS:       runtime.GOOS,
			Arch:     runtime.GOARCH,
			Username: c.username,
			HomeDir:  c.homeDir,
			Cwd:      c.fs.DefaultCwd(),
			Shell:    c.shell,
			RootDir:  c.fs.RootDir(),
			ReadOnly: c.fs.ReadOnly(),
		}

	case protocol.ActionExec:
		if c.fs.ReadOnly() {
			err = fmt.Errorf("agent is running in read-only mode")
			break
		}
		var req protocol.ExecReq
		if err = json.Unmarshal(msg.Payload, &req); err != nil {
			break
		}
		if strings.TrimSpace(req.Command) == "" {
			err = fmt.Errorf("command is required")
			break
		}
		cwd := c.fs.DefaultCwd()
		if strings.TrimSpace(req.Cwd) != "" {
			cwd, err = c.fs.Resolve(req.Cwd)
			if err != nil {
				break
			}
		}
		resp := executil.Run(reqCtx, req, c.shell, cwd)
		c.logf("EXEC [%s] %s (exit=%d, %dms)", resp.Shell, truncate(req.Command, 80), resp.ExitCode, resp.DurationMs)
		res = resp

	case protocol.ActionListDir:
		var req protocol.ListDirReq
		if len(msg.Payload) > 0 {
			err = json.Unmarshal(msg.Payload, &req)
		}
		if err == nil {
			res, err = c.fs.ListDir(req)
		}

	case protocol.ActionStatFile:
		var req protocol.StatReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.Stat(req)
		}

	case protocol.ActionReadFile:
		var req protocol.ReadFileReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.ReadFile(req)
			if err == nil {
				c.logf("READ %s", req.Path)
			}
		}

	case protocol.ActionWriteFile:
		var req protocol.WriteFileReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.WriteFile(req)
			if err == nil {
				c.logf("WRITE %s (%d bytes)", req.Path, len(req.Content))
			}
		}

	case protocol.ActionMkdir:
		var req protocol.MkdirReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.Mkdir(req)
			if err == nil {
				c.logf("MKDIR %s", req.Path)
			}
		}

	case protocol.ActionDeletePath:
		var req protocol.DeleteReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var delResp protocol.DeleteResp
			delResp, err = c.fs.Delete(req)
			res = delResp
			if err == nil {
				mode := "永久"
				if delResp.Trashed {
					mode = "回收站"
				}
				c.logf("DELETE [%s] %s (recursive=%v)", mode, delResp.Path, req.Recursive)
			} else {
				c.logf("DELETE [失败] %s: %v", req.Path, err)
			}
		}

	case protocol.ActionUploadBegin:
		var req protocol.UploadBeginReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.UploadBegin(req)
			if err == nil {
				c.logf("UPLOAD START %s (%d bytes)", req.Path, req.Size)
			}
		}

	case protocol.ActionUploadChunk:
		var req protocol.UploadChunkReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.UploadChunk(req)
		}

	case protocol.ActionUploadCommit:
		var req protocol.UploadCommitReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var committed protocol.UploadCommitResp
			committed, err = c.fs.UploadCommit(req)
			res = committed
			if err == nil {
				c.logf("UPLOAD DONE %s (%d bytes)", committed.Path, committed.Size)
			}
		}

	case protocol.ActionUploadAbort:
		var req protocol.UploadAbortReq
		_ = json.Unmarshal(msg.Payload, &req)
		c.fs.UploadAbort(req)
		res = map[string]bool{"ok": true}

	case protocol.ActionDownloadBegin:
		var req protocol.DownloadBeginReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.DownloadBegin(req)
			if err == nil {
				c.logf("DOWNLOAD START %s", req.Path)
			}
		}

	case protocol.ActionDownloadChunk:
		var req protocol.DownloadChunkReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.fs.DownloadChunk(req)
		}

	case protocol.ActionDownloadEnd:
		var req protocol.DownloadEndReq
		_ = json.Unmarshal(msg.Payload, &req)
		c.fs.DownloadEnd(req)
		res = map[string]bool{"ok": true}

	default:
		err = fmt.Errorf("unknown action: %s", msg.Action)
	}

	env := protocol.Envelope{
		Type:   protocol.TypeResp,
		ID:     msg.ID,
		Action: msg.Action,
	}
	if err != nil {
		env.Error = err.Error()
	} else {
		p, merr := protocol.MarshalPayload(res)
		if merr != nil {
			env.Error = merr.Error()
		} else {
			env.Payload = p
		}
	}
	_ = conn.WriteJSON(env)
}

func (c *Client) cancelReq(id string) {
	c.mu.Lock()
	fn, ok := c.cancels[id]
	c.mu.Unlock()
	if ok {
		fn()
	}
}

func (c *Client) cancelAll() {
	c.mu.Lock()
	fns := make([]context.CancelFunc, 0, len(c.cancels))
	for _, fn := range c.cancels {
		fns = append(fns, fn)
	}
	c.cancels = make(map[string]context.CancelFunc)
	c.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (c *Client) readStdinLoop() {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.ToLower(scanner.Text()))
		c.mu.Lock()
		waiting := c.waitingYes
		c.mu.Unlock()
		if waiting {
			allow := line == "y" || line == "yes"
			select {
			case c.confirmCh <- allow:
			default:
			}
			continue
		}
		switch line {
		case "r":
			if c.cfg.StaticCode != "" {
				c.logf("当前使用固定验证码，不支持随机刷新")
			} else {
				c.RefreshCode()
			}
		case "d":
			c.Kick()
		case "q", "quit", "exit":
			c.Stop()
			return
		}
	}
}

func (c *Client) printCard() {
	c.mu.Lock()
	id := protocol.FormatDeviceID(c.deviceID)
	code := protocol.FormatAccessCode(c.accessCode)
	c.mu.Unlock()

	root := c.fs.RootDir()
	if root == "" {
		root = "不限制"
	}
	mode := "命令执行 + 文件读写"
	if c.fs.ReadOnly() {
		mode = "只读模式 (仅允许读取/列目录/下载)"
	}

	fmt.Fprintln(c.out, "")
	fmt.Fprintln(c.out, "==========================================")
	fmt.Fprintln(c.out, "        AgentRelay 被控端已上线")
	fmt.Fprintln(c.out, "==========================================")
	fmt.Fprintf(c.out, "  识别码 (ID) : %s\n", id)
	fmt.Fprintf(c.out, "  验证码      : %s\n", code)
	fmt.Fprintf(c.out, "  中继服务器  : %s\n", c.cfg.ServerURL)
	fmt.Fprintf(c.out, "  权限模式    : %s\n", mode)
	fmt.Fprintf(c.out, "  目录限制    : %s\n", root)
	fmt.Fprintf(c.out, "  默认 Shell  : %s\n", c.shell)
	if !c.cfg.NoInteractive {
		fmt.Fprintln(c.out, "------------------------------------------")
		fmt.Fprintln(c.out, "  操作: [r]+回车 刷新验证码 | [d]+回车 断开并刷新 | [q]+回车 退出")
	}
	fmt.Fprintln(c.out, "==========================================")
}

func (c *Client) logf(format string, args ...any) {
	ts := time.Now().Format("15:04:05")
	msg := fmt.Sprintf(format, args...)
	kind := "INFO"
	switch {
	case strings.HasPrefix(msg, "EXEC "):
		kind = "EXEC"
	case strings.HasPrefix(msg, "READ "):
		kind = "READ"
	case strings.HasPrefix(msg, "WRITE "):
		kind = "WRITE"
	case strings.HasPrefix(msg, "UPLOAD "):
		kind = "UPLOAD"
	case strings.HasPrefix(msg, "DOWNLOAD "):
		kind = "DOWNLOAD"
	case strings.HasPrefix(msg, "DELETE "):
		kind = "DELETE"
	case strings.HasPrefix(msg, "MKDIR "):
		kind = "MKDIR"
	case strings.HasPrefix(msg, "[安全]"):
		kind = "SAFE"
	}
	c.mu.Lock()
	c.logs = append(c.logs, LogEntry{Time: ts, Kind: kind, Message: msg})
	if len(c.logs) > 200 {
		c.logs = c.logs[len(c.logs)-200:]
	}
	out := c.out
	logFile := c.cfg.LogFile
	c.mu.Unlock()
	fmt.Fprintf(out, "[%s] %s\n", ts, msg)
	if logFile != "" {
		c.appendAuditLog(logFile, kind, msg)
	}
	c.notify()
}

func (c *Client) appendAuditLog(path, kind, msg string) {
	c.logFileMu.Lock()
	defer c.logFileMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	if info, err := os.Stat(path); err == nil && info.Size() >= maxAuditLogBytes {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), kind, msg)
}

func normalizeAgentURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.HasPrefix(u, "https://") {
		u = "wss://" + strings.TrimPrefix(u, "https://")
	} else if strings.HasPrefix(u, "http://") {
		u = "ws://" + strings.TrimPrefix(u, "http://")
	} else if !strings.HasPrefix(u, "ws://") && !strings.HasPrefix(u, "wss://") {
		u = "wss://" + u
	}
	if !strings.HasSuffix(u, "/ws/agent") {
		u += "/ws/agent"
	}
	return u
}

func truncate(s string, max int) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "..."
}
