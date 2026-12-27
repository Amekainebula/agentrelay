package gui

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"agentrelay/android"
	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/credentials"
	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
	"agentrelay/internal/skill"
)

//go:embed ui/index.html ui/desktop.css ui/desktop.js assets/icon.png
var embeddedFS embed.FS

// DefaultServerURL can be optionally injected at build time via:
// -ldflags "-X agentrelay/internal/gui.DefaultServerURL=wss://your-relay.example.com:9443"
var DefaultServerURL = ""

// Settings stores user-editable preferences in %APPDATA%\AgentRelay\settings.json.
type Settings struct {
	LoginStart     bool   `json:"login_start"`
	SilentStart    bool   `json:"silent_start"`
	MinimizeTray   bool   `json:"minimize_tray"`
	Server         string `json:"server"`
	ServerKey      string `json:"server_key,omitempty"`
	TLSPin         string `json:"tls_pin,omitempty"`
	AutoStart      bool   `json:"auto_start"`
	AllowExec      bool   `json:"allow_exec"`
	AllowDesktop   bool   `json:"allow_desktop"`
	RootDir        string `json:"root_dir,omitempty"`
	StaticCode     string `json:"static_code,omitempty"`
	ReadOnly       bool   `json:"read_only,omitempty"`
	RequireConfirm bool   `json:"require_confirm"`
	Shell          string `json:"shell,omitempty"`
	KeepBackground bool   `json:"keep_background,omitempty"`
	CloseBehavior  string `json:"close_behavior,omitempty"` // "ask" | "tray" | "exit"
	AuditLog       *bool  `json:"audit_log,omitempty"`
	DownloadDir    string `json:"download_dir,omitempty"`
	ProxyMode      string `json:"proxy_mode,omitempty"`
	ProxyURL       string `json:"proxy_url,omitempty"`
	LocalAddr      string `json:"local_addr,omitempty"`
	TransferWindow int    `json:"transfer_window,omitempty"`
	UIPort         int    `json:"ui_port,omitempty"`
}

func DesktopProfile(server string) controller.Profile {
	if strings.TrimSpace(server) == "" {
		return controller.Profile{}
	}
	s, err := readSettings()
	if err != nil {
		return controller.Profile{}
	}
	return s.profileFor(server)
}

func (s Settings) profileFor(server string) controller.Profile {
	profile := controller.Profile{
		Server:         s.Server,
		ServerKey:      s.ServerKey,
		TLSPin:         s.TLSPin,
		ProxyMode:      s.ProxyMode,
		ProxyURL:       s.ProxyURL,
		LocalAddr:      s.LocalAddr,
		TransferWindow: s.effectiveWindow(),
	}
	return profile.ForRelay(server)
}

func (s Settings) effectiveWindow() int {
	if s.TransferWindow <= 0 {
		return protocol.DefaultTransferWindow
	}
	if s.TransferWindow > protocol.MaxTransferWindow {
		return protocol.MaxTransferWindow
	}
	return s.TransferWindow
}

func (s Settings) outboundOptions() netutil.OutboundOptions {
	return netutil.OutboundOptions{
		ProxyMode: s.ProxyMode,
		ProxyURL:  s.ProxyURL,
		LocalAddr: s.LocalAddr,
	}
}

func (s Settings) auditLogEnabled() bool {
	if s.AuditLog == nil {
		return true
	}
	return *s.AuditLog
}

func defaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	return filepath.Join(home, "Downloads")
}

func (s Settings) effectiveDownloadDir() string {
	if d := strings.TrimSpace(s.DownloadDir); d != "" {
		return d
	}
	return defaultDownloadDir()
}

func defaultAuditLogPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = home
	}
	return filepath.Join(dir, "AgentRelay", "audit.log")
}

func (s Settings) effectiveCloseBehavior() string {
	switch strings.ToLower(strings.TrimSpace(s.CloseBehavior)) {
	case "tray":
		return "tray"
	case "exit":
		return "exit"
	case "ask":
		return "ask"
	}
	if s.KeepBackground {
		return "tray"
	}
	return "ask"
}

func defaultSettings() Settings {
	auditOn := true
	return Settings{
		Server:         DefaultServerURL,
		RequireConfirm: true,
		Shell:          "auto",
		KeepBackground: false,
		CloseBehavior:  "ask",
		AuditLog:       &auditOn,
	}
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = home
	}
	return filepath.Join(dir, "AgentRelay", "settings.json")
}

func loadSettings() Settings {
	s, _ := readSettings()
	return s
}
func readSettings() (Settings, error) {
	s := defaultSettings()
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return defaultSettings(), err
	}
	if err := credentials.Load(settingsPath(), data, &s); err != nil {
		return defaultSettings(), err
	}
	if strings.TrimSpace(s.Server) == "" {
		s.Server = DefaultServerURL
	}
	if strings.TrimSpace(s.Shell) == "" {
		s.Shell = "auto"
	}
	return s, nil
}

func saveSettings(s Settings) error {
	p := settingsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return credentials.Save(p, s)
}

// DisconnectNotice informs the controller UI that remote control has ended.
type DisconnectNotice struct {
	Reason   string `json:"reason"`
	Target   string `json:"target,omitempty"`
	Time     string `json:"time"`
	DeviceID string `json:"device_id,omitempty"`
}

// UploadTask tracks one queued, active, or completed local-to-remote upload.
type UploadTask struct {
	ID         string `json:"id"`
	TargetID   string `json:"target_id,omitempty"`
	Name       string `json:"name"`
	RelPath    string `json:"rel_path,omitempty"`
	RemotePath string `json:"remote_path"`
	Size       int64  `json:"size"`
	Sent       int64  `json:"sent"`
	Percent    int    `json:"percent"`
	Retryable  bool   `json:"retryable,omitempty"`
	Paused     bool   `json:"paused,omitempty"`
	SpeedBps   int64  `json:"speed_bps"`
	Status     string `json:"status"` // queued, uploading, done, canceled, deleted, error
	Error      string `json:"error,omitempty"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at,omitempty"`
}

type uploadEntry struct {
	task       UploadTask
	tmpPath    string
	gate       *controller.PauseGate
	cancel     context.CancelFunc
	lastPush   time.Time
	peer       string
	expiry     *time.Timer
	startedAtT time.Time
	lastSpeedT time.Time
	lastSpeedB int64
}

// DownloadTask tracks one queued, active, or completed remote-to-local download.
type DownloadTask struct {
	ID         string `json:"id"`
	TargetID   string `json:"target_id,omitempty"`
	Name       string `json:"name"`
	RemotePath string `json:"remote_path"`
	LocalPath  string `json:"local_path"`
	Size       int64  `json:"size"`
	Received   int64  `json:"received"`
	Percent    int    `json:"percent"`
	Retryable  bool   `json:"retryable,omitempty"`
	Paused     bool   `json:"paused,omitempty"`
	SpeedBps   int64  `json:"speed_bps"`
	Status     string `json:"status"` // queued, downloading, done, canceled, error
	Error      string `json:"error,omitempty"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at,omitempty"`
}

type downloadEntry struct {
	task       DownloadTask
	gate       *controller.PauseGate
	cancel     context.CancelFunc
	lastPush   time.Time
	peer       string
	expiry     *time.Timer
	startedAtT time.Time
	lastSpeedT time.Time
	lastSpeedB int64
}

const (
	maxUploadHistory   = 50
	maxDownloadHistory = 50
	maxScanFiles       = 500
	maxScanDepth       = 12
)

type trayState struct {
	Status        string
	AgentRunning  bool
	HasServer     bool
	AgentPaired   string
	CtrlConnected bool
	CtrlTarget    string
}

type trayCallbacks struct {
	OnToggleAgent    func()
	OnDisconnectHost func()
	OnDisconnectCtrl func()
}

// App coordinates the local loopback UI server, target agent, and remote controller.
type App struct {
	prefs           preferences
	hostname        string
	ctrlScope       string
	settingsWarning string
	grant           *handoff
	lastConfirmKey  string
	lastElevateKey  string
	identitySeed    string
	identityKeyID   string
	trustedPeers    []protocol.TrustedPeer
	trustedHosts    []SavedTrustedHost
	token           string
	exePath         string

	lifecycle        sync.Mutex // serialize host settings, pause and start
	mu               sync.Mutex
	settings         Settings
	agentClient      *agent.Client
	agentCancel      context.CancelFunc
	agentRunning     bool
	ctrlClient       *controller.Client
	ctrlNotice       *DisconnectNotice
	ctrlLastID       string
	ctrlInfo         protocol.SysInfoResp
	ctrlSyncCancel   context.CancelFunc
	ctrlPermEventSeq uint64
	ctrlPermEventMsg string
	ctrlPermEventKnd string
	waitingConfirm   bool
	history          []controller.MCPEvent
	ctrlLastHost     string
	execCancel       context.CancelFunc
	desktopStream    *controller.DesktopStreamManager
	uploads          []*uploadEntry
	uploadBusy       bool
	downloads        []*downloadEntry
	downloadBusy     bool
	sseClients       map[chan struct{}]struct{}
	activeSSE        int
	shuttingDown     bool
	shutdownCh       chan struct{}
	shutdownOnce     sync.Once
	exitTimer        *time.Timer
	noAutoExit       bool
	nativeMode       bool
}

// Options configures GUI runtime behavior.
type Options struct {
	Login      bool
	NoOpen     bool // do not auto-open window (for headless testing)
	NoAutoExit bool // do not exit when UI SSE clients disconnect
	ListenAddr string
}

