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

	"agentrelay/internal/agent"
	"agentrelay/internal/mobilebridge"
	"agentrelay/internal/netutil"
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
	deviceID := flag.String("id", "", "optional preferred 9-digit device ID")
	staticCode := flag.String("code", "", "optional fixed access code (random if empty)")
	rootDir := flag.String("root", "", "file root (disables command execution)")
	readOnly := flag.Bool("readonly", false, "disable exec/write/upload/delete/mkdir")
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
	if *secretInput {
		var input fileConfig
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
		if json.Unmarshal(line, &input) != nil {
			os.Exit(2)
		}
		*serverKey, *staticCode = input.ServerKey, input.StaticCode
	}

	var fc fileConfig
	if !*noConfig {
		fc = loadFileConfig(*cfgPath)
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
	*filesOnly = *filesOnly || fc.FilesOnly
	*allowDesktop = *allowDesktop || fc.AllowDesktop
	if *rootDir == "" {
		*rootDir = fc.RootDir
	}
	if !*readOnly {
		*readOnly = fc.ReadOnly
	}
	if !*confirm {
		*confirm = fc.RequireConfirm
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
	client, err := agent.New(agent.Config{
		ServerURL:      *server,
		ServerKey:      *serverKey,
		DeviceID:       *deviceID,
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
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "init agent failed: %v\n", err)
		os.Exit(1)
	}

	if *machine {
		client.SetOutput(io.Discard)
		var mu sync.Mutex
		var last uint64
		enc := json.NewEncoder(os.Stdout)
		client.SetOnChange(func() {
			mu.Lock()
			defer mu.Unlock()
			snap := client.Snapshot()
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

func loadFileConfig(path string) fileConfig {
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
			continue
		}
		var fc fileConfig
		if json.Unmarshal(data, &fc) == nil {
			return fc
		}
	}
	return fileConfig{}
}
