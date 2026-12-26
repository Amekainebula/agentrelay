package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/mobilebridge"
	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
)

type fileConfig struct {
	Server         string `json:"server"`
	ServerKey      string `json:"server_key,omitempty"`
	DeviceID       string `json:"device_id,omitempty"`
	StaticCode     string `json:"static_code,omitempty"`
	RootDir        string `json:"root_dir,omitempty"`
	ReadOnly       bool   `json:"read_only,omitempty"`
	RequireConfirm bool   `json:"require_confirm,omitempty"`
	Shell          string `json:"shell,omitempty"`
	TLSPin         string `json:"tls_pin,omitempty"`
	AllowExec      bool   `json:"allow_exec,omitempty"`
	Unattended     bool   `json:"unattended,omitempty"`
	FilesOnly      bool   `json:"files_only,omitempty"`
	AllowDesktop   bool   `json:"allow_desktop,omitempty"`
	LogFile        string `json:"log_file,omitempty"`
	ProxyMode      string `json:"proxy_mode,omitempty"`
	ProxyURL       string `json:"proxy_url,omitempty"`
	LocalAddr      string `json:"local_addr,omitempty"`
}

func main() {
	server := flag.String("server", "", "relay server URL (e.g. wss://relay.example.com:9443)")
	serverKey := flag.String("server-key", "", "optional relay shared key")
	instanceID := flag.String("host-instance-id", "", "non-secret installation ID for device history")
	deviceID := flag.String("id", "", "optional preferred 9-digit device ID")
	staticCode := flag.String("code", "", "optional fixed access code (random if empty)")
	rootDir := flag.String("root", "", "file root (disables command execution)")
	readOnly := flag.Bool("readonly", false, "disable exec/write/upload/delete/mkdir")
	allowExec := flag.Bool("allow-exec", false, "explicitly allow shell commands")
	unattended := flag.Bool("unattended", false, "explicitly allow unattended pairing")
	confirm := flag.Bool("confirm", false, "require y/n approval on target before pairing")
	shell := flag.String("shell", "auto", "default shell: auto, pwsh, powershell, cmd, bash, sh")
	pin := flag.String("tls-pin", "", "trusted SHA-256 certificate fingerprint")
	filesOnly := flag.Bool("files-only", false, "allow file management but disable commands")
	allowDesktop := flag.Bool("allow-desktop", false, "allow remote screen capture and mouse/keyboard control")
	ping := flag.Bool("ping", false, "test relay health and exit")
	noInteractive := flag.Bool("no-interactive", false, "disable stdin shortcuts")
	logFile := flag.String("log-file", "", "optional path to persist target audit logs")
	proxyFlag := flag.String("proxy", "", "outbound proxy: 'direct', 'http://host:port', or 'socks5://host:port'")
	localAddr := flag.String("local-addr", "", "optional local outbound bind IP or ip:port")
	noConfig := flag.Bool("no-config", false, "ignore automatic configuration files")
	cfgPath := flag.String("config", "", "path to agent.json (defaults to ./agent.json next to exe)")
	machine := flag.Bool("status-json", false, "emit structured agent state to stdout")
	secretInput := flag.Bool("credentials-stdin", false, "read first JSON line from stdin for credentials")
	trustedFile := flag.String("trusted-file", "", "optional JSON file path to persist host device whitelist")
	trustedStdio := flag.Bool("trusted-stdio", false, "read initial trusted peers from -credentials-stdin and emit trusted_peers_sync events on stdout")
	ctrlBridge := flag.Bool("ctrl-bridge", false, "run loopback HTTP/WS remote controller bridge (for Android WebView)")
	flag.Parse()
	if *ctrlBridge {
		var cfg mobilebridge.Config
		if *secretInput {
			var line []byte
			for len(line) < 65536 {
				var b [1]byte
				if _, err := io.ReadFull(os.Stdin, b[:]); err != nil {
					os.Exit(2)
				}
				if b[0] == '\n' {
					break
				}
				line = append(line, b[0])
			}
			_ = json.Unmarshal(line, &cfg)
		}
		if cfg.DefaultServer == "" {
			cfg.DefaultServer = *server
		}
		b := mobilebridge.New(cfg)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := b.Run(ctx, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "ctrl-bridge error: %v\n", err)
			os.Exit(1)
		}
		return
	}
	var stdinTrustedPeers []protocol.TrustedPeer
	if *secretInput {
		var input struct {
			fileConfig
			TrustedPeers []protocol.TrustedPeer `json:"trusted_peers,omitempty"`
		}
		var line []byte
		for len(line) < 2<<20 {
			var b [1]byte
			if _, err := io.ReadFull(os.Stdin, b[:]); err != nil {
				os.Exit(2)
			}
			if b[0] == '\n' {
				break
			}
			line = append(line, b[0])
		}
		if json.Unmarshal(line, &input) != nil {
			os.Exit(2)
		}
		*serverKey, *staticCode = input.ServerKey, input.StaticCode
		stdinTrustedPeers = input.TrustedPeers
	}

	var fc fileConfig
	if !*noConfig {
		var err error
		fc, err = loadFileConfig(*cfgPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "配置加载失败，请检查路径、读取权限及 JSON 格式:", err)
			os.Exit(2)
		}
	}
	if *server == "" {
		*server = fc.Server
	}
	if netutil.SameRelay(*server, fc.Server) {
		if *serverKey == "" {
			*serverKey = fc.ServerKey
		}
		if *pin == "" {
			*pin = fc.TLSPin
		}
		if *deviceID == "" {
			*deviceID = fc.DeviceID
		}
		if *staticCode == "" {
			*staticCode = fc.StaticCode
		}
	}
	if *serverKey == "" {
		*serverKey = netutil.EnvServerKey(*server)
	}
	*filesOnly, *confirm = safeDefaults(fc, *filesOnly, *confirm, *allowExec, *unattended)
	*allowDesktop = *allowDesktop || fc.AllowDesktop
	if *rootDir == "" {
		*rootDir = fc.RootDir
	}
	if !*readOnly {
		*readOnly = fc.ReadOnly
	}
	if *noInteractive && *confirm && !*ping {
		fmt.Fprintln(os.Stderr, "-no-interactive 无法响应本机确认。如确需无人值守，请显式使用 -unattended 并检查确认设置")
		os.Exit(2)
	}
	if *shell == "auto" && fc.Shell != "" {
		*shell = fc.Shell
	}

	if *logFile == "" {
		*logFile = fc.LogFile
	}
	proxyMode := fc.ProxyMode
	proxyURL := fc.ProxyURL
	if p := strings.TrimSpace(*proxyFlag); p != "" {
		if strings.EqualFold(p, "direct") {
			proxyMode = "direct"
			proxyURL = ""
		} else {
			proxyMode = "custom"
			proxyURL = p
		}
	}
	if *localAddr == "" {
		*localAddr = fc.LocalAddr
	}

	if strings.TrimSpace(*server) == "" {
		if *noInteractive {
			fmt.Fprintln(os.Stderr, "error: -server is required")
			os.Exit(1)
		}
		fmt.Print("请输入中继服务器地址 (例如 wss://relay.example.com:9443): ")
		sc := bufio.NewScanner(os.Stdin)
		if sc.Scan() {
			*server = strings.TrimSpace(sc.Text())
		}
		if *server == "" {
			fmt.Fprintln(os.Stderr, "error: server URL cannot be empty")
			os.Exit(1)
		}
	}

	if *ping {
		result := netutil.PingRelay(*server, *pin, netutil.OutboundOptions{ProxyMode: proxyMode, ProxyURL: proxyURL, LocalAddr: *localAddr})
		_ = json.NewEncoder(os.Stdout).Encode(result)
		return
	}
	var (
		trust       *trustSync
		outMu       sync.Mutex
		enc         *json.Encoder
		trustedList []protocol.TrustedPeer
		protPaths   []string
	)
	if *machine {
		enc = json.NewEncoder(os.Stdout)
	}
	tf := strings.TrimSpace(*trustedFile)
	if tf != "" {
		protPaths = append(protPaths, filepath.Dir(tf))
	}
	var onResult func(uint64, bool, string)
	if *trustedStdio {
		if enc == nil || !*secretInput {
			fmt.Fprintln(os.Stderr, "-trusted-stdio requires -status-json and -credentials-stdin")
			os.Exit(2)
		}
		trust = &trustSync{emit: func(event any) error {
			outMu.Lock()
			defer outMu.Unlock()
			return enc.Encode(event)
		}, timeout: 5 * time.Second}
		onResult = trust.result
		trustedList = stdinTrustedPeers
	} else if tf != "" {
		trustedList = loadTrustedPeersFile(tf)
	}

	var client *agent.Client
	var err error
	client, err = agent.New(agent.Config{
		ServerURL: *server,
		ServerKey: *serverKey,
		DeviceID:  *deviceID, HostInstanceID: *instanceID,
		StaticCode:     *staticCode,
		RootDir:        *rootDir,
		ReadOnly:       *readOnly,
		RequireConfirm: *confirm,
		Shell:          *shell,
		TLSPin:         *pin,
		FilesOnly:      *filesOnly,
		AllowDesktop:   *allowDesktop,
		NoInteractive:  *noInteractive,
		LogFile:        *logFile,
		ProxyMode:      proxyMode,
		ProxyURL:       proxyURL,
		LocalAddr:      *localAddr,
		TrustedPeers:   trustedList,
		ProtectedPaths: protPaths,
		OnTrustResult:  onResult,
		SaveTrustedPeers: func(list []protocol.TrustedPeer) error {
			if trust != nil {
				if err := trust.save(list); err != nil {
					// No further sessions may run on uncertain permissions.
					client.Stop()
					return fmt.Errorf("白名单保存未确认，已停止被控。请核对名单并重试：%w", err)
				}
				return nil
			}
			if tf != "" {
				return saveTrustedPeersFile(tf, list)
			}
			return nil
		},
		OnBindOffer: func(offer agent.BindOffer) {
			if enc == nil {
				return
			}
			outMu.Lock()
			_ = enc.Encode(map[string]any{"event": "bind_offer", "offer": offer})
			outMu.Unlock()
		},
		OnCmdError: func(msg string) {
			if enc == nil {
				return
			}
			outMu.Lock()
			_ = enc.Encode(map[string]any{"event": "cmd_error", "error": msg})
			outMu.Unlock()
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "init agent failed: %v\n", err)
		os.Exit(1)
	}

	if *machine {
		client.SetOutput(io.Discard)
		var last uint64
		var snapshotMu sync.Mutex
		client.SetOnChange(func() {
			snapshotMu.Lock()
			defer snapshotMu.Unlock()
			snap := client.Snapshot()
			outMu.Lock()
			defer outMu.Unlock()
			logs := snap.Logs
			snap.Logs = nil
			for _, entry := range logs {
				if entry.Seq > last {
					snap.Logs = append(snap.Logs, entry)
					last = entry.Seq
				}
			}
			_ = enc.Encode(snap)
		})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := client.Run(ctx); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "agent exited with error: %v\n", err)
		os.Exit(1)
	}
}