// New creates a new GUI App instance.
func New(opts Options) *App {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	exe, _ := os.Executable()
	if exe == "" {
		exe = "AgentRelay.exe"
	}
	settings, loadErr := readSettings()
	host, _ := os.Hostname()
	idSeed, idKeyID := loadOrCreateIdentitySeed()
	app := &App{prefs: readPreferences(), hostname: host,
		identitySeed:  idSeed,
		identityKeyID: idKeyID,
		trustedPeers:  loadTrustedPeers(),
		trustedHosts:  loadTrustedHosts(),
		token:         hex.EncodeToString(buf),
		exePath:       exe,
		settings:      settings,
		history:       controller.LoadMCPEvents(40),
		ctrlClient:    controller.New(),
		desktopStream: controller.NewDesktopStreamManager(false),
		sseClients:    make(map[chan struct{}]struct{}),
		shutdownCh:    make(chan struct{}),
		noAutoExit:    opts.NoAutoExit,
	}
	if loadErr != nil {
		app.settingsWarning = "无法读取本机配置或解锁凭据，未启动被控。请检查系统账户，重新保存将替换原配置。"
	}
	winSetCloseBehavior(settings.effectiveCloseBehavior())
	app.ctrlClient.SetOnDisconnect(func(reason string) {
		app.mu.Lock()
		id := app.ctrlLastID
		host := app.ctrlLastHost
		if app.execCancel != nil {
			app.execCancel()
			app.execCancel = nil
		}
		// Wake paused workers so the session check can retain their checkpoints.
		for _, entry := range app.uploads {
			if entry.gate != nil {
				entry.gate.SetPaused(false)
				entry.task.Paused = false
			}
		}
		for _, entry := range app.downloads {
			if entry.gate != nil {
				entry.gate.SetPaused(false)
				entry.task.Paused = false
			}
		}
		app.ctrlNotice = &DisconnectNotice{
			Reason:   reason,
			Target:   host,
			DeviceID: protocol.FormatDeviceID(id),
			Time:     time.Now().Format("15:04:05"),
		}
		app.mu.Unlock()
		app.broadcastState()
	})
	return app
}

func resolveListenAddr(explicit string, savedPort int) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	if savedPort >= 1024 && savedPort <= 65535 {
		return fmt.Sprintf("127.0.0.1:%d", savedPort)
	}
	return "127.0.0.1:0"
}

// Run starts the loopback HTTP server, launches the app window, starts the agent, and blocks until shutdown.
func (a *App) Run(ctx context.Context, opts Options) error {
	a.mu.Lock()
	p := a.settings.UIPort
	startup := a.settings
	a.mu.Unlock()
	if opts.Login && !startup.LoginStart {
		return nil
	}
	if !opts.NoOpen && activateExisting(opts.Login) {
		return nil
	}
	setMinimizeTray(startup.MinimizeTray)
	addr := resolveListenAddr(opts.ListenAddr, p)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	httpSrv := &http.Server{
		Handler:           a.handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	// Startup is opt-in. An address alone is not permission to accept control.
	if a.settings.AutoStart && strings.TrimSpace(a.settings.Server) != "" {
		if err := a.startAgent(); err != nil {
			fmt.Fprintf(os.Stderr, "start agent warning: %v\n", err)
		}
	}

	go func() {
		_ = httpSrv.Serve(ln)
	}()

	url := fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), a.token)
	fmt.Printf("AgentRelay UI: %s\n", url)

	// Watch shared MCP command history file so AI-executed commands appear live in the terminal.
	go a.watchMCPHistory()

	// Ensure OS signals trigger clean shutdown even when WebView2 owns the main thread.
	go func() {
		select {
		case <-ctx.Done():
			a.requestShutdown()
		case <-a.shutdownCh:
		}
	}()

	if !opts.NoOpen {
		winSetTrayCallbacks(trayCallbacks{
			OnToggleAgent:    a.toggleAgentFromTray,
			OnDisconnectHost: a.disconnectHostFromTray,
			OnDisconnectCtrl: a.disconnectController,
		})
		a.syncTrayState()
		a.mu.Lock()
		a.nativeMode = true
		a.mu.Unlock()
		usedNative := runNativeWindow(url, a.shutdownCh, a.requestShutdown, opts.Login && startup.SilentStart)
		if !usedNative {
			a.mu.Lock()
			a.nativeMode = false
			a.mu.Unlock()
			select {
			case <-ctx.Done():
			case <-a.shutdownCh:
			}
		}
	} else {
		select {
		case <-ctx.Done():
		case <-a.shutdownCh:
		}
	}

	a.cancelDesktopStream()
	a.stopAgent()
	a.cancelAllUploads("应用已退出")
	a.cancelAllDownloads("应用已退出")
	a.ctrlClient.Close()
	a.ctrlClient.ForgetTransfers("")
	shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shCtx)
	return nil
}

func (a *App) requestShutdown() {
	a.shutdownOnce.Do(func() {
		a.mu.Lock()
		a.shuttingDown = true
		a.revokeLocked()
		if a.exitTimer != nil {
			a.exitTimer.Stop()
		}
		a.mu.Unlock()
		close(a.shutdownCh)
	})
}

func (a *App) startAgent() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.agentRunning {
		return nil
	}
	s := a.settings
	if strings.TrimSpace(s.Server) == "" {
		return fmt.Errorf("请先配置中继服务器地址")
	}
	logFile := ""
	if s.auditLogEnabled() {
		logFile = defaultAuditLogPath()
	}
	ag, err := agent.New(agent.Config{
		ServerURL: s.Server,
		ServerKey: s.ServerKey,
		DeviceID:  loadHostDeviceID(), HostInstanceID: a.identityKeyID,
		StaticCode:       s.StaticCode,
		RootDir:          s.RootDir,
		ReadOnly:         s.ReadOnly,
		RequireConfirm:   s.RequireConfirm,
		Shell:            s.Shell,
		TLSPin:           s.TLSPin,
		FilesOnly:        !s.AllowExec,
		AllowDesktop:     s.AllowDesktop && !s.ReadOnly && s.RootDir == "",
		NoInteractive:    true,
		LogFile:          logFile,
		ProxyMode:        s.ProxyMode,
		ProxyURL:         s.ProxyURL,
		LocalAddr:        s.LocalAddr,
		TrustedPeers:     append([]protocol.TrustedPeer(nil), a.trustedPeers...),
		SaveTrustedPeers: saveTrustedPeers,
		OnTrustedChanged: func(list []protocol.TrustedPeer) {
			a.mu.Lock()
			a.trustedPeers = append([]protocol.TrustedPeer(nil), list...)
			a.mu.Unlock()

			a.broadcastState()
		},
		OnDesktopActive: func(active bool) {
			if !active {
				return
			}
			a.mu.Lock()
			curAg := a.agentClient
			a.mu.Unlock()
			// Avoid hiding the window when the user is loopback-testing against their own host.
			if curAg != nil && a.ctrlClient.Connected() && a.ctrlClient.Target().DeviceID == curAg.DeviceID() {
				return
			}
			winHideToTrayIfAvailable()
		},
	})
	if err != nil {
		return err
	}
	ag.SetOutput(io.Discard)
	var savedHostID string
	ag.SetOnChange(func() {
		snap := ag.Snapshot()
		if snap.Ready && len(snap.DeviceID) == 9 && snap.DeviceID != savedHostID {
			savedHostID = snap.DeviceID
			saveHostDeviceID(snap.DeviceID)
		}
		winSetCaptureProtected(snap.Paired != "")
		a.broadcastState()
	})

	actx, cancel := context.WithCancel(context.Background())
	a.agentClient = ag
	a.agentCancel = cancel
	a.agentRunning = true

	go func() {
		_ = ag.Run(actx)
		a.mu.Lock()
		if a.agentClient == ag {
			a.agentRunning = false
		}
		a.mu.Unlock()
		a.broadcastState()
	}()
	a.broadcastStateLocked()
	return nil
}

func (a *App) stopAgent() {
	a.mu.Lock()
	ag := a.agentClient
	cancel := a.agentCancel
	a.agentRunning = false
	a.agentCancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if ag != nil {
		ag.Stop()
	}
	winSetCaptureProtected(false)
	a.broadcastState()
}

func (a *App) restartAgent() error {
	a.stopAgent()
	time.Sleep(120 * time.Millisecond)
	return a.startAgent()
}

func (a *App) maybeNotifyConfirm(pc *agent.ConfirmRequest) {
	a.mu.Lock()
	if pc == nil {
		a.lastConfirmKey = ""
		a.mu.Unlock()
		return
	}
	key := fmt.Sprintf("%d|%s|%s", pc.ExpiresAt, pc.ClientName, pc.RemoteAddr)
	if key == a.lastConfirmKey {
		a.mu.Unlock()
		return
	}
	a.lastConfirmKey = key
	a.mu.Unlock()

	who := strings.TrimSpace(pc.ClientName)
	if who == "" {
		who = "远端设备"
	}
	winNotifyConfirm("连接请求", who+" 请求连接本机")
}

