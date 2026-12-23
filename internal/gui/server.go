package gui

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/protocol"
)

//go:embed ui/index.html assets/icon.png
var embeddedFS embed.FS

// DefaultServerURL can be optionally injected at build time via:
// -ldflags "-X agentrelay/internal/gui.DefaultServerURL=wss://your-relay.example.com:9443"
var DefaultServerURL = ""

// DefaultInsecureTLS can be set to "true" at build time for private self-signed relays.
var DefaultInsecureTLS = "false"

// Settings stores user-editable preferences in %APPDATA%\AgentRelay\settings.json.
type Settings struct {
	Server         string `json:"server"`
	ServerKey      string `json:"server_key,omitempty"`
	InsecureTLS    bool   `json:"insecure_tls"`
	RootDir        string `json:"root_dir,omitempty"`
	StaticCode     string `json:"static_code,omitempty"`
	ReadOnly       bool   `json:"read_only,omitempty"`
	RequireConfirm bool   `json:"require_confirm,omitempty"`
	Shell          string `json:"shell,omitempty"`
	KeepBackground bool   `json:"keep_background,omitempty"`
}

func defaultSettings() Settings {
	return Settings{
		Server:         DefaultServerURL,
		InsecureTLS:    strings.EqualFold(DefaultInsecureTLS, "true"),
		Shell:          "auto",
		KeepBackground: false,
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
	s := defaultSettings()
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		return s
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return defaultSettings()
	}
	if strings.TrimSpace(s.Server) == "" {
		s.Server = DefaultServerURL
	}
	if strings.TrimSpace(s.Shell) == "" {
		s.Shell = "auto"
	}
	return s
}