func safeDefaults(fc fileConfig, filesOnly, confirm, allowExec, unattended bool) (bool, bool) {
	return filesOnly || fc.FilesOnly || !(allowExec || fc.AllowExec), confirm || fc.RequireConfirm || !(unattended || fc.Unattended)
}

func loadFileConfig(path string) (fileConfig, error) {
	candidates := []string{}
	if path != "" {
		candidates = append(candidates, path)
	} else {
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), "agent.json"))
		}
		candidates = append(candidates, "agent.json")
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			if path == "" && os.IsNotExist(err) {
				continue
			}
			return fileConfig{}, err
		}
		var fc *fileConfig
		if err := json.Unmarshal(data, &fc); err != nil {
			return fileConfig{}, fmt.Errorf("%s: %w", p, err)
		}
		if fc == nil {
			return fileConfig{}, fmt.Errorf("%s: 配置必须为 JSON 对象", p)
		}
		return *fc, nil
	}
	return fileConfig{}, nil
}

func loadTrustedPeersFile(path string) []protocol.TrustedPeer {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list []protocol.TrustedPeer
	if err := json.Unmarshal(data, &list); err != nil {
		return nil
	}
	out := make([]protocol.TrustedPeer, 0, len(list))
	for _, p := range list {
		pub := strings.ToLower(strings.TrimSpace(p.PubKeyHex))
		if kid, err := protocol.KeyIDFromPubKeyHex(pub); err == nil {
			p.KeyID = kid
			p.PubKeyHex = pub
			p.Permissions = protocol.NormalizePermissions(p.Permissions)
			out = append(out, p)
		}
	}
	return out
}

func saveTrustedPeersFile(path string, list []protocol.TrustedPeer) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".trusted-peers-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// Parent dir is app-private (0700); 0644 keeps file readable by app UID even if written under root mode.
	_ = os.Chmod(f.Name(), 0o644)
	return os.Rename(f.Name(), path)
}