func (a *App) buildState() map[string]any {
	a.mu.Lock()
	s := a.settings
	ag := a.agentClient
	running := a.agentRunning
	a.mu.Unlock()

	var snap agent.Snapshot
	if ag != nil && running {
		snap = ag.Snapshot()
	} else {
		a.mu.Lock()
		tp := append([]protocol.TrustedPeer(nil), a.trustedPeers...)
		a.mu.Unlock()
		snap = agent.Snapshot{
			ServerURL:    s.Server,
			ReadOnly:     s.ReadOnly,
			FilesOnly:    !s.AllowExec || s.ReadOnly || s.RootDir != "",
			AllowDesktop: s.AllowDesktop && !s.ReadOnly && s.RootDir == "",
			RootDir:      s.RootDir,
			Shell:        s.Shell,
			TrustedPeers: tp,
			Logs:         []agent.LogEntry{},
		}
	}
	winSetTrayStatus(formatTrayStatus(running, s.Server, snap))
	a.maybeNotifyConfirm(snap.PendingConfirm)
	if snap.PendingElevation != nil {
		key := fmt.Sprintf("%s|%d", snap.PendingElevation.ClientName, snap.PendingElevation.ExpiresAt)
		a.mu.Lock()
		first := key != a.lastElevateKey
		if first {
			a.lastElevateKey = key
		}
		a.mu.Unlock()
		if first {
			who := strings.TrimSpace(snap.PendingElevation.ClientName)
			if who == "" {
				who = "远端设备"
			}
			winNotifyConfirm("单次提权申请", who+" 申请提升本次会话权限")
		}
	} else {
		a.mu.Lock()
		a.lastElevateKey = ""
		a.mu.Unlock()
	}

	var ctrlInfo map[string]any
	connected := a.ctrlClient.Connected()
	var ctrlTargetName string
	if connected {
		t := a.ctrlClient.Target()
		ctrlTargetName = t.Hostname
		if ctrlTargetName == "" {
			ctrlTargetName = t.DeviceID
		}
	}
	winSetTrayState(trayState{
		Status:        formatTrayStatus(running, s.Server, snap),
		AgentRunning:  running,
		HasServer:     strings.TrimSpace(s.Server) != "",
		AgentPaired:   snap.Paired,
		CtrlConnected: connected,
		CtrlTarget:    ctrlTargetName,
	})
	a.mu.Lock()
	warning := a.settingsWarning
	theme, host, scope := a.prefs.Theme, a.hostname, a.ctrlScope
	configuredScope := relayScope(s.Server)
	recent := []recentDevice{}
	for _, r := range a.prefs.Recent {
		if r.Relay == configuredScope || (r.Relay == scope && connected) {
			recent = append(recent, r)
		}
	}
	notice := a.ctrlNotice
	info, history, waiting := a.ctrlInfo, a.history, a.waitingConfirm
	permSeq, permMsg, permKnd := a.ctrlPermEventSeq, a.ctrlPermEventMsg, a.ctrlPermEventKnd
	trustedHosts := append([]SavedTrustedHost(nil), a.trustedHosts...)
	idKeyID := a.identityKeyID
	a.mu.Unlock()
	if connected {
		ctrlInfo = map[string]any{
			"connected":      true,
			"sys_info":       info,
			"target":         a.ctrlClient.Target(),
			"perm_event_seq": permSeq,
			"perm_event_msg": permMsg,
			"perm_event_knd": permKnd,
		}
	} else {
		ctrlInfo = map[string]any{
			"connected": false, "waiting_confirm": waiting,
		}
		if notice != nil {
			ctrlInfo["notice"] = notice
		}
	}

	s.CloseBehavior = s.effectiveCloseBehavior()
	s.KeepBackground = s.CloseBehavior == "tray"
	return map[string]any{
		"hostname": host, "theme": theme, "recent": recent, "relay_scope": configuredScope, "ctrl_scope": scope,
		"identity_key_id":   idKeyID,
		"trusted_hosts":     trustedHosts,
		"settings_warning":  warning,
		"agent_running":     running,
		"agent":             snap,
		"agent_transfers":   buildAgentTransfers(snap.Logs),
		"settings":          s,
		"audit_log_enabled": s.auditLogEnabled(),
		"audit_log_path":    defaultAuditLogPath(),
		"download_dir":      s.effectiveDownloadDir(),
		"controller":        ctrlInfo,
		"uploads":           a.uploadSnapshots(),
		"downloads":         a.downloadSnapshots(),
		"mcp_events":        history,
		"native_mode":       a.nativeMode,
		"maximized":         winIsMaximized(),
		"exe_path":          a.exePath,
	}
}

func formatTrayStatus(running bool, server string, snap agent.Snapshot) string {
	if !running {
		if strings.TrimSpace(server) != "" {
			return "AgentRelay - 被控已暂停"
		}
		return "AgentRelay - 待配置中继"
	}
	switch {
	case snap.Paired != "":
		return "AgentRelay - 远程连接中"
	case snap.Ready:
		return "AgentRelay - 已上线就绪"
	case snap.LastError != "":
		return "AgentRelay - 连接重试中"
	default:
		return "AgentRelay - 连接中..."
	}
}

func (a *App) syncTrayState() {
	a.mu.Lock()
	running := a.agentRunning
	ag := a.agentClient
	s := a.settings
	a.mu.Unlock()
	var snap agent.Snapshot
	if ag != nil {
		snap = ag.Snapshot()
	}
	connected := a.ctrlClient.Connected()
	var ctrlTargetName string
	if connected {
		t := a.ctrlClient.Target()
		ctrlTargetName = t.Hostname
		if ctrlTargetName == "" {
			ctrlTargetName = t.DeviceID
		}
	}
	winSetTrayState(trayState{
		Status:        formatTrayStatus(running, s.Server, snap),
		AgentRunning:  running,
		HasServer:     strings.TrimSpace(s.Server) != "",
		AgentPaired:   snap.Paired,
		CtrlConnected: connected,
		CtrlTarget:    ctrlTargetName,
	})
}

func (a *App) toggleAgentFromTray() {
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()
	a.mu.Lock()
	running := a.agentRunning
	hasServer := strings.TrimSpace(a.settings.Server) != ""
	a.mu.Unlock()
	if running {
		a.stopAgent()
		a.mu.Lock()
		if a.settings.AutoStart {
			a.settings.AutoStart = false
			_ = saveSettings(a.settings)
		}
		a.mu.Unlock()
	} else if hasServer {
		_ = a.startAgent()
	}
	a.syncTrayState()
	a.broadcastState()
}

func (a *App) disconnectHostFromTray() {
	a.mu.Lock()
	ag := a.agentClient
	a.mu.Unlock()
	if ag != nil {
		_ = ag.Kick()
	}
	a.syncTrayState()
	a.broadcastState()
}

func (a *App) disconnectController() {
	a.cancelDesktopStream()
	a.stopCtrlSysInfoSync()
	a.mu.Lock()
	a.ctrlNotice = nil
	if a.execCancel != nil {
		a.execCancel()
		a.execCancel = nil
	}
	cancels := a.cancelAllUploadsLocked("已断开连接")
	cancels = append(cancels, a.cancelAllDownloadsLocked("已断开连接")...)
	a.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
	a.ctrlClient.Close()
	a.syncTrayState()
	a.broadcastState()
}

func (a *App) broadcastState() {
	go a.syncTrayState()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.broadcastStateLocked()
}

