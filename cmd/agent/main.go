package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"agentrelay/internal/agent"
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
	InsecureTLS    bool   `json:"insecure_tls,omitempty"`
	LogFile        string `json:"log_file,omitempty"`
	ProxyMode      string `json:"proxy_mode,omitempty"`
	ProxyURL       string `json:"proxy_url,omitempty"`
	LocalAddr      string `json:"local_addr,omitempty"`
}

func main() {
	server := flag.String("server", "", "relay server URL (e.g. wss://relay.example.com:9443)")
	serverKey := flag.String("server-key", os.Getenv("AGENTRELAY_SERVER_KEY"), "optional relay shared key")
	deviceID := flag.String("id", "", "optional preferred 9-digit device ID")
	staticCode := flag.String("code", "", "optional fixed access code (random if empty)")
	rootDir := flag.String("root", "", "optional sandbox root directory")
	readOnly := flag.Bool("readonly", false, "disable exec/write/upload/delete/mkdir")
	confirm := flag.Bool("confirm", false, "require y/n approval on target before pairing")
	shell := flag.String("shell", "auto", "default shell: auto, pwsh, powershell, cmd, bash, sh")
	insecure := flag.Bool("insecure", false, "skip TLS certificate verification (for self-signed certs)")
	noInteractive := flag.Bool("no-interactive", false, "disable stdin shortcuts")
	logFile := flag.String("log-file", "", "optional path to persist target audit logs")
	proxyFlag := flag.String("proxy", "", "outbound proxy: 'direct', 'http://host:port', or 'socks5://host:port'")
	localAddr := flag.String("local-addr", "", "optional local outbound bind IP or ip:port")
	cfgPath := flag.String("config", "", "path to agent.json (defaults to ./agent.json next to exe)")
	flag.Parse()

	fc := loadFileConfig(*cfgPath)
	if *server == "" {
		*server = fc.Server
	}
	if *serverKey == "" {
		*serverKey = fc.ServerKey
	}
	if *deviceID == "" {
		*deviceID = fc.DeviceID
	}
	if *staticCode == "" {
		*staticCode = fc.StaticCode
	}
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
	if !*insecure {
		*insecure = fc.InsecureTLS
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

	client, err := agent.New(agent.Config{
		ServerURL:      *server,
		ServerKey:      *serverKey,
		DeviceID:       *deviceID,
		StaticCode:     *staticCode,
		RootDir:        *rootDir,
		ReadOnly:       *readOnly,
		RequireConfirm: *confirm,
		Shell:          *shell,
		InsecureTLS:    *insecure,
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
