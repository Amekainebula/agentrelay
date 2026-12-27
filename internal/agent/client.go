package agent

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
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

	"agentrelay/internal/desktop"
	"agentrelay/internal/executil"
	"agentrelay/internal/fsutil"
	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
	"agentrelay/internal/wsutil"
)

// Config configures the target machine agent.
type Config struct {
	HostInstanceID   string
	ServerURL        string
	ServerKey        string
	DeviceID         string // optional preferred ID
	StaticCode       string // optional fixed access code
	RootDir          string // optional sandbox root
	ReadOnly         bool
	RequireConfirm   bool
	Shell            string
	TLSPin           string
	FilesOnly        bool
	AllowDesktop     bool
	NoInteractive    bool
	LogFile          string                                  // optional path for persistent audit log
	ProxyMode        string                                  // "" / "default" | "direct" | "custom"
	ProxyURL         string                                  // e.g. http://127.0.0.1:7897 or socks5://127.0.0.1:1080
	LocalAddr        string                                  // optional local outbound bind IP or ip:port
	TrustedPeers     []protocol.TrustedPeer                  // initial host whitelist
	SaveTrustedPeers func([]protocol.TrustedPeer) error      // serialized, without the client state lock
	OnTrustResult    func(id uint64, ok bool, reason string) // Android storage acknowledgement
	OnTrustedChanged func([]protocol.TrustedPeer)            // called whenever whitelist mutates
	ProtectedPaths   []string                                // additional local config paths forbidden to remote file ops
	OnBindOffer      func(BindOffer)                         // optional callback for stdin bind_offer command
	OnCmdError       func(string)                            // optional callback for stdin JSON command errors
	OnDesktopActive  func(active bool)                       // called on remote desktop active/inactive transitions
}

const maxAuditLogBytes = 5 << 20 // 5 MiB rotation cap

// ConfirmRequest describes a pending interactive pairing approval.
type ConfirmRequest struct {
	Scope       string `json:"scope"`
	ExpiresAt   int64  `json:"expires_at"`
	ClientName  string `json:"client_name"`
	RemoteAddr  string `json:"remote_addr"`
	RequestedAt string `json:"requested_at"`
}