func (a *App) broadcastStateLocked() {
	// One coalesced wakeup per subscriber. Only the writer snapshots current state.
	for ch := range a.sseClients {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (a *App) reloadHistory() {
	h := controller.LoadMCPEvents(40)
	a.mu.Lock()
	a.history = h
	a.broadcastStateLocked()
	a.mu.Unlock()
}

func (a *App) checkAuth(r *http.Request) bool {
	tok := r.Header.Get("X-AgentRelay-Token")
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	return tok != "" && tok == a.token
}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/mcp/redeem", a.handleRedeem)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := embeddedFS.ReadFile("ui/index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) {
		data, err := embeddedFS.ReadFile("assets/icon.png")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	})

	api := func(fn func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !a.checkAuth(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
				return
			}
			fn(w, r)
		}
	}

	mux.HandleFunc("/interaction.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, webassets.InteractionJS)
	})
	for _, file := range []string{"desktop.js", "desktop.css"} {
		mux.HandleFunc("/"+file, func(w http.ResponseWriter, r *http.Request) {
			b, err := embeddedFS.ReadFile("ui/" + file)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-cache")
			if strings.HasSuffix(file, ".js") {
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			} else {
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
			}
			_, _ = w.Write(b)
		})
	}
	mux.HandleFunc("/api/ui/preferences", api(a.uiPreferences))
	mux.HandleFunc("/api/ui/pause", api(a.pauseTask))
	mux.HandleFunc("/api/state", api(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/events", api(a.handleSSE))

	mux.HandleFunc("/api/agent/start", api(func(w http.ResponseWriter, r *http.Request) {
		a.lifecycle.Lock()
		defer a.lifecycle.Unlock()
		if err := a.startAgent(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/agent/stop", api(func(w http.ResponseWriter, r *http.Request) {
		a.lifecycle.Lock()
		defer a.lifecycle.Unlock()
		a.stopAgent()
		a.mu.Lock()
		if a.settings.AutoStart {
			a.settings.AutoStart = false
			if err := saveSettings(a.settings); err != nil {
				a.mu.Unlock()
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "已暂停，但无法关闭下次自动启动: " + err.Error()})
				return
			}
		}
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/agent/refresh", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		ag := a.agentClient
		a.mu.Unlock()
		if ag == nil {
			writeJSON(w, 409, map[string]string{"error": "被控未启动"})
			return
		}
		before := ag.Snapshot()
		if err := ag.RefreshCode(); err != nil {
			writeJSON(w, 409, map[string]string{"error": err.Error()})
			return
		}
		deadline := time.Now().Add(3 * time.Second)
		for {
			snap := ag.Snapshot()
			rotated := snap.Rotations > before.Rotations
			if (rotated || before.HasStaticCode) && (true) && snap.Ready {
				res := a.buildState()
				res["code_rotated"] = rotated
				writeJSON(w, 200, res)
				return
			}
			if time.Now().After(deadline) || !snap.Connected || r.Context().Err() != nil {
				writeJSON(w, 409, map[string]string{"error": "尚未收到中继确认，请查看当前状态"})
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	}))

	mux.HandleFunc("/api/agent/kick", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		ag := a.agentClient
		a.mu.Unlock()
		if ag == nil {
			writeJSON(w, 409, map[string]string{"error": "被控未启动"})
			return
		}
		before := ag.Snapshot()
		if err := ag.Kick(); err != nil {
			writeJSON(w, 409, map[string]string{"error": err.Error()})
			return
		}
		deadline := time.Now().Add(3 * time.Second)
		for {
			snap := ag.Snapshot()
			rotated := snap.Rotations > before.Rotations
			if (rotated || before.HasStaticCode) && (snap.Paired == "") && snap.Ready {
				res := a.buildState()
				res["code_rotated"] = rotated
				writeJSON(w, 200, res)
				return
			}
			if time.Now().After(deadline) || !snap.Connected || r.Context().Err() != nil {
				writeJSON(w, 409, map[string]string{"error": "尚未收到中继确认，请查看当前状态"})
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	}))

	mux.HandleFunc("/api/agent/desktop/resume", api(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		a.mu.Lock()
		ag := a.agentClient
		a.mu.Unlock()
		if ag == nil {
			writeJSON(w, 409, map[string]string{"error": "被控未启动"})
			return
		}
		ag.ResumeDesktopControl()
		writeJSON(w, 200, a.buildState())
	}))

	mux.HandleFunc("/api/agent/logs/clear", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		ag := a.agentClient
		a.mu.Unlock()
		if ag != nil {
			ag.ClearLogs()
		}
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/agent/confirm", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Allow bool `json:"allow"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		a.mu.Lock()
		ag := a.agentClient
		a.mu.Unlock()
		if ag != nil {
			ag.RespondConfirm(body.Allow)
		}
		writeJSON(w, http.StatusOK, a.buildState())
	}))
	mux.HandleFunc("/api/agent/whitelist", api(a.handleWhitelist))
	mux.HandleFunc("/api/agent/whitelist/remove", api(a.handleWhitelistRemove))
	mux.HandleFunc("/api/agent/whitelist/trust-current", api(a.handleWhitelistTrustCurrent))
	mux.HandleFunc("/api/agent/whitelist/bind-offer", api(a.handleWhitelistBindOffer))
	mux.HandleFunc("/api/agent/whitelist/bind-clear", api(a.handleWhitelistBindClear))
	mux.HandleFunc("/api/agent/elevation/respond", api(a.handleElevationRespond))
	mux.HandleFunc("/api/agent/elevation/revoke", api(a.handleElevationRevoke))

	mux.HandleFunc("/api/agent/settings", api(func(w http.ResponseWriter, r *http.Request) {
		if err := a.requireLocalPhysicalWhenPaired(); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
			return
		}
		a.lifecycle.Lock()
		defer a.lifecycle.Unlock()
		var s Settings
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		s.Server = strings.TrimSpace(s.Server)
		if s.Server == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "中继服务器地址不能为空"})
			return
		}
		s.RootDir = strings.TrimSpace(s.RootDir)
		s.DownloadDir = strings.TrimSpace(s.DownloadDir)
		s.ProxyMode = netutil.NormalizeProxyMode(s.ProxyMode)
		s.ProxyURL = strings.TrimSpace(s.ProxyURL)
		s.LocalAddr = strings.TrimSpace(s.LocalAddr)
		if s.TransferWindow < 0 || s.TransferWindow > protocol.MaxTransferWindow {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("传输并发窗口须在 1–%d 之间", protocol.MaxTransferWindow)})
			return
		}
		if s.UIPort != 0 && (s.UIPort < 1024 || s.UIPort > 65535) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "本机 UI 端口须为 0（自动随机）或 1024–65535"})
			return
		}
		if err := s.outboundOptions().Validate(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		s.StaticCode = protocol.NormalizeAccessCode(s.StaticCode)
		if strings.TrimSpace(s.Shell) == "" {
			s.Shell = "auto"
		}
		if s.RootDir != "" {
			info, err := os.Stat(s.RootDir)
			if err != nil || !info.IsDir() {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "目录限制路径不存在或不是文件夹"})
				return
			}
		}
		a.mu.Lock()
		prev := a.settings
		wasRunning := a.agentRunning
		a.mu.Unlock()
		if !netutil.SameRelay(prev.Server, s.Server) && prev.Server != "" {
			if (s.ServerKey != "" && s.ServerKey == prev.ServerKey) ||
				(s.TLSPin != "" && s.TLSPin == prev.TLSPin) ||
				(s.StaticCode != "" && s.StaticCode == prev.StaticCode) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "更换中继不能沿用原密钥、指纹或固定验证码。请先清空后保存，再为新中继配置。"})
				return
			}
		}
		if _, err := netutil.RelayTLS(s.Server, s.TLSPin); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		s.TLSPin = strings.TrimSpace(s.TLSPin)
		if s.RootDir != "" || s.ReadOnly {
			s.AllowExec = false
			s.AllowDesktop = false
		}
		if err := saveLaunchSettings(prev, s); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		s.CloseBehavior = s.effectiveCloseBehavior()
		s.KeepBackground = s.CloseBehavior == "tray"
		a.mu.Lock()
		a.revokeLocked()
		a.settingsWarning = ""
		a.settings = s
		a.mu.Unlock()
		winSetCloseBehavior(s.CloseBehavior)
		setMinimizeTray(s.MinimizeTray)
		a.ctrlClient.SetTransferWindow(s.effectiveWindow())
		needRestart := prev.Server != s.Server ||
			prev.ServerKey != s.ServerKey ||
			prev.TLSPin != s.TLSPin ||
			prev.AllowExec != s.AllowExec ||
			prev.AllowDesktop != s.AllowDesktop ||
			prev.RootDir != s.RootDir ||
			prev.StaticCode != s.StaticCode ||
			prev.ReadOnly != s.ReadOnly ||
			prev.RequireConfirm != s.RequireConfirm ||
			prev.Shell != s.Shell ||
			prev.auditLogEnabled() != s.auditLogEnabled() ||
			prev.ProxyMode != s.ProxyMode ||
			prev.ProxyURL != s.ProxyURL ||
			prev.LocalAddr != s.LocalAddr
		if needRestart && wasRunning {
			if err := a.restartAgent(); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
		} else {
			a.broadcastState()
		}
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/mcp/grant", api(a.handleGrant))
	mux.HandleFunc("/api/mcp/revoke", api(a.handleGrant))
	mux.HandleFunc("/api/mcp/skill", api(func(w http.ResponseWriter, r *http.Request) {
		st, err := skill.Inspect(r.URL.Query().Get("dir"))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		st.Content = skill.Content
		writeJSON(w, http.StatusOK, st)
	}))
	mux.HandleFunc("/api/mcp/skill/install", api(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		var body struct {
			Dir   string `json:"dir"`
			Force bool   `json:"force"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		res, err := skill.Install(body.Dir, body.Force)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))
	mux.HandleFunc("/api/ctrl/retry", api(a.handleRetry))
	mux.HandleFunc("/api/ctrl/connect", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID     string `json:"id"`
			Code   string `json:"code"`
			Server string `json:"server"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		a.mu.Lock()
		s := a.settings
		a.mu.Unlock()
		srv := strings.TrimSpace(body.Server)
		if srv == "" {
			srv = s.Server
		}
		if srv == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请先填写中继服务器地址"})
			return
		}
		profile := s.profileFor(srv)
		profile.DeviceID = body.ID
		profile.AccessCode = body.Code
		a.completeCtrlConnect(w, r, srv, profile, false)
	}))
	mux.HandleFunc("/api/ctrl/connect-trusted", api(a.handleCtrlConnectTrusted))
	mux.HandleFunc("/api/ctrl/connect-bind", api(a.handleCtrlConnectBind))
	mux.HandleFunc("/api/ctrl/trusted-hosts/remove", api(a.handleCtrlTrustedHostsRemove))
	mux.HandleFunc("/api/ctrl/probe-devices", api(a.handleCtrlProbeDevices))
	mux.HandleFunc("/api/ctrl/elevate", api(a.handleCtrlElevate))

	mux.HandleFunc("/api/ctrl/disconnect", api(func(w http.ResponseWriter, r *http.Request) {
		a.disconnectController()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/ctrl/notice/clear", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.ctrlNotice = nil
		a.mu.Unlock()
		a.broadcastState()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/mcp/events/clear", api(func(w http.ResponseWriter, r *http.Request) {
		if err := controller.ClearMCPEvents(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		a.reloadHistory()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/ctrl/cancel", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		fn := a.execCancel
		a.mu.Unlock()
		if fn != nil {
			fn()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/relay/ping", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		s := a.settings
		a.mu.Unlock()
		raw := strings.TrimSpace(r.URL.Query().Get("server"))
		if raw == "" {
			raw = s.Server
		}
		if raw == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请先填写中继服务器地址"})
			return
		}
		profile := s.profileFor(raw)
		if r.URL.Query().Has("pin") {
			profile.TLSPin = r.URL.Query().Get("pin")
		}
		writeJSON(w, http.StatusOK, netutil.PingRelay(raw, profile.TLSPin, s.outboundOptions()))
	}))

	mux.HandleFunc("/api/ctrl/ping", api(func(w http.ResponseWriter, r *http.Request) {
		if !a.ctrlClient.Connected() {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "未连接目标机"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		start := time.Now()
		if _, err := a.ctrlClient.SysInfo(ctx); err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rtt_ms": time.Since(start).Milliseconds()})
	}))

	mux.HandleFunc("/api/ctrl/info", api(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		info, err := a.ctrlClient.SysInfo(ctx)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, info)
	}))
	mux.HandleFunc("/api/ctrl/desktop/ws", api(a.handleDesktopWS))

	mux.HandleFunc("/api/ctrl/exec", api(func(w http.ResponseWriter, r *http.Request) {
		var req protocol.ExecReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		t := req.TimeoutSec
		if t <= 0 {
			t = protocol.DefaultExecTimeoutSec
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Duration(t+10)*time.Second)
		a.mu.Lock()
		a.execCancel = cancel
		a.mu.Unlock()
		defer func() {
			cancel()
			a.mu.Lock()
			a.execCancel = nil
			a.mu.Unlock()
		}()
		resp, err := a.ctrlClient.Exec(ctx, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/ls", api(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		resp, err := a.ctrlClient.ListDir(ctx, r.URL.Query().Get("path"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		a.reconcileUploadsWithDir(resp.Path, resp.Entries)
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/read", api(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		resp, err := a.ctrlClient.ReadFile(ctx, protocol.ReadFileReq{
			Path:  r.URL.Query().Get("path"),
			Limit: protocol.MaxReadLimitBytes,
		})
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/write", api(func(w http.ResponseWriter, r *http.Request) {
		var req protocol.WriteFileReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if req.ExpectedRevision == "" || req.Append || req.MkdirParents {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "仅完整加载的文本文件可以保存，请重新打开文件"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		var resp protocol.WriteFileResp
		err := a.ctrlClient.Call(ctx, protocol.ActionEditFile, req, &resp)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/mkdir", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		resp, err := a.ctrlClient.Mkdir(ctx, body.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/delete", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path      string `json:"path"`
			Recursive bool   `json:"recursive"`
			Permanent bool   `json:"permanent"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		resp, err := a.ctrlClient.DeleteWithOptions(ctx, protocol.DeleteReq{
			Path:      body.Path,
			Recursive: body.Recursive,
			Permanent: body.Permanent,
		})
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		mode := "已从目标机删除"
		if resp.Trashed {
			mode = "已移入目标机回收站"
		}
		a.markUploadsDeletedByPath(resp.Path, body.Recursive, mode)
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/copy", api(func(w http.ResponseWriter, r *http.Request) {
		var body protocol.CopyReq
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		resp, err := a.ctrlClient.CopyPath(ctx, body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, protocol.FileErrorResponse(err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/move", api(func(w http.ResponseWriter, r *http.Request) {
		var body protocol.MoveReq
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		resp, err := a.ctrlClient.MovePath(ctx, body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, protocol.FileErrorResponse(err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/upload", api(func(w http.ResponseWriter, r *http.Request) {
		peer := a.ctrlClient.Peer()
		if peer == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "未连接目标机"})
			return
		}
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		defer file.Close()

		remoteDir := strings.TrimSpace(r.FormValue("remote_dir"))
		remotePath := strings.TrimSpace(r.FormValue("remote_path"))
		relPath := sanitizeRelUploadPath(r.FormValue("rel_path"))
		if remotePath == "" {
			leaf := header.Filename
			if relPath != "" {
				leaf = relPath
			}
			if remoteDir != "" {
				sep := "\\"
				if strings.Contains(remoteDir, "/") && !strings.Contains(remoteDir, "\\") {
					sep = "/"
				}
				leaf = strings.ReplaceAll(leaf, "/", sep)
				remotePath = strings.TrimRight(remoteDir, "\\/") + sep + leaf
			} else {
				remotePath = leaf
			}
		}

		tmp, err := os.CreateTemp("", "agentrelay-ui-up-*")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		tmpPath := tmp.Name()
		written, err := io.Copy(tmp, file)
		if closeErr := tmp.Close(); err == nil {
			err = closeErr
		}
		if err == nil && written != header.Size {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			_ = os.Remove(tmpPath)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}

		buf := make([]byte, 8)
		_, _ = rand.Read(buf)
		taskID := hex.EncodeToString(buf)
		displayName := header.Filename
		if relPath != "" {
			displayName = relPath
		}
		a.mu.Lock()
		targetID := a.ctrlLastID
		entry := &uploadEntry{peer: peer,
			task: UploadTask{
				ID:         taskID,
				TargetID:   targetID,
				Name:       displayName,
				RelPath:    relPath,
				RemotePath: remotePath,
				Size:       written,
				Status:     "queued",
				StartedAt:  time.Now().Format("15:04:05"),
			},
			tmpPath: tmpPath,
		}
		a.uploads = append(a.uploads, entry)
		a.pruneUploadsLocked()
		startWorker := !a.uploadBusy
		if startWorker {
			a.uploadBusy = true
		}
		snap := entry.task
		a.mu.Unlock()

		if startWorker {
			go a.runUploadQueue()
		}
		a.broadcastState()
		writeJSON(w, http.StatusAccepted, map[string]any{"id": taskID, "task": snap})
	}))

	mux.HandleFunc("/api/ctrl/upload/cancel", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ok := a.cancelUpload(strings.TrimSpace(body.ID))
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok})
	}))

	mux.HandleFunc("/api/ctrl/upload/delete", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		alreadyGone, err := a.deleteUploadedFile(ctx, strings.TrimSpace(body.ID))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "already_gone": alreadyGone})
	}))

	mux.HandleFunc("/api/ctrl/upload/remove", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ok := a.removeUploadRecord(strings.TrimSpace(body.ID))
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok})
	}))

	mux.HandleFunc("/api/ctrl/upload/clear", api(func(w http.ResponseWriter, r *http.Request) {
		a.clearFinishedUploads()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/ctrl/download/scan-dir", api(func(w http.ResponseWriter, r *http.Request) {
		if !a.ctrlClient.Connected() {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "未连接目标机"})
			return
		}
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		res, err := a.scanRemoteDirForDownload(ctx, strings.TrimSpace(body.Path))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))

	mux.HandleFunc("/api/ctrl/download/enqueue", api(func(w http.ResponseWriter, r *http.Request) {
		peer := a.ctrlClient.Peer()
		if peer == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "未连接目标机"})
			return
		}
		var body struct {
			Items []struct {
				RemotePath string `json:"remote_path"`
				RelPath    string `json:"rel_path"`
				Size       int64  `json:"size"`
			} `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if len(body.Items) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "未指定要下载的文件"})
			return
		}
		a.mu.Lock()
		baseDir := a.settings.effectiveDownloadDir()
		targetID := a.ctrlLastID
		ids := make([]string, 0, len(body.Items))
		now := time.Now().Format("15:04:05")
		for _, it := range body.Items {
			rp := strings.TrimSpace(it.RemotePath)
			if rp == "" {
				continue
			}
			rel := sanitizeRelUploadPath(it.RelPath)
			name := filepath.Base(strings.ReplaceAll(rp, "\\", "/"))
			localTarget := filepath.Join(baseDir, name)
			if rel != "" {
				name = rel
				localTarget = filepath.Join(baseDir, filepath.FromSlash(rel))
			}
			buf := make([]byte, 8)
			_, _ = rand.Read(buf)
			id := hex.EncodeToString(buf)
			a.downloads = append(a.downloads, &downloadEntry{peer: peer,
				task: DownloadTask{
					ID:         id,
					TargetID:   targetID,
					Name:       name,
					RemotePath: rp,
					LocalPath:  localTarget,
					Size:       it.Size,
					Status:     "queued",
					StartedAt:  now,
				},
			})
			ids = append(ids, id)
		}
		a.pruneDownloadsLocked()
		startWorker := len(ids) > 0 && !a.downloadBusy
		if startWorker {
			a.downloadBusy = true
		}
		a.mu.Unlock()

		if startWorker {
			go a.runDownloadQueue()
		}
		a.broadcastState()
		writeJSON(w, http.StatusAccepted, map[string]any{"queued": len(ids), "ids": ids, "download_dir": baseDir})
	}))

	mux.HandleFunc("/api/ctrl/download/cancel", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ok := a.cancelDownload(strings.TrimSpace(body.ID))
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok})
	}))

	mux.HandleFunc("/api/ctrl/download/remove", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ok := a.removeDownloadRecord(strings.TrimSpace(body.ID))
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok})
	}))

	mux.HandleFunc("/api/ctrl/download/clear", api(func(w http.ResponseWriter, r *http.Request) {
		a.clearFinishedDownloads()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/ctrl/download/dir", api(func(w http.ResponseWriter, r *http.Request) {
		a.lifecycle.Lock()
		defer a.lifecycle.Unlock()
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		p := strings.TrimSpace(body.Path)
		if p != "" {
			info, err := os.Stat(p)
			if err != nil || !info.IsDir() {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "下载目录不存在或不是文件夹"})
				return
			}
		}
		a.mu.Lock()
		next := a.settings
		next.DownloadDir = p
		if err := saveSettings(next); err != nil {
			a.mu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		a.settings = next
		eff := next.effectiveDownloadDir()
		a.mu.Unlock()
		a.broadcastState()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "download_dir": eff})
	}))

	mux.HandleFunc("/api/ctrl/transfer-window", api(func(w http.ResponseWriter, r *http.Request) {
		a.lifecycle.Lock()
		defer a.lifecycle.Unlock()
		var body struct {
			Window int `json:"window"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if body.Window < 1 || body.Window > protocol.MaxTransferWindow {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("并发路数须在 1–%d 之间", protocol.MaxTransferWindow)})
			return
		}
		a.mu.Lock()
		next := a.settings
		next.TransferWindow = body.Window
		if err := saveSettings(next); err != nil {
			a.mu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		a.settings = next
		a.mu.Unlock()
		a.ctrlClient.SetTransferWindow(body.Window)
		a.broadcastState()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "transfer_window": body.Window})
	}))

	mux.HandleFunc("/api/ctrl/download", api(func(w http.ResponseWriter, r *http.Request) {
		remotePath := strings.TrimSpace(r.URL.Query().Get("path"))
		if remotePath == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "path is required"})
			return
		}
		tmp, err := os.CreateTemp("", "agentrelay-ui-dl-*")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		tmpPath := tmp.Name()
		_ = tmp.Close()
		defer os.Remove(tmpPath)

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		if _, err := a.ctrlClient.DownloadFile(ctx, remotePath, tmpPath); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		name := filepath.Base(strings.ReplaceAll(remotePath, "\\", "/"))
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeFile(w, r, tmpPath)
	}))

	mux.HandleFunc("/api/ime", api(func(w http.ResponseWriter, r *http.Request) {
		ascii := r.URL.Query().Get("mode") == "en"
		setIMEASCII(ascii)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/dialog/pick-folder", api(func(w http.ResponseWriter, r *http.Request) {
		title := strings.TrimSpace(r.URL.Query().Get("title"))
		path, err := pickLocalFolder(title)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"path": path, "canceled": path == ""})
	}))

	mux.HandleFunc("/api/local/open-folder", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.TrimSpace(body.Path) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "path is required"})
			return
		}
		if err := openLocalFolder(body.Path); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/local/open-file", api(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		var body struct {
			Path string `json:"path"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		target := strings.TrimSpace(body.Path)
		if target == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "path is required"})
			return
		}
		allowedPath, ok := a.resolveAllowedLocalOpenFile(target)
		if !ok {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "仅允许直接打开本次下载或传输记录中的本地文件"})
			return
		}
		if err := openLocalFile(allowedPath); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/win/drag", api(func(w http.ResponseWriter, r *http.Request) {
		winStartDrag()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/win/min", api(func(w http.ResponseWriter, r *http.Request) {
		winMinimize()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/win/max", api(func(w http.ResponseWriter, r *http.Request) {
		maxed := winToggleMaximize()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "maximized": maxed})
	}))

	mux.HandleFunc("/api/win/close", api(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action   string `json:"action"`
			Remember bool   `json:"remember"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req)
		action := strings.ToLower(strings.TrimSpace(req.Action))
		a.mu.Lock()
		s := a.settings
		native := a.nativeMode
		if action != "tray" && action != "exit" {
			action = s.effectiveCloseBehavior()
			if action == "ask" {
				action = "exit"
			}
		}
		if req.Remember && (action == "tray" || action == "exit") {
			s.CloseBehavior = action
			s.KeepBackground = action == "tray"
			a.settings = s
		}
		a.mu.Unlock()
		if req.Remember && (action == "tray" || action == "exit") {
			_ = saveSettings(s)
			winSetCloseBehavior(action)
			a.broadcastState()
		}
		toTray := native && action == "tray"
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "minimized_to_tray": toTray, "close_behavior": s.effectiveCloseBehavior()})
		go func() {
			time.Sleep(60 * time.Millisecond)
			if toTray {
				winHideToTray()
				return
			}
			winClose()
			a.requestShutdown()
		}()
	}))

	mux.HandleFunc("/api/app/quit", api(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		go func() {
			time.Sleep(150 * time.Millisecond)
			a.requestShutdown()
		}()
	}))

	return mux
}

func (a *App) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan struct{}, 1)
	a.mu.Lock()
	a.sseClients[ch] = struct{}{}
	a.activeSSE++
	if a.exitTimer != nil {
		a.exitTimer.Stop()
		a.exitTimer = nil
	}
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		delete(a.sseClients, ch)
		a.activeSSE--
		if a.activeSSE == 0 && !a.nativeMode && !a.noAutoExit && !a.settings.KeepBackground && !a.shuttingDown {
			a.exitTimer = time.AfterFunc(12*time.Second, func() {
				a.mu.Lock()
				shouldExit := a.activeSSE == 0 && !a.settings.KeepBackground && !a.shuttingDown
				a.mu.Unlock()
				if shouldExit {
					a.requestShutdown()
				}
			})
		}
		a.mu.Unlock()
	}()

	prev := a.buildState()
	if initData, err := json.Marshal(prev); err == nil {
		fmt.Fprintf(w, "data: %s\n\n", initData)
		flusher.Flush()
	}

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			next := a.buildState()
			patch := stateDelta(prev, next)
			if len(patch) == 0 {
				continue
			}
			data, err := json.Marshal(map[string]any{"delta": patch})
			if err != nil {
				continue
			}
			prev = next
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (a *App) uploadSnapshots() []UploadTask {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]UploadTask, 0, len(a.uploads))
	// Return newest first so active/recent uploads appear at the top.
	for i := len(a.uploads) - 1; i >= 0; i-- {
		out = append(out, a.uploads[i].task)
	}
	return out
}

func (a *App) pruneUploadsLocked() {
	if len(a.uploads) <= maxUploadHistory {
		return
	}
	var kept []*uploadEntry
	finished := 0
	for i := len(a.uploads) - 1; i >= 0; i-- {
		e := a.uploads[i]
		if e.task.Status == "queued" || e.task.Status == "uploading" {
			kept = append(kept, e)
			continue
		}
		if finished < maxUploadHistory {
			finished++
			kept = append(kept, e)
		} else {
			a.dropUploadLocked(e)
		}
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	a.uploads = kept
}

func (a *App) runUploadQueue() {
	for {
		a.mu.Lock()
		var next *uploadEntry
		for _, e := range a.uploads {
			if e.task.Status == "queued" {
				next = e
				break
			}
		}
		if next == nil {
			a.uploadBusy = false
			a.mu.Unlock()
			return
		}
		if next.peer == "" || a.ctrlClient.Peer() != next.peer {
			next.task.Status = "error"
			next.task.Error = "连接已断开，请重新连接原设备后重试"
			next.task.FinishedAt = time.Now().Format("15:04:05")
			a.holdUploadLocked(next)
			a.broadcastStateLocked()
			a.mu.Unlock()
			continue
		}
		ctx, cancel := context.WithCancel(controller.WithResume(controller.ForPeer(context.Background(), next.peer), next.task.ID))
		nowStart := time.Now()
		next.task.Status = "uploading"
		next.task.SpeedBps = 0
		next.gate = &controller.PauseGate{}
		ctx = controller.WithPauseGate(ctx, next.gate)
		next.cancel = cancel
		next.lastPush = time.Time{}
		next.startedAtT = nowStart
		next.lastSpeedT = nowStart
		next.lastSpeedB = 0
		tmpPath := next.tmpPath
		remotePath := next.task.RemotePath
		a.mu.Unlock()
		a.broadcastState()

		_, err := a.ctrlClient.UploadFileWithProgress(ctx, tmpPath, remotePath, func(sent, total int64) {
			a.mu.Lock()
			if next.task.Status != "uploading" {
				a.mu.Unlock()
				return
			}
			next.task.Sent = sent
			if total > 0 {
				pct := int(sent * 100 / total)
				if pct > 100 {
					pct = 100
				}
				next.task.Percent = pct
			} else {
				next.task.Percent = 100
			}
			now := time.Now()
			if next.lastPush.IsZero() {
				next.lastSpeedT = now
				next.lastSpeedB = sent
			}
			if dt := now.Sub(next.lastSpeedT).Seconds(); dt >= 0.15 && sent >= next.lastSpeedB {
				inst := float64(sent-next.lastSpeedB) / dt
				if next.task.SpeedBps > 0 {
					next.task.SpeedBps = int64(0.6*float64(next.task.SpeedBps) + 0.4*inst)
				} else {
					next.task.SpeedBps = int64(inst)
				}
				next.lastSpeedT = now
				next.lastSpeedB = sent
			}
			push := sent == 0 || sent >= total || now.Sub(next.lastPush) >= 120*time.Millisecond
			if push {
				next.lastPush = now
			}
			a.mu.Unlock()
			if push {
				a.broadcastState()
			}
		})
		cancel()
		a.mu.Lock()
		next.cancel = nil
		next.gate = nil
		next.task.Paused = false
		if next.task.Status != "canceled" {
			next.task.FinishedAt = time.Now().Format("15:04:05")
			switch {
			case err == nil:
				next.task.Status = "done"
				next.task.Sent = next.task.Size
				next.task.Percent = 100
				if el := time.Since(next.startedAtT).Seconds(); el > 0 && next.task.Size > 0 {
					next.task.SpeedBps = int64(float64(next.task.Size) / el)
				}
			case errors.Is(err, context.Canceled):
				next.task.Status = "canceled"
				next.task.SpeedBps = 0
				next.task.Error = "已取消"
			default:
				next.task.Status = "error"
				next.task.SpeedBps = 0
				next.task.Error = err.Error()
			}
		} else {
			next.task.SpeedBps = 0
		}
		if next.task.Status == "error" && (a.ctrlClient.Peer() != next.peer || errors.Is(err, controller.ErrIdle) || a.ctrlClient.HasCheckpoint(next.task.ID)) {
			a.holdUploadLocked(next)
		} else {
			a.dropUploadLocked(next)
		}
		a.pruneUploadsLocked()
		a.mu.Unlock()
		a.broadcastState()
	}
}

func (a *App) cancelUpload(id string) bool {
	if id == "" {
		return false
	}
	var cancelFn context.CancelFunc
	var rmPath string
	found := false
	a.mu.Lock()
	for _, e := range a.uploads {
		if e.task.ID != id {
			continue
		}
		if e.task.Status == "queued" {
			e.task.Status = "canceled"
			e.task.Error = "已取消"
			e.task.FinishedAt = time.Now().Format("15:04:05")
			rmPath = e.tmpPath
			e.tmpPath = ""
			found = true
		} else if e.task.Status == "uploading" {
			e.task.Status = "canceled"
			e.task.Error = "已取消"
			e.task.FinishedAt = time.Now().Format("15:04:05")
			cancelFn = e.cancel
			found = true
		}
		break
	}
	a.mu.Unlock()
	if rmPath != "" {
		_ = os.Remove(rmPath)
	}
	if cancelFn != nil {
		cancelFn()
	}
	if found {
		a.broadcastState()
	}
	return found
}

func (a *App) cancelAllUploadsLocked(reason string) []context.CancelFunc {
	var cancels []context.CancelFunc
	now := time.Now().Format("15:04:05")
	for _, e := range a.uploads {
		if e.task.Retryable || e.task.Status == "queued" {
			a.dropUploadLocked(e)
			e.task.Status = "canceled"
			e.task.Error = reason
			e.task.FinishedAt = now
		} else if e.task.Status == "uploading" {
			e.task.Status = "canceled"
			e.task.Error = reason
			e.task.FinishedAt = now
			if e.cancel != nil {
				cancels = append(cancels, e.cancel)
			}
		}
	}
	return cancels
}

func (a *App) cancelAllUploads(reason string) {
	a.mu.Lock()
	cancels := a.cancelAllUploadsLocked(reason)
	a.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
}

func sanitizeRelUploadPath(raw string) string {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	s = strings.TrimLeft(s, "/")
	if s == "" {
		return ""
	}
	parts := strings.Split(s, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			continue
		}
		clean = append(clean, p)
	}
	return strings.Join(clean, "/")
}

var (
	patLogUploadDone = regexp.MustCompile(`^UPLOAD DONE\s+(.+?)\s+\((\d+)\s+bytes\)$`)
	patLogWrite      = regexp.MustCompile(`^WRITE\s+(.+?)\s+\((\d+)\s+bytes\)$`)
	patLogDownload   = regexp.MustCompile(`^DOWNLOAD DONE\s+(.+?)\s+\((\d+)\s+bytes\)$`)
	patLogDelete     = regexp.MustCompile(`^DELETE\s+(?:\[([^\]]+)\]\s+)?(.+?)(?:\s+\(recursive=(true|false)\))?$`)
)

// AgentTransfer summarizes a received or sent file with live deletion awareness.
type AgentTransfer struct {
	Dir        string `json:"dir"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Time       string `json:"time"`
	Deleted    bool   `json:"deleted,omitempty"`
	DeleteMode string `json:"delete_mode,omitempty"`
}