func saveSettings(s Settings) error {
	p := settingsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

// DisconnectNotice informs the controller UI that remote control has ended.
type DisconnectNotice struct {
	Reason   string `json:"reason"`
	Target   string `json:"target,omitempty"`
	Time     string `json:"time"`
	DeviceID string `json:"device_id,omitempty"`
}

// App coordinates the local loopback UI server, target agent, and remote controller.
type App struct {
	token   string
	exePath string

	mu           sync.Mutex
	settings     Settings
	agentClient  *agent.Client
	agentCancel  context.CancelFunc
	agentRunning bool
	ctrlClient   *controller.Client
	ctrlNotice   *DisconnectNotice
	ctrlLastID   string
	ctrlLastHost string
	execCancel   context.CancelFunc
	sseClients   map[chan []byte]struct{}
	activeSSE    int
	shuttingDown bool
	shutdownCh   chan struct{}
	shutdownOnce sync.Once
	exitTimer    *time.Timer
	noAutoExit   bool
	nativeMode   bool
}

// Options configures GUI runtime behavior.
type Options struct {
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
	app := &App{
		token:      hex.EncodeToString(buf),
		exePath:    exe,
		settings:   loadSettings(),
		ctrlClient: controller.New(),
		sseClients: make(map[chan []byte]struct{}),
		shutdownCh: make(chan struct{}),
		noAutoExit: opts.NoAutoExit,
	}
	app.ctrlClient.SetOnDisconnect(func(reason string) {
		app.mu.Lock()
		id := app.ctrlLastID
		host := app.ctrlLastHost
		if app.execCancel != nil {
			app.execCancel()
			app.execCancel = nil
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

// Run starts the loopback HTTP server, launches the app window, starts the agent, and blocks until shutdown.
func (a *App) Run(ctx context.Context, opts Options) error {
	addr := opts.ListenAddr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	httpSrv := &http.Server{
		Handler:           a.handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = httpSrv.Serve(ln)
	}()

	url := fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), a.token)
	fmt.Printf("AgentRelay UI: %s\n", url)

	// Start target agent immediately if a relay server URL is configured.
	if strings.TrimSpace(a.settings.Server) != "" {
		if err := a.startAgent(); err != nil {
			fmt.Fprintf(os.Stderr, "start agent warning: %v\n", err)
		}
	}

	// Ensure OS signals trigger clean shutdown even when WebView2 owns the main thread.
	go func() {
		select {
		case <-ctx.Done():
			a.requestShutdown()
		case <-a.shutdownCh:
		}
	}()

	if !opts.NoOpen {
		a.mu.Lock()
		a.nativeMode = true
		a.mu.Unlock()
		usedNative := runNativeWindow(url, a.shutdownCh, a.requestShutdown)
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

	a.stopAgent()
	a.ctrlClient.Close()
	shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shCtx)
	return nil
}

func (a *App) requestShutdown() {
	a.shutdownOnce.Do(func() {
		a.mu.Lock()
		a.shuttingDown = true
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
	ag, err := agent.New(agent.Config{
		ServerURL:      s.Server,
		ServerKey:      s.ServerKey,
		StaticCode:     s.StaticCode,
		RootDir:        s.RootDir,
		ReadOnly:       s.ReadOnly,
		RequireConfirm: s.RequireConfirm,
		Shell:          s.Shell,
		InsecureTLS:    s.InsecureTLS,
		NoInteractive:  true,
	})
	if err != nil {
		return err
	}
	ag.SetOutput(io.Discard)
	ag.SetOnChange(func() {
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
	a.broadcastState()
}

func (a *App) restartAgent() error {
	a.stopAgent()
	time.Sleep(120 * time.Millisecond)
	return a.startAgent()
}

func (a *App) buildState() map[string]any {
	a.mu.Lock()
	s := a.settings
	ag := a.agentClient
	running := a.agentRunning
	a.mu.Unlock()

	var snap agent.Snapshot
	if ag != nil {
		snap = ag.Snapshot()
	} else {
		snap = agent.Snapshot{
			ServerURL: s.Server,
			ReadOnly:  s.ReadOnly,
			RootDir:   s.RootDir,
			Shell:     s.Shell,
			Logs:      []agent.LogEntry{},
		}
	}

	mcpArgs := []string{"mcp", "--server", s.Server}
	if s.InsecureTLS {
		mcpArgs = append(mcpArgs, "--insecure")
	}
	if s.ServerKey != "" {
		mcpArgs = append(mcpArgs, "--server-key", s.ServerKey)
	}
	mcpObj := map[string]any{
		"mcpServers": map[string]any{
			"agentrelay": map[string]any{
				"command": a.exePath,
				"args":    mcpArgs,
			},
		},
	}
	mcpJSON, _ := json.MarshalIndent(mcpObj, "", "  ")

	var ctrlInfo map[string]any
	a.mu.Lock()
	notice := a.ctrlNotice
	a.mu.Unlock()
	if a.ctrlClient.Connected() {
		ctrlInfo = map[string]any{
			"connected": true,
			"target":    a.ctrlClient.Target(),
		}
	} else {
		ctrlInfo = map[string]any{
			"connected": false,
		}
		if notice != nil {
			ctrlInfo["notice"] = notice
		}
	}

	return map[string]any{
		"agent_running": running,
		"agent":         snap,
		"settings":      s,
		"controller":    ctrlInfo,
		"exe_path":      a.exePath,
		"mcp_config":    string(mcpJSON),
	}
}

func (a *App) broadcastState() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.broadcastStateLocked()
}

func (a *App) broadcastStateLocked() {
	if len(a.sseClients) == 0 {
		return
	}
	// Snapshot outside lock would be cleaner; marshal minimal trigger + fetch full asynchronously via goroutine.
	go func() {
		payload, err := json.Marshal(a.buildState())
		if err != nil {
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		for ch := range a.sseClients {
			select {
			case ch <- payload:
			default:
			}
		}
	}()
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

	mux.HandleFunc("/api/state", api(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/events", api(a.handleSSE))

	mux.HandleFunc("/api/agent/start", api(func(w http.ResponseWriter, r *http.Request) {
		if err := a.startAgent(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/agent/stop", api(func(w http.ResponseWriter, r *http.Request) {
		a.stopAgent()
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/agent/refresh", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		ag := a.agentClient
		a.mu.Unlock()
		if ag != nil {
			ag.RefreshCode()
		}
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/agent/kick", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		ag := a.agentClient
		a.mu.Unlock()
		if ag != nil {
			ag.Kick()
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

	mux.HandleFunc("/api/agent/settings", api(func(w http.ResponseWriter, r *http.Request) {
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
		if err := saveSettings(s); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		a.mu.Lock()
		a.settings = s
		a.mu.Unlock()
		if err := a.restartAgent(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, a.buildState())
	}))

	mux.HandleFunc("/api/ctrl/connect", api(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID       string `json:"id"`
			Code     string `json:"code"`
			Server   string `json:"server"`
			Insecure *bool  `json:"insecure_tls,omitempty"`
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
		insecure := s.InsecureTLS
		if body.Insecure != nil {
			insecure = *body.Insecure
		}
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		target, err := a.ctrlClient.Connect(ctx, controller.Profile{
			Server:      srv,
			ServerKey:   s.ServerKey,
			InsecureTLS: insecure,
			DeviceID:    body.ID,
			AccessCode:  body.Code,
		})
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		a.mu.Lock()
		a.ctrlNotice = nil
		a.ctrlLastID = target.DeviceID
		a.ctrlLastHost = target.Hostname
		a.mu.Unlock()
		infoCtx, icancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer icancel()
		info, _ := a.ctrlClient.SysInfo(infoCtx)
		a.broadcastState()
		writeJSON(w, http.StatusOK, map[string]any{
			"target":   target,
			"sys_info": info,
		})
	}))

	mux.HandleFunc("/api/ctrl/disconnect", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.ctrlNotice = nil
		if a.execCancel != nil {
			a.execCancel()
			a.execCancel = nil
		}
		a.mu.Unlock()
		a.ctrlClient.Close()
		a.broadcastState()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	mux.HandleFunc("/api/ctrl/notice/clear", api(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.ctrlNotice = nil
		a.mu.Unlock()
		a.broadcastState()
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
		healthURL := relayHealthURL(raw)
		tr := &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: s.InsecureTLS},
		}
		client := &http.Client{Transport: tr, Timeout: 6 * time.Second}
		start := time.Now()
		resp, err := client.Get(healthURL)
		ms := time.Since(start).Milliseconds()
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error(), "latency_ms": ms})
			return
		}
		defer resp.Body.Close()
		var body map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&body)
		out := map[string]any{
			"ok":         resp.StatusCode == http.StatusOK,
			"status":     resp.StatusCode,
			"latency_ms": ms,
			"url":        healthURL,
		}
		if v, ok := body["online_devices"]; ok {
			out["online_devices"] = v
		}
		if resp.StatusCode != http.StatusOK {
			out["error"] = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		writeJSON(w, http.StatusOK, out)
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
		req.MkdirParents = true
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		resp, err := a.ctrlClient.WriteFile(ctx, req)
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
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		resp, err := a.ctrlClient.Delete(ctx, body.Path, body.Recursive)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ctrl/upload", api(func(w http.ResponseWriter, r *http.Request) {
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
		if remotePath == "" {
			if remoteDir != "" {
				sep := "\\"
				if strings.Contains(remoteDir, "/") && !strings.Contains(remoteDir, "\\") {
					sep = "/"
				}
				remotePath = strings.TrimRight(remoteDir, "\\/") + sep + header.Filename
			} else {
				remotePath = header.Filename
			}
		}

		tmp, err := os.CreateTemp("", "agentrelay-ui-up-*")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		tmpPath := tmp.Name()
		defer os.Remove(tmpPath)
		if _, err := io.Copy(tmp, file); err != nil {
			_ = tmp.Close()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		_ = tmp.Close()

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		resp, err := a.ctrlClient.UploadFile(ctx, tmpPath, remotePath)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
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

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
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

	ch := make(chan []byte, 8)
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

	if initData, err := json.Marshal(a.buildState()); err == nil {
		fmt.Fprintf(w, "data: %s\n\n", initData)
		flusher.Flush()
	}

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case data := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func relayHealthURL(raw string) string {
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
	if !strings.HasSuffix(u, "/healthz") {
		u += "/healthz"
	}
	return u
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