// LogEntry records one activity event for the UI/log viewer.
type LogEntry struct {
	Seq     uint64 `json:"seq"`
	Time    string `json:"time"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// Snapshot captures a thread-safe view of the agent state.
type Snapshot struct {
	Active           []TransferProgress          `json:"active_transfers,omitempty"`
	Rotations        uint64                      `json:"rotations"`
	Connected        bool                        `json:"connected"`
	Ready            bool                        `json:"ready"`
	DeviceID         string                      `json:"device_id"`
	FormattedID      string                      `json:"formatted_id"`
	AccessCode       string                      `json:"access_code"`
	FormattedCode    string                      `json:"formatted_code"`
	ServerURL        string                      `json:"server_url"`
	Paired           string                      `json:"paired"`
	ReadOnly         bool                        `json:"read_only"`
	FilesOnly        bool                        `json:"files_only"`
	AllowDesktop     bool                        `json:"allow_desktop"`
	DesktopActive    bool                        `json:"desktop_active,omitempty"`
	DesktopPaused    bool                        `json:"desktop_paused,omitempty"`
	RootDir          string                      `json:"root_dir"`
	Shell            string                      `json:"shell"`
	RequireConfirm   bool                        `json:"require_confirm"`
	HasStaticCode    bool                        `json:"has_static_code"`
	LastError        string                      `json:"last_error,omitempty"`
	PendingConfirm   *ConfirmRequest             `json:"pending_confirm,omitempty"`
	PendingElevation *ElevationRequest           `json:"pending_elevation,omitempty"`
	TrustedPeers     []protocol.TrustedPeer      `json:"trusted_peers,omitempty"`
	ActiveBindCount  int                         `json:"active_bind_count,omitempty"`
	PairedAuthMode   string                      `json:"paired_auth_mode,omitempty"`
	PairedKeyID      string                      `json:"paired_key_id,omitempty"`
	PairedTrusted    bool                        `json:"paired_trusted,omitempty"`
	PairedCanTrust   bool                        `json:"paired_can_trust,omitempty"`
	SessionElevated  bool                        `json:"session_elevated,omitempty"`
	SessionFSError   string                      `json:"session_fs_error,omitempty"`
	SessionPerms     *protocol.DevicePermissions `json:"session_perms,omitempty"`
	LogFile          string                      `json:"log_file,omitempty"`
	Logs             []LogEntry                  `json:"logs"`
}

// Client manages the target machine connection and RPC dispatch.
type Client struct {
	active            map[string]*trackedTransfer
	rotating          bool
	rotations, logSeq uint64
	cfg               Config
	fs                *fsutil.Manager
	hostname          string
	username          string
	homeDir           string
	shell             string

	mu                sync.Mutex
	deviceID          string
	accessCode        string
	conn              *wsutil.Conn
	connected         bool
	ready             bool
	relayBinary       bool
	paired            string
	lastError         string
	pendingConfirm    *ConfirmRequest
	logs              []LogEntry
	onChange          func()
	cancels           map[string]*context.CancelFunc
	approvedBind      string
	confirmCh         chan bool
	waitingYes        bool
	overlay           *desktop.Overlay
	lastCapture       *desktop.CaptureResult
	desktopActive     bool
	inputs            inputLane
	desktopPaused     bool
	desktopSeq        uint64
	desktopReleaseSeq uint64

	// Whitelist, bind tokens, per-session permissions, and one-time elevation
	peerWriteMu      sync.Mutex // serialize whitelist edits, including persistence
	trustedPeers     []protocol.TrustedPeer
	bindSlots        map[string]*pendingBindSlot
	seenNonces       map[string]time.Time
	pairedClientName string
	pairedAuthMode   string
	pairedKeyID      string
	pairedPubKeyHex  string
	pairedTrusted    bool
	sessionBasePerms *protocol.DevicePermissions
	sessionElevation *protocol.DevicePermissions
	sessionFSObj     *fsutil.Manager
	sessionFSError   string
	pendingElevation *ElevationRequest
	waitingElevate   bool
	elevateCh        chan bool

	quitCh    chan struct{}
	once      sync.Once
	out       io.Writer
	logFileMu sync.Mutex
}

// New creates a new target agent Client.
func New(cfg Config) (*Client, error) {
	if _, err := netutil.RelayTLS(cfg.ServerURL, cfg.TLSPin); err != nil {
		return nil, err
	}
	// Directory restrictions are enforceable for file RPCs, not arbitrary shells or desktop input.
	cfg.FilesOnly = cfg.FilesOnly || strings.TrimSpace(cfg.RootDir) != "" || cfg.ReadOnly
	cfg.AllowDesktop = cfg.AllowDesktop && !cfg.ReadOnly && strings.TrimSpace(cfg.RootDir) == ""
	fsMgr, err := fsutil.New(cfg.RootDir, cfg.ReadOnly)
	if err != nil {
		return nil, err
	}
	if len(cfg.ProtectedPaths) > 0 {
		fsMgr.AddProtectedPaths(cfg.ProtectedPaths...)
	}
	host := strings.TrimSpace(os.Getenv("AGENTRELAY_HOSTNAME"))
	if host == "" {
		host, _ = os.Hostname()
	}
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
	cl := &Client{
		cfg:        cfg,
		fs:         fsMgr,
		hostname:   host,
		username:   username,
		homeDir:    homeDir,
		shell:      executil.DefaultShell(cfg.Shell),
		deviceID:   protocol.NormalizeDeviceID(cfg.DeviceID),
		accessCode: code,
		cancels:    make(map[string]*context.CancelFunc),
		confirmCh:  make(chan bool, 1),
		quitCh:     make(chan struct{}),
		out:        os.Stdout,
		bindSlots:  make(map[string]*pendingBindSlot),
		seenNonces: make(map[string]time.Time),
	}
	for _, p := range cfg.TrustedPeers {
		pub := strings.ToLower(strings.TrimSpace(p.PubKeyHex))
		if kid, kerr := protocol.KeyIDFromPubKeyHex(pub); kerr == nil {
			p.KeyID = kid
			p.PubKeyHex = pub
			p.Permissions = protocol.NormalizePermissions(p.Permissions)
			cl.trustedPeers = append(cl.trustedPeers, p)
		}
	}
	cl.overlay = desktop.NewOverlay(func() {
		cl.StopDesktopControl()
	})
	return cl, nil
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
	var pendElev *ElevationRequest
	if c.pendingElevation != nil {
		cp := *c.pendingElevation
		pendElev = &cp
	}
	c.pruneBindTokensLocked(time.Now())
	var sessPerms *protocol.DevicePermissions
	if c.paired != "" {
		ep := c.effectivePermsLocked()
		sessPerms = &ep
	}
	id, code := c.deviceID, c.accessCode
	if !c.ready {
		id, code = "", ""
	}
	var active []TransferProgress
	for _, t := range c.active {
		active = append(active, t.TransferProgress)
	}
	return Snapshot{Active: active, Rotations: c.rotations,
		Connected:        c.connected,
		Ready:            c.ready,
		DeviceID:         id,
		FormattedID:      protocol.FormatDeviceID(id),
		AccessCode:       code,
		FormattedCode:    protocol.FormatAccessCode(code),
		ServerURL:        c.cfg.ServerURL,
		Paired:           c.paired,
		ReadOnly:         c.fs.ReadOnly(),
		FilesOnly:        c.cfg.FilesOnly,
		AllowDesktop:     c.cfg.AllowDesktop && !c.desktopPaused,
		DesktopActive:    c.desktopActive,
		DesktopPaused:    c.desktopPaused,
		RootDir:          c.fs.RootDir(),
		Shell:            c.shell,
		RequireConfirm:   c.cfg.RequireConfirm,
		HasStaticCode:    c.cfg.StaticCode != "",
		LastError:        c.lastError,
		PendingConfirm:   pend,
		PendingElevation: pendElev,
		TrustedPeers:     c.copyTrustedPeersLocked(),
		ActiveBindCount:  len(c.bindSlots),
		PairedAuthMode:   c.pairedAuthMode,
		PairedKeyID:      c.pairedKeyID,
		PairedTrusted:    c.pairedTrusted,
		PairedCanTrust:   c.paired != "" && c.pairedPubKeyHex != "" && !c.pairedTrusted,
		SessionElevated:  c.sessionElevation != nil,
		SessionPerms:     sessPerms, SessionFSError: c.sessionFSError,
		LogFile: c.cfg.LogFile,
		Logs:    logs,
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
	defer c.mu.Unlock()
	if !c.waitingYes {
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
	defer c.fs.CleanupAll()
	defer c.overlay.Close()
	if !c.cfg.NoInteractive || c.cfg.OnTrustResult != nil {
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
		c.overlay.Hide()
		desktop.StopAudioCapture()
		c.fs.Suspend()
		c.cancelAll()

		c.mu.Lock()
		c.connected = false
		c.rotating = false
		c.ready = false
		c.paired = ""
		c.lastCapture = nil
		c.desktopActive = false
		c.desktopPaused = false
		c.clearSessionTrustLocked()
		c.clearProgressLocked()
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
		c.inputs.invalidate(0)
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
	})
}

// RefreshCode rotates the access code (unless static) and updates the relay.
func (c *Client) RefreshCode() error {
	newCode, err := protocol.GenerateAccessCode(protocol.AccessCodeLength)
	if err != nil {
		return err
	}
	c.mu.Lock()
	if !c.ready || c.conn == nil || c.cfg.StaticCode != "" {
		c.mu.Unlock()
		return fmt.Errorf("当前未就绪或使用固定验证码，无法刷新")
	}
	c.accessCode = newCode
	c.ready = false
	c.rotating = true
	id, conn := c.deviceID, c.conn
	c.mu.Unlock()
	c.notify()
	if err := c.sendSetAuth(conn, id, newCode); err != nil {
		_ = conn.Close()
		return err
	}
	return nil
}

// Kick requests disconnection. The relay confirms via unpaired/auth_updated.
func (c *Client) Kick() error {
	c.mu.Lock()
	conn, paired := c.conn, c.paired
	c.inputs.invalidate(0)
	c.mu.Unlock()
	if conn == nil || paired == "" {
		return fmt.Errorf("当前无主控连接")
	}
	if err := conn.WriteJSON(protocol.Envelope{Type: protocol.TypeKick}); err != nil {
		return err
	}
	c.cancelAll()
	c.fs.CleanupAll()
	if c.cfg.StaticCode == "" {
		return c.RefreshCode()
	}
	return nil
}

func (c *Client) runOnce(ctx context.Context) error {
	wsURL := normalizeAgentURL(c.cfg.ServerURL)
	tlsConfig, err := netutil.RelayTLS(wsURL, c.cfg.TLSPin)
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		TLSClientConfig:  tlsConfig,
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
	c.relayBinary = regInfo.BinaryFrames
	c.lastError = ""
	code := c.accessCode
	c.mu.Unlock()

	if err := c.sendSetAuth(conn, regInfo.DeviceID, code); err != nil {
		return err
	}
	c.notify()

	// Process screen captures and desktop releases in strict FIFO arrival order so
	// pipelined dirty-tile captures never race for FrameIDs and desktop_release
	// strictly follows all prior captures.
	desktopCh := make(chan func(), 16)
	var desktopWG sync.WaitGroup
	desktopWG.Add(1)
	go func() {
		defer desktopWG.Done()
		for job := range desktopCh {
			job()
		}
	}()
	defer func() {
		close(desktopCh)
		desktopWG.Wait()
	}()
	inputJobs, stopInput := c.startInputWorker()
	defer stopInput()

	for {
		var msg protocol.Envelope
		if err := conn.ReadEnvelope(&msg); err != nil {
			return err
		}
		switch msg.Type {
		case protocol.TypeAuthUpdated:
			c.mu.Lock()
			c.ready = true
			if c.rotating {
				c.rotations++
				c.rotating = false
			}
			c.mu.Unlock()
			c.printCard()
			c.notify()

		case protocol.TypePaired:
			var p protocol.PairedPayload
			_ = json.Unmarshal(msg.Payload, &p)
			c.handlePairedEvent(conn, p)

		case protocol.TypeUnpaired:
			c.inputs.invalidate(0)
			c.overlay.Hide()
			desktop.StopAudioCapture()
			desktop.ReleaseCaptureBuffers()
			c.mu.Lock()
			c.paired = ""
			c.lastCapture = nil
			wasActive := c.desktopActive
			c.desktopActive = false
			c.desktopPaused = false
			c.desktopReleaseSeq = c.desktopSeq
			c.clearSessionTrustLocked()
			c.clearProgressLocked()
			cb := c.cfg.OnDesktopActive
			c.mu.Unlock()
			if wasActive && cb != nil {
				cb(false)
			}
			c.cancelAll()
			c.fs.Suspend()
			if msg.Error != "" {
				c.logf("主控端已断开: %s", msg.Error)
			} else {
				c.logf("主控端已断开")
			}
			c.notify()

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
			switch msg.Action {
			case protocol.ActionDesktopOpen, protocol.ActionDesktopInput, protocol.ActionDesktopClose:
				// Negotiated windows are smaller than the queue. Never block the reader
				// behind an overflowing sender: release this stream and reject the RPC.
				if len(inputJobs) == cap(inputJobs) {
					c.inputs.invalidate(0)
					if err := conn.WriteEnvelope(protocol.Envelope{Type: protocol.TypeResp, ID: msg.ID, Action: msg.Action, Error: "键鼠输入队列已满"}); err != nil {
						return err
					}
					continue
				}
				inputJobs <- c.prepareStreamInput(ctx, conn, msg)
			case protocol.ActionScreenCapture:
				seq := c.nextDesktopSeq()
				desktopCh <- c.prepareReq(ctx, conn, msg, seq)
			case protocol.ActionDesktopRelease:
				seq := c.markDesktopReleased()
				desktopCh <- c.prepareReq(ctx, conn, msg, seq)
			case protocol.ActionMouseInput, protocol.ActionKeyboardInput, protocol.ActionDesktopBatch, protocol.ActionUITree:
				seq := c.nextDesktopSeq()
				run := c.prepareReq(ctx, conn, msg, seq)
				go run()
			default:
				run := c.prepareReq(ctx, conn, msg, 0)
				go run()
			}

		case protocol.TypeError:
			c.logf("中继提示: %s", msg.Error)
		}
	}
}

func (c *Client) sendSetAuth(conn *wsutil.Conn, deviceID, code string) error {
	c.mu.Lock()
	payload := c.buildSetAuthPayloadLocked(deviceID, code)
	c.mu.Unlock()
	p, _ := protocol.MarshalPayload(payload)
	return conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypeSetAuth,
		Payload: p,
	})
}

func (c *Client) handlePairConfirm(conn *wsutil.Conn, p protocol.PairConfirmPayload) {
	c.mu.Lock()
	ch := make(chan bool, 1)
	c.confirmCh = ch
	c.waitingYes = true
	scope := c.confirmScopeLocked(p)
	c.pendingConfirm = &ConfirmRequest{Scope: scope,
		ClientName:  p.ClientName,
		RemoteAddr:  p.RemoteAddr,
		ExpiresAt:   time.Now().Add(28 * time.Second).UnixMilli(),
		RequestedAt: time.Now().Format("15:04:05"),
	}
	c.mu.Unlock()
	c.notify()
	fmt.Fprintf(c.out, "\n[确认] 主控端 %s (%s) 请求连接，%s，输入 y 允许 / n 拒绝\n", p.ClientName, p.RemoteAddr, scope)
	allow := false
	select {
	case allow = <-ch:
	case <-time.After(28 * time.Second):
		c.logf("确认超时，已自动拒绝")
	}
	c.mu.Lock()
	if c.confirmCh != ch {
		c.mu.Unlock()
		return
	}
	if allow {
		c.approvedBind = p.BindID
	}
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

// Register cancellation before dispatch. A cancel may be the very next frame.
func (c *Client) prepareReq(parentCtx context.Context, conn *wsutil.Conn, msg protocol.Envelope, desktopSeq uint64) func() {
	var queued time.Time
	if msg.Action == protocol.ActionScreenCapture {
		queued = time.Now()
	}
	return c.prepareTask(parentCtx, msg.ID, nil, func(reqCtx context.Context) {
		var queueUS int64
		if !queued.IsZero() {
			queueUS = time.Since(queued).Microseconds()
		}
		c.handleReq(reqCtx, conn, msg, desktopSeq, queueUS)
	})
}

func (c *Client) prepareTask(parent context.Context, id string, revoked func(), run func(context.Context)) func() {
	task, cancel := context.WithCancel(parent)
	stop := context.CancelFunc(func() {
		cancel()
		if revoked != nil {
			revoked()
		}
	})
	c.mu.Lock()
	c.cancels[id] = &stop
	c.mu.Unlock()
	return func() {
		defer func() {
			cancel()
			c.mu.Lock()
			if c.cancels[id] == &stop {
				delete(c.cancels, id)
			}
			c.mu.Unlock()
		}()
		if task.Err() == nil {
			run(task)
		}
	}
}

func (c *Client) handleReq(reqCtx context.Context, conn *wsutil.Conn, msg protocol.Envelope, desktopSeq uint64, queueUS int64) {
	var (
		res any
		err error
	)

	var respBin []byte
	c.mu.Lock()
	relayBin := c.relayBinary
	c.mu.Unlock()
	fs, perms := c.sessionAccess()

	switch msg.Action {
	case protocol.ActionSysInfo:
		c.mu.Lock()
		dp := c.desktopPaused
		devID := c.deviceID
		authMode := c.pairedAuthMode
		trusted := c.pairedTrusted
		keyID := c.pairedKeyID
		elevated := c.sessionElevation != nil
		c.mu.Unlock()
		ep := perms
		cwd := ""
		if fs != nil {
			cwd = fs.DefaultCwd()
		}
		res = protocol.SysInfoResp{
			Hostname:        c.hostname,
			OS:              runtime.GOOS,
			Arch:            runtime.GOARCH,
			Username:        c.username,
			HomeDir:         c.homeDir,
			Cwd:             cwd,
			Shell:           c.shell,
			RootDir:         perms.RootDir,
			ReadOnly:        perms.ReadOnly,
			FilesOnly:       !perms.AllowExec,
			AllowFiles:      perms.AllowFiles,
			AllowDesktop:    perms.AllowDesktop && !dp,
			DesktopViewOnly: perms.DesktopViewOnly,
			HostDeviceID:    devID, HostInstanceID: c.cfg.HostInstanceID,
			AuthMode:    authMode,
			Trusted:     trusted,
			PeerKeyID:   keyID,
			Elevated:    elevated,
			Permissions: &ep,
		}

	case protocol.ActionElevateRequest:
		var req protocol.ElevateReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = c.handleElevationRequest(reqCtx, req)
		}

	case protocol.ActionExec:
		if perms.ReadOnly {
			err = fmt.Errorf("当前会话为只读模式，禁止执行命令（可申请单次提权）")
			break
		}
		if !perms.AllowExec {
			err = fmt.Errorf("当前会话权限禁止执行命令（可申请单次提权）")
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
		if fs == nil {
			fs = c.fs
		}
		cwd := fs.DefaultCwd()
		if strings.TrimSpace(req.Cwd) != "" {
			cwd, err = fs.Resolve(req.Cwd)
			if err != nil {
				break
			}
		}
		resp := executil.Run(reqCtx, req, c.shell, cwd)
		c.logf("EXEC (exit=%d, %dms)", resp.ExitCode, resp.DurationMs)
		res = resp

	case protocol.ActionListDir:
		if !perms.AllowFiles {
			err = fmt.Errorf("当前会话未开启文件访问权限（可申请单次提权）")
			break
		}
		var req protocol.ListDirReq
		if len(msg.Payload) > 0 {
			err = json.Unmarshal(msg.Payload, &req)
		}
		if err == nil {
			res, err = fs.ListDir(req)
		}

	case protocol.ActionStatFile:
		if !perms.AllowFiles {
			err = fmt.Errorf("当前会话未开启文件访问权限（可申请单次提权）")
			break
		}
		var req protocol.StatReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = fs.Stat(req)
		}

	case protocol.ActionReadFile:
		if !perms.AllowFiles {
			err = fmt.Errorf("当前会话未开启文件访问权限（可申请单次提权）")
			break
		}
		var req protocol.ReadFileReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = fs.ReadFile(req)
			if err == nil {
				c.logf("READ %s", req.Path)
			}
		}

	case protocol.ActionWriteFile, protocol.ActionEditFile:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = fmt.Errorf("当前会话无文件写入权限（可申请单次提权）")
			break
		}
		var req protocol.WriteFileReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			if msg.Action == protocol.ActionEditFile && (req.ExpectedRevision == "" || req.Append || req.MkdirParents) {
				err = fmt.Errorf("编辑需要完整文件版本")
				break
			}
			res, err = fs.WriteFile(req)
			if err == nil {
				c.logf("WRITE %s (%d bytes)", req.Path, len(req.Content))
			}
		}

	case protocol.ActionMkdir:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = fmt.Errorf("当前会话无新建目录权限（可申请单次提权）")
			break
		}
		var req protocol.MkdirReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			res, err = fs.Mkdir(req)
			if err == nil {
				c.logf("MKDIR %s", req.Path)
			}
		}

	case protocol.ActionDeletePath:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = fmt.Errorf("当前会话无删除文件权限（可申请单次提权）")
			break
		}
		var req protocol.DeleteReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var delResp protocol.DeleteResp
			delResp, err = fs.Delete(req)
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

	case protocol.ActionCopyPath:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = fmt.Errorf("当前会话无复制文件权限（可申请单次提权）")
			break
		}
		var req protocol.CopyReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var copyResp protocol.CopyResp
			copyResp, err = fs.CopyContext(reqCtx, req)
			res = copyResp
			if err == nil {
				c.logf("COPY %s -> %s", copyResp.Src, copyResp.Dst)
			} else {
				c.logf("COPY [失败] %s -> %s: %v", req.Src, req.Dst, err)
			}
		}

	case protocol.ActionMovePath:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = fmt.Errorf("当前会话无移动/重命名文件权限（可申请单次提权）")
			break
		}
		var req protocol.MoveReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var moveResp protocol.MoveResp
			moveResp, err = fs.MoveContext(reqCtx, req)
			res = moveResp
			if err == nil {
				c.logf("MOVE %s -> %s", moveResp.Src, moveResp.Dst)
			} else {
				c.logf("MOVE [失败] %s -> %s: %v", req.Src, req.Dst, err)
			}
		}

	case protocol.ActionUploadBegin:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = fmt.Errorf("当前会话无文件上传权限（可申请单次提权）")
			break
		}
		var req protocol.UploadBeginReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var beginResp protocol.UploadBeginResp
			beginResp, err = fs.UploadBegin(req)
			if err == nil {
				beginResp.Binary = relayBin
				res = beginResp
				c.beginProgress(beginResp.TransferID, beginResp.Path, "recv", req.Size, beginResp.Offset)
				c.logf("UPLOAD START %s (%d bytes)", req.Path, req.Size)
			}
		}

	case protocol.ActionUploadChunk:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = errors.New("当前会话无此文件传输权限")
			break
		}
		var req protocol.UploadChunkReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			if err = c.waitProgress(reqCtx, req.TransferID); err != nil {
				break
			}
			if len(msg.Binary) > 0 {
				res, err = fs.UploadChunkRaw(req.TransferID, req.Offset, msg.Binary)
			} else {
				res, err = fs.UploadChunk(req)
			}
			if ack, ok := res.(protocol.UploadChunkResp); ok && err == nil {
				c.advanceProgress(req.TransferID, ack.Received)
			}
		}

	case protocol.ActionUploadCommit:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = errors.New("当前会话无此文件传输权限")
			break
		}
		var req protocol.UploadCommitReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var committed protocol.UploadCommitResp
			committed, err = fs.UploadCommit(req)
			c.endProgress(req.TransferID)
			res = committed
			if err == nil {
				c.logf("UPLOAD DONE %s (%d bytes)", committed.Path, committed.Size)
			}
		}

	case protocol.ActionUploadAbort:
		if !perms.AllowFiles || perms.FilesReadOnly() {
			err = errors.New("当前会话无此文件传输权限")
			break
		}
		var req protocol.UploadAbortReq
		_ = json.Unmarshal(msg.Payload, &req)
		fs.UploadAbort(req)
		c.endProgress(req.TransferID)
		res = map[string]bool{"ok": true}

	case protocol.ActionDownloadBegin:
		if !perms.AllowFiles {
			err = fmt.Errorf("当前会话未开启文件下载权限（可申请单次提权）")
			break
		}
		var req protocol.DownloadBeginReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var beginResp protocol.DownloadBeginResp
			beginResp, err = fs.DownloadBegin(req)
			if err == nil {
				beginResp.Binary = relayBin
				res = beginResp
				c.beginProgress(beginResp.TransferID, beginResp.Path, "send", beginResp.Size, 0)
				c.logf("DOWNLOAD START %s", req.Path)
			}
		}

	case protocol.ActionDownloadChunk:
		if !perms.AllowFiles {
			err = errors.New("当前会话无此文件传输权限")
			break
		}
		var req protocol.DownloadChunkReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			if err = c.waitProgress(reqCtx, req.TransferID); err != nil {
				break
			}
			if req.Binary && relayBin {
				res, respBin, err = fs.DownloadChunkRaw(req)
			} else {
				res, err = fs.DownloadChunk(req)
			}
			if ack, ok := res.(protocol.DownloadChunkResp); ok && err == nil {
				n := len(respBin)
				if n == 0 {
					n = len(strings.TrimRight(ack.DataBase64, "=")) * 6 / 8
				}
				c.advanceProgress(req.TransferID, req.Offset+int64(n))
			}
		}

	case protocol.ActionDownloadEnd:
		if !perms.AllowFiles {
			err = errors.New("当前会话无此文件传输权限")
			break
		}
		var req protocol.DownloadEndReq
		_ = json.Unmarshal(msg.Payload, &req)
		fs.DownloadEnd(req)
		if t := c.endProgress(req.TransferID); t != nil && req.Verified && t.Direction == "send" {
			c.logf("DOWNLOAD DONE %s (%d bytes)", t.path, t.Size)
		}
		res = map[string]bool{"ok": true}

	case protocol.ActionDesktopPing:
		if err = c.checkDesktopAllowed(); err != nil {
			break
		}
		var ping protocol.DesktopPing
		if err = json.Unmarshal(msg.Payload, &ping); err == nil {
			res = ping
		}
	case protocol.ActionScreenList:
		if err = c.checkDesktopAllowed(); err != nil {
			break
		}
		var info desktop.ScreenInfo
		info, err = desktop.ListScreens()
		if err == nil {
			displays := make([]protocol.DisplayInfo, 0, len(info.Displays))
			for _, d := range info.Displays {
				displays = append(displays, protocol.DisplayInfo{
					ID:       d.ID,
					Name:     d.Name,
					Primary:  d.Primary,
					Bounds:   protocol.ScreenRect{Left: d.Bounds.Left, Top: d.Bounds.Top, Width: d.Bounds.Width, Height: d.Bounds.Height},
					WorkArea: protocol.ScreenRect{Left: d.WorkArea.Left, Top: d.WorkArea.Top, Width: d.WorkArea.Width, Height: d.WorkArea.Height},
					DPIScale: d.DPIScale,
				})
			}
			caps := []string{protocol.DesktopTimingV1}
			if c.checkDesktopInputAllowed() == nil {
				caps = append(caps, protocol.DesktopInputFIFO)
				if runtime.GOOS == "windows" {
					caps = append(caps, protocol.DesktopCursorV1)
				}
			}
			res = protocol.ScreenListResp{
				DesktopCaps: caps,
				Displays:    displays,
				VirtualRect: protocol.ScreenRect{Left: info.VirtualRect.Left, Top: info.VirtualRect.Top, Width: info.VirtualRect.Width, Height: info.VirtualRect.Height},
				CursorX:     info.CursorX,
				CursorY:     info.CursorY,
			}
		}

	case protocol.ActionScreenCapture:
		if err = c.checkDesktopAllowed(); err != nil {
			break
		}
		if reqCtx.Err() != nil {
			err = reqCtx.Err()
			break
		}
		var req protocol.ScreenCaptureReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			var out protocol.ScreenCaptureResp
			out, respBin, err = c.captureScreenResp(req, relayBin, desktopSeq)
			if err == nil {
				if out.Timing != nil {
					out.Timing.QueueUS = queueUS
				}
				res = out
				if !req.Stream {
					c.logf("SCREEN CAPTURE display=%d %dx%d (%d bytes)", out.DisplayID, out.ImageWidth, out.ImageHeight, out.Bytes)
				}
			}
		}

	case protocol.ActionMouseInput:
		if err = c.checkDesktopInputAllowed(); err != nil {
			break
		}
		if reqCtx.Err() != nil {
			err = reqCtx.Err()
			break
		}
		var req protocol.MouseInputReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			opts := c.buildMouseOpts(req)
			actionLabel := describeMouseAction(opts)
			if req.Stream && strings.EqualFold(strings.TrimSpace(req.Op), "move") {
				c.showDesktopHUDSeq(desktopSeq, "键鼠控制")
			} else {
				c.showDesktopHUDSeq(desktopSeq, actionLabel)
			}
			var mres desktop.MouseResult
			mres, err = desktop.MouseAction(opts)
			if err == nil {
				res = protocol.MouseInputResp{
					MappedX: mres.MappedX,
					MappedY: mres.MappedY,
					CursorX: mres.CursorX,
					CursorY: mres.CursorY,
				}
				if !req.Stream || !strings.EqualFold(strings.TrimSpace(req.Op), "move") {
					c.logf("INPUT MOUSE %s -> (%d,%d)", actionLabel, mres.CursorX, mres.CursorY)
				}
			}
		}

	case protocol.ActionKeyboardInput:
		if err = c.checkDesktopInputAllowed(); err != nil {
			break
		}
		if reqCtx.Err() != nil {
			err = reqCtx.Err()
			break
		}
		var req protocol.KeyboardInputReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			label := describeKeyAction(req)
			if req.Stream {
				c.showDesktopHUDSeq(desktopSeq, "键鼠控制")
			} else {
				c.showDesktopHUDSeq(desktopSeq, label)
			}
			var kres desktop.KeyboardResult
			kres, err = desktop.KeyboardAction(desktop.KeyboardOptions{
				Op:        req.Op,
				Text:      req.Text,
				Key:       req.Key,
				Modifiers: req.Modifiers,
			})
			if err == nil {
				res = protocol.KeyboardInputResp{Op: kres.Op, Count: kres.Count}
				if !req.Stream {
					c.logf("INPUT KEY %s", label)
				}
			}
		}

	case protocol.ActionDesktopBatch:
		if err = c.checkDesktopInputAllowed(); err != nil {
			break
		}
		var req protocol.DesktopBatchReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			if len(req.Steps) > 30 {
				err = fmt.Errorf("单次批量动作最多 30 步（当前 %d 步）", len(req.Steps))
				break
			}
			completed := 0
			lastCX, lastCY := 0, 0
			for i, step := range req.Steps {
				if err = c.checkDesktopInputAllowed(); err != nil {
					break
				}
				if err = reqCtx.Err(); err != nil {
					break
				}
				switch strings.ToLower(strings.TrimSpace(step.Type)) {
				case "mouse":
					if step.Mouse == nil {
						err = fmt.Errorf("第 %d 步缺少 mouse 参数", i+1)
						break
					}
					opts := c.buildMouseOpts(*step.Mouse)
					c.showDesktopHUDSeq(desktopSeq, describeMouseAction(opts))
					var mres desktop.MouseResult
					mres, err = desktop.MouseAction(opts)
					if err == nil {
						lastCX, lastCY = mres.CursorX, mres.CursorY
					}
				case "keyboard":
					if step.Keyboard == nil {
						err = fmt.Errorf("第 %d 步缺少 keyboard 参数", i+1)
						break
					}
					c.showDesktopHUDSeq(desktopSeq, describeKeyAction(*step.Keyboard))
					_, err = desktop.KeyboardAction(desktop.KeyboardOptions{
						Op:        step.Keyboard.Op,
						Text:      step.Keyboard.Text,
						Key:       step.Keyboard.Key,
						Modifiers: step.Keyboard.Modifiers,
					})
				case "wait":
					ms := step.WaitMs
					if ms < 0 {
						ms = 0
					} else if ms > 10000 {
						ms = 10000
					}
					c.showDesktopHUDSeq(desktopSeq, fmt.Sprintf("等待 %dms", ms))
					deadline := time.Now().Add(time.Duration(ms) * time.Millisecond)
					for time.Now().Before(deadline) {
						if err = c.checkDesktopAllowed(); err != nil {
							break
						}
						rem := time.Until(deadline)
						if rem > 50*time.Millisecond {
							rem = 50 * time.Millisecond
						}
						select {
						case <-reqCtx.Done():
							err = reqCtx.Err()
						case <-time.After(rem):
						}
						if err != nil {
							break
						}
					}
				case "focus_window":
					c.showDesktopHUDSeq(desktopSeq, "切换窗口")
					err = desktop.FocusWindow(step.WindowHWND)
				default:
					err = fmt.Errorf("第 %d 步类型不支持: %q", i+1, step.Type)
				}
				if err != nil {
					break
				}
				completed++
			}
			if err == nil {
				out := protocol.DesktopBatchResp{
					Completed: completed,
					Total:     len(req.Steps),
					CursorX:   lastCX,
					CursorY:   lastCY,
				}
				if req.Screenshot != nil {
					if err = c.checkDesktopAllowed(); err == nil {
						var shotMeta protocol.ScreenCaptureResp
						shotMeta, respBin, err = c.captureScreenResp(*req.Screenshot, relayBin, desktopSeq)
						if err == nil {
							out.Screenshot = &shotMeta
							out.CursorX = shotMeta.CursorX
							out.CursorY = shotMeta.CursorY
						}
					}
				}
				if err == nil {
					res = out
					c.logf("INPUT BATCH steps=%d screenshot=%v", completed, req.Screenshot != nil)
				}
			}
		}

	case protocol.ActionDesktopRelease:
		desktop.StopAudioCapture()
		desktop.ReleaseCaptureBuffers()
		c.mu.Lock()
		c.lastCapture = nil
		wasActive := c.desktopActive
		c.desktopActive = false
		if desktopSeq > c.desktopReleaseSeq {
			c.desktopReleaseSeq = desktopSeq
		}
		cb := c.cfg.OnDesktopActive
		c.mu.Unlock()
		if wasActive && cb != nil {
			cb(false)
		}
		if wasActive {
			c.notify()
		}
		if c.overlay != nil {
			c.overlay.Hide()
		}
		c.logf("SCREEN RELEASE 控制端已停止远程桌面画面")
		res = map[string]any{"ok": true}

	case protocol.ActionAudioPull:
		var req protocol.AudioPullReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			if !req.Enable {
				desktop.StopAudioCapture()
				res = protocol.AudioPullResp{Silent: true}
				break
			}
			if err = c.checkDesktopAllowed(); err != nil {
				desktop.StopAudioCapture()
				break
			}
			var chunk desktop.AudioChunk
			chunk, err = desktop.PullAudioChunk(req.MuteHost, req.MaxBytes, 45*time.Millisecond)
			if err == nil {
				out := protocol.AudioPullResp{
					SampleRate: chunk.SampleRate,
					Channels:   chunk.Channels,
					Seq:        chunk.Seq,
					Silent:     chunk.Silent,
					HostMuted:  chunk.HostMuted,
					Mode:       chunk.Mode,
					Bytes:      len(chunk.Data),
				}
				if !chunk.Silent && len(chunk.Data) > 0 {
					if req.Binary && relayBin {
						out.Binary = true
						respBin = chunk.Data
					} else {
						out.DataBase64 = base64.StdEncoding.EncodeToString(chunk.Data)
					}
				}
				res = out
			}
		}

	case protocol.ActionUITree:
		if err = c.checkDesktopAllowed(); err != nil {
			break
		}
		var req protocol.UITreeReq
		if err = json.Unmarshal(msg.Payload, &req); err == nil {
			c.showDesktopHUDSeq(desktopSeq, "读取窗口控件")
			c.mu.Lock()
			ref := c.lastCapture
			c.mu.Unlock()
			var uiRes desktop.UITreeResult
			uiRes, err = desktop.InspectUITree(desktop.UITreeOptions{
				HWND:        req.HWND,
				MaxDepth:    req.MaxDepth,
				MaxElements: req.MaxElements,
				Filter:      req.Filter,
				RefCapture:  ref,
			})
			if err == nil {
				wins := make([]protocol.WindowInfo, 0, len(uiRes.Windows))
				for _, w := range uiRes.Windows {
					wins = append(wins, protocol.WindowInfo{
						HWND:       w.HWND,
						Title:      w.Title,
						Class:      w.Class,
						Process:    w.Process,
						Foreground: w.Foreground,
						Minimized:  w.Minimized,
						Bounds:     protocol.ScreenRect{Left: w.Bounds.Left, Top: w.Bounds.Top, Width: w.Bounds.Width, Height: w.Bounds.Height},
					})
				}
				elems := make([]protocol.UIElement, 0, len(uiRes.Elements))
				for _, e := range uiRes.Elements {
					elems = append(elems, protocol.UIElement{
						ControlType:  e.ControlType,
						Name:         e.Name,
						AutomationID: e.AutomationID,
						ClassName:    e.ClassName,
						Enabled:      e.Enabled,
						Bounds:       protocol.ScreenRect{Left: e.Bounds.Left, Top: e.Bounds.Top, Width: e.Bounds.Width, Height: e.Bounds.Height},
						CenterX:      e.CenterX,
						CenterY:      e.CenterY,
						ImageX:       e.ImageX,
						ImageY:       e.ImageY,
						Depth:        e.Depth,
					})
				}
				res = protocol.UITreeResp{
					ForegroundHWND: uiRes.ForegroundHWND,
					TargetHWND:     uiRes.TargetHWND,
					TargetTitle:    uiRes.TargetTitle,
					Windows:        wins,
					Elements:       elems,
					Truncated:      uiRes.Truncated,
				}
				c.logf("SCREEN UI_TREE windows=%d elements=%d", len(wins), len(elems))
			}
		}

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
		if msg.Action == protocol.ActionCopyPath || msg.Action == protocol.ActionMovePath {
			// Older relays preserve the payload but may discard new envelope fields.
			env.Payload, _ = protocol.MarshalPayload(protocol.FileErrorResponse(err))
		}
	} else {
		p, merr := protocol.MarshalPayload(res)
		if merr != nil {
			env.Error = merr.Error()
		} else {
			env.Payload = p
			env.Binary = respBin
		}
	}
	_ = conn.WriteEnvelope(env)
}

func (c *Client) cancelReq(id string) {
	c.mu.Lock()
	fn, ok := c.cancels[id]
	c.mu.Unlock()
	if ok {
		(*fn)()
	}
}

func (c *Client) cancelAll() {
	c.mu.Lock()
	fns := make([]context.CancelFunc, 0, len(c.cancels))
	for _, fn := range c.cancels {
		fns = append(fns, *fn)
	}
	c.cancels = make(map[string]*context.CancelFunc)
	c.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (c *Client) readStdinLoop() {
	c.readCommands(os.Stdin)
}

func (c *Client) readCommands(input io.Reader) {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	if c.cfg.OnTrustResult == nil {
		for scanner.Scan() {
			if !c.processCommand(strings.TrimSpace(scanner.Text())) {
				return
			}
		}
		return
	}
	// The command worker may be waiting for Java to persist the whitelist.
	// Acknowledgements must never queue behind the command that requested them.
	lines := make(chan string, 64)
	defer close(lines)
	go func() {
		for line := range lines {
			select {
			case <-c.quitCh:
				return
			default:
			}
			if !c.processCommand(line) {
				return
			}
		}
	}()
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		var msg struct {
			Cmd   string `json:"cmd"`
			ID    uint64 `json:"id"`
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(line), &msg) == nil && msg.Cmd == "trusted_peers_result" {
			c.cfg.OnTrustResult(msg.ID, msg.OK, msg.Error)
			continue
		}
		if c.cfg.NoInteractive {
			continue
		}
		if line == "q" || line == "quit" || line == "exit" {
			c.Stop()
			return
		}
		select {
		case lines <- line:
		case <-c.quitCh:
			return
		default:
			if c.cfg.OnCmdError != nil {
				c.cfg.OnCmdError("命令积压，已停止服务，请核对白名单")
			}
			c.Stop()
			return
		}
	}
}

func (c *Client) processCommand(line string) bool {
	if strings.HasPrefix(line, "{") {
		c.handleStdinJSON(line)
		return true
	}
	if args := strings.Fields(line); len(args) == 2 && (args[0] == "pause" || args[0] == "resume") {
		c.pauseProgress(args[1], args[0] == "pause")
		return true
	}
	line = strings.ToLower(line)
	c.mu.Lock()
	waiting := c.waitingYes
	c.mu.Unlock()
	if waiting {
		allow := line == "y" || line == "yes"
		c.RespondConfirm(allow)
		return true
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
		return false
	}
	return true
}

func (c *Client) handleStdinJSON(raw string) {
	var cmd struct {
		Cmd         string                     `json:"cmd"`
		Allow       bool                       `json:"allow"`
		KeyID       string                     `json:"key_id"`
		Name        string                     `json:"name"`
		UseDefault  bool                       `json:"use_default"`
		Permissions protocol.DevicePermissions `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(raw), &cmd); err != nil {
		if c.cfg.OnCmdError != nil {
			c.cfg.OnCmdError("指令解析失败: " + err.Error())
		}
		return
	}
	reportErr := func(err error) {
		if err == nil {
			return
		}
		c.logf("[安全] 操作失败: %v", err)
		if c.cfg.OnCmdError != nil {
			c.cfg.OnCmdError(err.Error())
		}
	}
	switch cmd.Cmd {
	case "elevation_respond":
		c.RespondElevation(cmd.Allow)
	case "elevation_revoke":
		c.RevokeElevation()
	case "trust_current":
		perms := cmd.Permissions
		if cmd.UseDefault {
			perms = protocol.DefaultTrustedPermissions()
		}
		_, err := c.TrustCurrentPeer(cmd.Name, perms)
		reportErr(err)
	case "whitelist_update":
		_, err := c.UpdateTrustedPeerPermissions(cmd.KeyID, cmd.Name, cmd.Permissions)
		reportErr(err)
	case "whitelist_remove":
		reportErr(c.RemoveTrustedPeer(cmd.KeyID))
	case "bind_offer":
		offer, err := c.CreateBindOffer(cmd.Name, cmd.Permissions)
		if err != nil {
			reportErr(err)
			return
		}
		if c.cfg.OnBindOffer != nil {
			c.cfg.OnBindOffer(offer)
		}
	case "bind_clear":
		c.ClearBindOffers()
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
	if c.cfg.FilesOnly {
		mode = "文件管理（禁止执行命令）"
	}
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
	case strings.HasPrefix(msg, "COPY "):
		kind = "COPY"
	case strings.HasPrefix(msg, "MOVE "):
		kind = "MOVE"
	case strings.HasPrefix(msg, "MKDIR "):
		kind = "MKDIR"
	case strings.HasPrefix(msg, "SCREEN "):
		kind = "SCREEN"
	case strings.HasPrefix(msg, "INPUT "):
		kind = "INPUT"
	case strings.HasPrefix(msg, "[安全]"):
		kind = "SAFE"
	}
	c.mu.Lock()
	c.logSeq++
	c.logs = append(c.logs, LogEntry{Seq: c.logSeq, Time: ts, Kind: kind, Message: msg})
	if len(c.logs) > 200 {
		c.logs = c.logs[len(c.logs)-200:]
	}
	out := c.out
	logFile := c.cfg.LogFile
	c.mu.Unlock()
	fmt.Fprintf(out, "[%s] %s\n", ts, msg)
	if logFile != "" {
		summary := kind
		if kind == "EXEC" && strings.HasPrefix(msg, "EXEC (exit=") {
			summary = msg
		}
		if kind == "DELETE" && strings.HasPrefix(msg, "DELETE [回收站]") {
			summary = "DELETE [回收站]"
		}
		c.appendAuditLog(logFile, kind, summary)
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

// StopDesktopControl revokes screen capture and mouse/keyboard control for the current session
// without disconnecting the main AgentRelay connection (file management & terminal remain connected).
func (c *Client) StopDesktopControl() {
	c.mu.Lock()
	c.desktopPaused = true
	c.inputs.invalidate(0)
	wasActive := c.desktopActive
	c.desktopActive = false
	c.lastCapture = nil
	cb := c.cfg.OnDesktopActive
	c.mu.Unlock()
	if wasActive && cb != nil {
		cb(false)
	}
	if c.overlay != nil {
		c.overlay.Hide()
	}
	desktop.StopAudioCapture()
	c.logf("[安全] 本机已取消远程画面获取与键鼠操控（主连接保持不断开）")
	c.notify()
}

// ResumeDesktopControl re-enables screen capture and mouse/keyboard control for the current session
// after a local Esc pause (only callable locally by the host user).
func (c *Client) ResumeDesktopControl() {
	c.mu.Lock()
	wasPaused := c.desktopPaused
	c.desktopPaused = false
	c.mu.Unlock()
	if wasPaused {
		c.logf("[安全] 本机已恢复远程画面获取与键鼠操控")
		c.notify()
	}
}

func (c *Client) checkDesktopAllowed() error {
	c.mu.Lock()
	perms := c.effectivePermsLocked()
	paused := c.desktopPaused
	c.mu.Unlock()
	if !perms.AllowDesktop {
		return fmt.Errorf("当前会话未开启远程桌面权限（可申请单次提权）")
	}
	if paused {
		return fmt.Errorf("本机用户已取消本次会话的画面获取与键鼠操控（主连接仍保持）")
	}
	return nil
}

func (c *Client) checkDesktopInputAllowed() error {
	c.mu.Lock()
	perms := c.effectivePermsLocked()
	paused := c.desktopPaused
	c.mu.Unlock()
	if !perms.AllowDesktop {
		return fmt.Errorf("当前会话未开启远程桌面权限（可申请单次提权）")
	}
	if perms.DesktopViewOnly || perms.ReadOnly {
		return fmt.Errorf("当前会话仅允许查看画面，禁止键鼠操控（可申请单次提权）")
	}
	if paused {
		return fmt.Errorf("本机用户已取消本次会话的画面获取与键鼠操控（主连接仍保持）")
	}
	return nil
}

func (c *Client) buildMouseOpts(req protocol.MouseInputReq) desktop.MouseOptions {
	opts := desktop.MouseOptions{
		Op:         req.Op,
		ToX:        req.ToX,
		ToY:        req.ToY,
		Button:     req.Button,
		Clicks:     req.Clicks,
		DeltaX:     req.DeltaX,
		DeltaY:     req.DeltaY,
		CoordSpace: req.CoordSpace,
		RefWidth:   req.RefWidth,
		RefHeight:  req.RefHeight,
		DisplayID:  req.DisplayID,
		Steps:      req.Steps,
	}
	if req.X != nil && req.Y != nil {
		opts.X = *req.X
		opts.Y = *req.Y
		opts.HasPos = true
	} else if req.X != nil || req.Y != nil {
		opts.PartialPos = true
	}
	if req.CaptureRect != nil {
		r := desktop.Rect{Left: req.CaptureRect.Left, Top: req.CaptureRect.Top, Width: req.CaptureRect.Width, Height: req.CaptureRect.Height}
		opts.CaptureRect = &r
	}
	space := strings.ToLower(strings.TrimSpace(opts.CoordSpace))
	if space == "" || space == "image" {
		c.mu.Lock()
		lc := c.lastCapture
		c.mu.Unlock()
		if lc != nil {
			if opts.RefWidth <= 0 {
				opts.RefWidth = lc.ImageWidth
			}
			if opts.RefHeight <= 0 {
				opts.RefHeight = lc.ImageHeight
			}
			if opts.CaptureRect == nil {
				r := lc.CaptureRect
				opts.CaptureRect = &r
			}
		}
	}
	return opts
}

func (c *Client) captureScreenResp(req protocol.ScreenCaptureReq, relayBin bool, desktopSeq uint64) (protocol.ScreenCaptureResp, []byte, error) {
	if req.Stream {
		c.showDesktopHUDSeq(desktopSeq, "实时画面")
	} else {
		c.showDesktopHUDSeq(desktopSeq, "截取画面")
	}
	drawCursor := true
	if req.DrawCursor != nil {
		drawCursor = *req.DrawCursor
	}
	var reg *desktop.Rect
	if req.Region != nil {
		r := desktop.Rect{Left: req.Region.Left, Top: req.Region.Top, Width: req.Region.Width, Height: req.Region.Height}
		reg = &r
	}
	maxBytes := 0
	if req.MaxBytes > 0 {
		maxBytes = req.MaxBytes
		if maxBytes < 16<<10 {
			maxBytes = 16 << 10
		} else if maxBytes > 1400<<10 {
			maxBytes = 1400 << 10
		}
	}
	var ready time.Time
	start := time.Now()
	capRes, err := desktop.CaptureScreen(desktop.CaptureOptions{
		PixelsReady:   func() { ready = time.Now() },
		DisplayID:     req.DisplayID,
		Region:        reg,
		MaxWidth:      req.MaxWidth,
		Format:        req.Format,
		Quality:       req.Quality,
		MaxBytes:      maxBytes,
		DrawCursor:    drawCursor,
		PrevHash:      req.PrevHash,
		Stream:        req.Stream,
		TileMode:      req.TileMode,
		ForceKeyframe: req.ForceKeyframe,
	})
	if err != nil {
		return protocol.ScreenCaptureResp{}, nil, err
	}
	finished := time.Now()
	cp := capRes
	cp.Data = nil
	cp.Tiles = nil
	c.mu.Lock()
	c.lastCapture = &cp
	c.mu.Unlock()
	var protoTiles []protocol.TilePatch
	if len(capRes.Tiles) > 0 {
		protoTiles = make([]protocol.TilePatch, len(capRes.Tiles))
		for i, t := range capRes.Tiles {
			protoTiles[i] = protocol.TilePatch{
				X: t.X, Y: t.Y, W: t.W, H: t.H, Offset: t.Offset, Length: t.Length,
			}
		}
	}
	out := protocol.ScreenCaptureResp{
		MimeType:      capRes.MimeType,
		DisplayID:     capRes.DisplayID,
		CaptureRect:   protocol.ScreenRect{Left: capRes.CaptureRect.Left, Top: capRes.CaptureRect.Top, Width: capRes.CaptureRect.Width, Height: capRes.CaptureRect.Height},
		ImageWidth:    capRes.ImageWidth,
		ImageHeight:   capRes.ImageHeight,
		DPIScale:      capRes.DPIScale,
		CursorX:       capRes.CursorX,
		CursorY:       capRes.CursorY,
		CursorInImage: capRes.CursorInImage,
		CursorImageX:  capRes.CursorImageX,
		CursorImageY:  capRes.CursorImageY,
		Bytes:         len(capRes.Data),
		FrameHash:     capRes.FrameHash,
		Unchanged:     capRes.Unchanged,
		FrameID:       capRes.FrameID,
		BaseFrameID:   capRes.BaseFrameID,
		Incremental:   capRes.Incremental,
		Tiles:         protoTiles,
	}
	if req.Stream && !ready.IsZero() {
		out.Timing = &protocol.CaptureTiming{CaptureUS: ready.Sub(start).Microseconds(), EncodeUS: finished.Sub(ready).Microseconds()}
	}
	if capRes.Unchanged {
		return out, nil, nil
	}
	var respBin []byte
	if req.Binary && relayBin {
		out.Binary = true
		respBin = capRes.Data
	} else {
		out.DataBase64 = base64.StdEncoding.EncodeToString(capRes.Data)
	}
	return out, respBin, nil
}

func (c *Client) nextDesktopSeq() uint64 {
	c.mu.Lock()
	c.desktopSeq++
	s := c.desktopSeq
	c.mu.Unlock()
	return s
}

func (c *Client) markDesktopReleased() uint64 {
	c.mu.Lock()
	c.desktopSeq++
	s := c.desktopSeq
	c.desktopReleaseSeq = s
	c.mu.Unlock()
	return s
}

func (c *Client) showDesktopHUD(action string) {
	c.showDesktopHUDSeq(0, action)
}

func (c *Client) showDesktopHUDSeq(seq uint64, action string) {
	c.mu.Lock()
	peer := c.paired
	paused := c.desktopPaused
	stale := seq != 0 && seq <= c.desktopReleaseSeq
	var becameActive bool
	var fireActive func(bool)
	if peer != "" && !paused && !stale && !c.desktopActive {
		c.desktopActive = true
		becameActive = true
		fireActive = c.cfg.OnDesktopActive
	}
	c.mu.Unlock()
	if peer == "" || paused || stale {
		return
	}
	if fireActive != nil {
		fireActive(true)
	}
	if becameActive {
		c.notify()
	}
	if c.overlay != nil {
		c.overlay.Show(peer, action)
	}
}

func describeMouseAction(opts desktop.MouseOptions) string {
	op := strings.ToLower(strings.TrimSpace(opts.Op))
	if op == "" {
		op = "click"
	}
	switch op {
	case "move":
		return fmt.Sprintf("移动鼠标 (%d,%d)", opts.X, opts.Y)
	case "click":
		btn := "左键"
		switch strings.ToLower(strings.TrimSpace(opts.Button)) {
		case "right":
			btn = "右键"
		case "middle":
			btn = "中键"
		}
		if opts.Clicks == 2 {
			return fmt.Sprintf("%s双击 (%d,%d)", btn, opts.X, opts.Y)
		}
		return fmt.Sprintf("%s点击 (%d,%d)", btn, opts.X, opts.Y)
	case "drag":
		return fmt.Sprintf("拖拽 (%d,%d)→(%d,%d)", opts.X, opts.Y, opts.ToX, opts.ToY)
	case "scroll":
		return fmt.Sprintf("滚轮 (%d,%d)", opts.DeltaX, opts.DeltaY)
	case "down":
		return fmt.Sprintf("按下鼠标 (%d,%d)", opts.X, opts.Y)
	case "up":
		return fmt.Sprintf("释放鼠标 (%d,%d)", opts.X, opts.Y)
	default:
		return op
	}
}

func describeKeyAction(req protocol.KeyboardInputReq) string {
	op := strings.ToLower(strings.TrimSpace(req.Op))
	if op == "" {
		if req.Text != "" {
			op = "type"
		} else {
			op = "press"
		}
	}
	if op == "type" {
		return fmt.Sprintf("输入文本 (%d 字符)", len([]rune(req.Text)))
	}
	if len(req.Modifiers) > 0 && req.Key != "" {
		return fmt.Sprintf("按键 %s+%s", strings.Join(req.Modifiers, "+"), req.Key)
	}
	if req.Key != "" {
		return fmt.Sprintf("按键 %s", req.Key)
	}
	return op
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