func normRemotePath(p string) string {
	s := strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	s = strings.TrimRight(s, "/")
	return strings.ToLower(s)
}

func parentOfRemotePath(p string) string {
	s := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
	idx := strings.LastIndex(s, "/")
	if idx < 0 {
		return ""
	}
	if idx == 0 {
		return "/"
	}
	return s[:idx]
}

func isNotExistErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "no such file") ||
		strings.Contains(s, "cannot find the file") ||
		strings.Contains(s, "cannot find the path") ||
		strings.Contains(s, "file not found") ||
		strings.Contains(s, "does not exist")
}

func buildAgentTransfers(logs []agent.LogEntry) []AgentTransfer {
	out := make([]AgentTransfer, 0)
	for _, l := range logs {
		m := l.Message
		if mu := patLogUploadDone.FindStringSubmatch(m); mu != nil {
			var sz int64
			_, _ = fmt.Sscanf(mu[2], "%d", &sz)
			p := strings.TrimSpace(mu[1])
			out = append(out, AgentTransfer{
				Dir:  "recv",
				Name: filepath.Base(p),
				Path: p,
				Size: sz,
				Time: l.Time,
			})
			continue
		}
		if mw := patLogWrite.FindStringSubmatch(m); mw != nil {
			var sz int64
			_, _ = fmt.Sscanf(mw[2], "%d", &sz)
			p := strings.TrimSpace(mw[1])
			out = append(out, AgentTransfer{
				Dir:  "recv",
				Name: filepath.Base(p),
				Path: p,
				Size: sz,
				Time: l.Time,
			})
			continue
		}
		if md := patLogDownload.FindStringSubmatch(m); md != nil {
			p := strings.TrimSpace(md[1])
			var sz int64
			_, _ = fmt.Sscanf(md[2], "%d", &sz)
			out = append(out, AgentTransfer{
				Dir:  "send",
				Name: filepath.Base(p),
				Path: p,
				Size: sz,
				Time: l.Time,
			})
			continue
		}
		if mdel := patLogDelete.FindStringSubmatch(m); mdel != nil {
			tag := strings.TrimSpace(mdel[1])
			if tag == "失败" {
				continue
			}
			delPath := normRemotePath(mdel[2])
			rec := mdel[3] == "true"
			mode := "已删除"
			if tag == "回收站" {
				mode = "回收站"
			}
			for i := range out {
				if out[i].Dir != "recv" || out[i].Deleted {
					continue
				}
				np := normRemotePath(out[i].Path)
				if np == delPath || (rec && delPath != "" && strings.HasPrefix(np, delPath+"/")) {
					out[i].Deleted = true
					out[i].DeleteMode = mode
				}
			}
		}
	}
	// Check disk existence for still-live received files (catches shell rm / manual deletion).
	checked := make(map[string]bool)
	for i := range out {
		if out[i].Dir != "recv" || out[i].Deleted {
			continue
		}
		p := out[i].Path
		if gone, ok := checked[p]; ok {
			if gone {
				out[i].Deleted = true
				out[i].DeleteMode = "已删除"
			}
			continue
		}
		_, err := os.Stat(p)
		gone := errors.Is(err, os.ErrNotExist)
		checked[p] = gone
		if gone {
			out[i].Deleted = true
			out[i].DeleteMode = "已删除"
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (a *App) reconcileUploadsWithDir(dirPath string, entries []protocol.DirEntry) {
	nd := normRemotePath(dirPath)
	if nd == "" {
		return
	}
	present := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		present[normRemotePath(e.Path)] = struct{}{}
	}
	changed := false
	now := time.Now().Format("15:04:05")
	a.mu.Lock()
	curID := a.ctrlLastID
	for _, e := range a.uploads {
		if e.task.Status != "done" || e.task.TargetID == "" || e.task.TargetID != curID {
			continue
		}
		if normRemotePath(parentOfRemotePath(e.task.RemotePath)) != nd {
			continue
		}
		if _, ok := present[normRemotePath(e.task.RemotePath)]; !ok {
			e.task.Status = "deleted"
			e.task.Error = "目标机上已不存在"
			e.task.FinishedAt = now
			changed = true
		}
	}
	a.mu.Unlock()
	if changed {
		a.broadcastState()
	}
}

func (a *App) markUploadsDeletedByPath(delPath string, recursive bool, reason string) {
	nd := normRemotePath(delPath)
	if nd == "" {
		return
	}
	changed := false
	now := time.Now().Format("15:04:05")
	a.mu.Lock()
	curID := a.ctrlLastID
	for _, e := range a.uploads {
		if e.task.Status != "done" || e.task.TargetID == "" || e.task.TargetID != curID {
			continue
		}
		np := normRemotePath(e.task.RemotePath)
		if np == nd || (recursive && strings.HasPrefix(np, nd+"/")) {
			e.task.Status = "deleted"
			e.task.Error = reason
			e.task.FinishedAt = now
			changed = true
		}
	}
	a.mu.Unlock()
	if changed {
		a.broadcastState()
	}
}

func (a *App) removeUploadRecord(id string) bool {
	if id == "" {
		return false
	}
	removed := false
	a.mu.Lock()
	kept := make([]*uploadEntry, 0, len(a.uploads))
	for _, e := range a.uploads {
		if e.task.ID == id && e.task.Status != "queued" && e.task.Status != "uploading" {
			removed = true
			a.dropUploadLocked(e)
			continue
		}
		kept = append(kept, e)
	}
	a.uploads = kept
	a.mu.Unlock()
	if removed {
		a.broadcastState()
	}
	return removed
}

func (a *App) deleteUploadedFile(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, fmt.Errorf("缺少上传任务 ID")
	}
	if !a.ctrlClient.Connected() {
		return false, fmt.Errorf("未连接目标机")
	}
	a.mu.Lock()
	var target *uploadEntry
	for _, e := range a.uploads {
		if e.task.ID == id {
			target = e
			break
		}
	}
	if target == nil {
		a.mu.Unlock()
		return false, fmt.Errorf("未找到对应的上传记录")
	}
	if target.task.Status != "done" {
		a.mu.Unlock()
		return false, fmt.Errorf("仅支持直接删除已上传完成的文件")
	}
	if target.task.TargetID == "" || target.task.TargetID != a.ctrlLastID {
		a.mu.Unlock()
		return false, fmt.Errorf("当前连接的目标机与上传时不一致，已拒绝直接删除")
	}
	remotePath := target.task.RemotePath
	a.mu.Unlock()

	_, err := a.ctrlClient.DeleteWithOptions(ctx, protocol.DeleteReq{
		Path:      remotePath,
		Recursive: false,
		Permanent: true,
	})
	alreadyGone := false
	if err != nil {
		if !isNotExistErr(err) {
			return false, err
		}
		alreadyGone = true
	}
	a.mu.Lock()
	if target.task.Status == "done" {
		target.task.Status = "deleted"
		if alreadyGone {
			target.task.Error = "目标机上已不存在"
		} else {
			target.task.Error = "已直接删除远程文件"
		}
		target.task.FinishedAt = time.Now().Format("15:04:05")
	}
	a.mu.Unlock()
	a.broadcastState()
	return alreadyGone, nil
}

func (a *App) watchMCPHistory() {
	path := controller.MCPHistoryPath()
	lastSig := "initial"
	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-a.shutdownCh:
			return
		case <-ticker.C:
			sig := ""
			if info, err := os.Stat(path); err == nil {
				sig = fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
			}
			if sig != lastSig {
				prev := lastSig
				lastSig = sig
				if prev != "" || sig != "" {
					a.reloadHistory()
				}
			}
		}
	}
}

func (a *App) clearFinishedUploads() {
	a.mu.Lock()
	var active []*uploadEntry
	for _, e := range a.uploads {
		if e.task.Status == "queued" || e.task.Status == "uploading" {
			active = append(active, e)
		} else {
			a.dropUploadLocked(e)
		}
	}
	a.uploads = active
	a.mu.Unlock()
	a.broadcastState()
}

type scanDownloadFile struct {
	RemotePath string `json:"remote_path"`
	RelPath    string `json:"rel_path"`
	Size       int64  `json:"size"`
}

type scanDownloadResp struct {
	Root        string             `json:"root"`
	FolderCount int                `json:"folder_count"`
	TotalSize   int64              `json:"total_size"`
	Truncated   bool               `json:"truncated"`
	Files       []scanDownloadFile `json:"files"`
}

func (a *App) scanRemoteDirForDownload(ctx context.Context, rootPath string) (scanDownloadResp, error) {
	if rootPath == "" {
		return scanDownloadResp{}, fmt.Errorf("缺少文件夹路径")
	}
	base := filepath.Base(strings.ReplaceAll(strings.TrimRight(rootPath, "\\/"), "\\", "/"))
	if base == "" || base == "." || base == "/" {
		base = "download"
	}
	res := scanDownloadResp{Root: rootPath, FolderCount: 1, Files: []scanDownloadFile{}}

	var walk func(dir, relPrefix string, depth int) error
	walk = func(dir, relPrefix string, depth int) error {
		if depth > maxScanDepth {
			res.Truncated = true
			return nil
		}
		listing, err := a.ctrlClient.ListDir(ctx, dir)
		if err != nil {
			return err
		}
		for _, e := range listing.Entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			rel := e.Name
			if relPrefix != "" {
				rel = relPrefix + "/" + e.Name
			}
			if e.IsDir {
				res.FolderCount++
				if err := walk(e.Path, rel, depth+1); err != nil {
					return err
				}
				if res.Truncated {
					return nil
				}
				continue
			}
			if len(res.Files) >= maxScanFiles {
				res.Truncated = true
				return nil
			}
			res.Files = append(res.Files, scanDownloadFile{
				RemotePath: e.Path,
				RelPath:    rel,
				Size:       e.Size,
			})
			res.TotalSize += e.Size
		}
		return nil
	}
	if err := walk(rootPath, base, 0); err != nil {
		return scanDownloadResp{}, err
	}
	return res, nil
}

func uniqueLocalPath(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	dir := filepath.Dir(p)
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(filepath.Base(p), ext)
	for i := 1; i < 1000; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return p
}

func (a *App) downloadSnapshots() []DownloadTask {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]DownloadTask, 0, len(a.downloads))
	for i := len(a.downloads) - 1; i >= 0; i-- {
		out = append(out, a.downloads[i].task)
	}
	return out
}

func (a *App) pruneDownloadsLocked() {
	if len(a.downloads) <= maxDownloadHistory {
		return
	}
	var kept []*downloadEntry
	finished := 0
	for i := len(a.downloads) - 1; i >= 0; i-- {
		e := a.downloads[i]
		if e.task.Status == "queued" || e.task.Status == "downloading" {
			kept = append(kept, e)
			continue
		}
		if finished < maxDownloadHistory {
			finished++
			kept = append(kept, e)
		} else {
			a.dropDownloadLocked(e)
		}
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	a.downloads = kept
}

func (a *App) runDownloadQueue() {
	for {
		a.mu.Lock()
		var next *downloadEntry
		for _, e := range a.downloads {
			if e.task.Status == "queued" {
				next = e
				break
			}
		}
		if next == nil {
			a.downloadBusy = false
			a.mu.Unlock()
			return
		}
		if next.peer == "" || a.ctrlClient.Peer() != next.peer {
			next.task.Status = "error"
			next.task.Error = "连接已断开，请重新连接原设备后重试"
			next.task.FinishedAt = time.Now().Format("15:04:05")
			a.holdDownloadLocked(next)
			a.broadcastStateLocked()
			a.mu.Unlock()
			continue
		}
		dst := uniqueLocalPath(next.task.LocalPath)
		ctx, cancel := context.WithCancel(controller.WithResume(controller.ForPeer(context.Background(), next.peer), next.task.ID))
		nowStart := time.Now()
		next.task.Status = "downloading"
		next.task.LocalPath = dst
		next.task.SpeedBps = 0
		next.gate = &controller.PauseGate{}
		ctx = controller.WithPauseGate(ctx, next.gate)
		next.cancel = cancel
		next.lastPush = time.Time{}
		next.startedAtT = nowStart
		next.lastSpeedT = nowStart
		next.lastSpeedB = 0
		remotePath := next.task.RemotePath
		a.mu.Unlock()
		a.broadcastState()

		committed, err := a.ctrlClient.DownloadFileWithProgress(ctx, remotePath, dst, func(got, total int64) {
			a.mu.Lock()
			if next.task.Status != "downloading" {
				a.mu.Unlock()
				return
			}
			next.task.Received = got
			if total > 0 {
				next.task.Size = total
				pct := int(got * 100 / total)
				if pct > 100 {
					pct = 100
				}
				next.task.Percent = pct
			} else if got == 0 {
				next.task.Percent = 0
			} else {
				next.task.Percent = 100
			}
			now := time.Now()
			if next.lastPush.IsZero() {
				next.lastSpeedT = now
				next.lastSpeedB = got
			}
			if dt := now.Sub(next.lastSpeedT).Seconds(); dt >= 0.15 && got >= next.lastSpeedB {
				inst := float64(got-next.lastSpeedB) / dt
				if next.task.SpeedBps > 0 {
					next.task.SpeedBps = int64(0.6*float64(next.task.SpeedBps) + 0.4*inst)
				} else {
					next.task.SpeedBps = int64(inst)
				}
				next.lastSpeedT = now
				next.lastSpeedB = got
			}
			push := got == 0 || (total > 0 && got >= total) || now.Sub(next.lastPush) >= 120*time.Millisecond
			if push {
				next.lastPush = now
			}
			a.mu.Unlock()
			if push {
				a.broadcastState()
			}
		})
		cancel()

		a.mu.Lock()
		next.cancel = nil
		next.gate = nil
		next.task.Paused = false
		if next.task.Status != "canceled" {
			next.task.FinishedAt = time.Now().Format("15:04:05")
			switch {
			case err == nil:
				next.task.Status = "done"
				next.task.Size = committed.Size
				next.task.Received = committed.Size
				next.task.Percent = 100
				if el := time.Since(next.startedAtT).Seconds(); el > 0 && committed.Size > 0 {
					next.task.SpeedBps = int64(float64(committed.Size) / el)
				}
			case errors.Is(err, context.Canceled):
				next.task.Status = "canceled"
				next.task.SpeedBps = 0
				next.task.Error = "已取消"
			default:
				next.task.Status = "error"
				next.task.SpeedBps = 0
				next.task.Error = err.Error()
			}
		} else {
			next.task.SpeedBps = 0
		}
		if next.task.Status == "error" && (a.ctrlClient.Peer() != next.peer || errors.Is(err, controller.ErrIdle) || a.ctrlClient.HasCheckpoint(next.task.ID)) {
			a.holdDownloadLocked(next)
		} else {
			a.dropDownloadLocked(next)
		}
		a.pruneDownloadsLocked()
		a.mu.Unlock()
		a.broadcastState()
	}
}

func (a *App) cancelDownload(id string) bool {
	if id == "" {
		return false
	}
	var cancelFn context.CancelFunc
	found := false
	a.mu.Lock()
	for _, e := range a.downloads {
		if e.task.ID != id {
			continue
		}
		if e.task.Status == "queued" {
			e.task.Status = "canceled"
			e.task.SpeedBps = 0
			e.task.Error = "已取消"
			e.task.FinishedAt = time.Now().Format("15:04:05")
			found = true
		} else if e.task.Status == "downloading" {
			e.task.Status = "canceled"
			e.task.SpeedBps = 0
			e.task.Error = "已取消"
			e.task.FinishedAt = time.Now().Format("15:04:05")
			cancelFn = e.cancel
			found = true
		}
		break
	}
	a.mu.Unlock()
	if cancelFn != nil {
		cancelFn()
	}
	if found {
		a.broadcastState()
	}
	return found
}

func (a *App) cancelAllDownloadsLocked(reason string) []context.CancelFunc {
	var cancels []context.CancelFunc
	now := time.Now().Format("15:04:05")
	for _, e := range a.downloads {
		if e.task.Retryable || e.task.Status == "queued" {
			a.dropDownloadLocked(e)
			e.task.Status = "canceled"
			e.task.SpeedBps = 0
			e.task.Error = reason
			e.task.FinishedAt = now
		} else if e.task.Status == "downloading" {
			e.task.Status = "canceled"
			e.task.SpeedBps = 0
			e.task.Error = reason
			e.task.FinishedAt = now
			if e.cancel != nil {
				cancels = append(cancels, e.cancel)
			}
		}
	}
	return cancels
}

func (a *App) cancelAllDownloads(reason string) {
	a.mu.Lock()
	cancels := a.cancelAllDownloadsLocked(reason)
	a.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
}

func (a *App) removeDownloadRecord(id string) bool {
	if id == "" {
		return false
	}
	removed := false
	a.mu.Lock()
	kept := make([]*downloadEntry, 0, len(a.downloads))
	for _, e := range a.downloads {
		if e.task.ID == id && e.task.Status != "queued" && e.task.Status != "downloading" {
			removed = true
			a.dropDownloadLocked(e)
			continue
		}
		kept = append(kept, e)
	}
	a.downloads = kept
	a.mu.Unlock()
	if removed {
		a.broadcastState()
	}
	return removed
}

func (a *App) clearFinishedDownloads() {
	a.mu.Lock()
	var active []*downloadEntry
	for _, e := range a.downloads {
		if e.task.Status == "queued" || e.task.Status == "downloading" {
			active = append(active, e)
		} else {
			a.dropDownloadLocked(e)
		}
	}
	a.downloads = active
	a.mu.Unlock()
	a.broadcastState()
}

func (a *App) resolveAllowedLocalOpenFile(raw string) (string, bool) {
	want := normalizeLocalPathKey(raw)
	if want == "" {
		return "", false
	}
	a.mu.Lock()
	for _, e := range a.downloads {
		if e.task.Status == "done" && normalizeLocalPathKey(e.task.LocalPath) == want {
			p := e.task.LocalPath
			a.mu.Unlock()
			return p, true
		}
	}
	ag := a.agentClient
	a.mu.Unlock()

	if ag != nil {
		for _, t := range buildAgentTransfers(ag.Snapshot().Logs) {
			if !t.Deleted && normalizeLocalPathKey(t.Path) == want {
				return t.Path, true
			}
		}
	}
	return "", false
}

func normalizeLocalPathKey(p string) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	abs, err := filepath.Abs(s)
	if err == nil {
		s = abs
	}
	s = filepath.Clean(s)
	if runtime.GOOS == "windows" {
		s = strings.ToLower(s)
	}
	return s
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
