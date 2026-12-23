package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/gui"
	"agentrelay/internal/protocol"
)

func main() {
	// No arguments (e.g. double-click AgentRelay.exe) -> launch GUI mode!
	if len(os.Args) < 2 {
		runGUI(nil)
		return
	}

	sub := os.Args[1]
	args := os.Args[2:]

	switch sub {
	case "gui":
		runGUI(args)
	case "agent":
		runHeadlessAgent(args)
	case "login":
		cmdLogin(args)
	case "logout":
		if err := controller.ClearProfile(); err != nil {
			fatalf("%v", err)
		}
		fmt.Println("已清除本地配对信息。")
	case "info":
		cmdInfo(args)
	case "exec":
		cmdExec(args)
	case "ls":
		cmdLS(args)
	case "stat":
		cmdStat(args)
	case "cat":
		cmdCat(args)
	case "write":
		cmdWrite(args)
	case "mkdir":
		cmdMkdir(args)
	case "rm":
		cmdRM(args)
	case "push":
		cmdPush(args)
	case "pull":
		cmdPull(args)
	case "mcp":
		cmdMCP(args)
	case "-h", "--help", "help":
		printUsage()
	default:
		// Ignore Windows explorer/launch flags if accidentally passed, else show help.
		if strings.HasPrefix(sub, "-") {
			runGUI(os.Args[1:])
			return
		}
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n\n", sub)
		printUsage()
		os.Exit(1)
	}
}

func runGUI(args []string) {
	fs := flag.NewFlagSet("gui", flag.ExitOnError)
	noOpen := fs.Bool("no-open", false, "do not auto-open app window")
	noAutoExit := fs.Bool("no-auto-exit", false, "keep running when window closes")
	addr := fs.String("listen", "127.0.0.1:0", "local UI listen address")
	_ = fs.Parse(args)

	opts := gui.Options{
		NoOpen:     *noOpen,
		NoAutoExit: *noAutoExit,
		ListenAddr: *addr,
	}
	app := gui.New(opts)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, opts); err != nil && ctx.Err() == nil {
		fatalf("%v", err)
	}
}

func runHeadlessAgent(args []string) {
	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	server := fs.String("server", gui.DefaultServerURL, "relay server URL")
	serverKey := fs.String("server-key", os.Getenv("AGENTRELAY_SERVER_KEY"), "optional relay shared key")
	deviceID := fs.String("id", "", "optional preferred 9-digit device ID")
	staticCode := fs.String("code", "", "optional fixed access code")
	rootDir := fs.String("root", "", "optional sandbox root directory")
	readOnly := fs.Bool("readonly", false, "read-only mode")
	confirm := fs.Bool("confirm", false, "require confirmation on target")
	shell := fs.String("shell", "auto", "default shell")
	insecure := fs.Bool("insecure", strings.EqualFold(gui.DefaultInsecureTLS, "true"), "skip TLS verification")
	_ = fs.Parse(args)

	ag, err := agent.New(agent.Config{
		ServerURL:      *server,
		ServerKey:      *serverKey,
		DeviceID:       *deviceID,
		StaticCode:     *staticCode,
		RootDir:        *rootDir,
		ReadOnly:       *readOnly,
		RequireConfirm: *confirm,
		Shell:          *shell,
		InsecureTLS:    *insecure,
		NoInteractive:  false,
	})
	if err != nil {
		fatalf("%v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := ag.Run(ctx); err != nil && ctx.Err() == nil {
		fatalf("%v", err)
	}
}

func addConnFlags(fs *flag.FlagSet) *controller.Profile {
	var p controller.Profile
	fs.StringVar(&p.Server, "server", gui.DefaultServerURL, "relay server URL")
	fs.StringVar(&p.DeviceID, "id", "", "target pairing ID")
	fs.StringVar(&p.AccessCode, "code", "", "target access code")
	fs.StringVar(&p.ServerKey, "server-key", os.Getenv("AGENTRELAY_SERVER_KEY"), "optional relay shared key")
	fs.BoolVar(&p.InsecureTLS, "insecure", strings.EqualFold(gui.DefaultInsecureTLS, "true"), "skip TLS verification")
	return &p
}

func mergeProfile(override *controller.Profile) controller.Profile {
	saved, _ := controller.LoadProfile()
	p := saved
	if p.Server == "" {
		p.Server = gui.DefaultServerURL
	}
	if override.Server != "" {
		p.Server = override.Server
	}
	if override.DeviceID != "" {
		p.DeviceID = override.DeviceID
	}
	if override.AccessCode != "" {
		p.AccessCode = override.AccessCode
	}
	if override.ServerKey != "" {
		p.ServerKey = override.ServerKey
	}
	if override.InsecureTLS {
		p.InsecureTLS = true
	}
	return p
}

func connectOnce(override *controller.Profile, timeout time.Duration) (*controller.Client, context.CancelFunc) {
	p := mergeProfile(override)
	c := controller.New()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	if _, err := c.Connect(ctx, p); err != nil {
		cancel()
		fatalf("连接失败: %v", err)
	}
	return c, cancel
}

func cmdLogin(args []string) {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	p := mergeProfile(ov)
	c := controller.New()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	target, err := c.Connect(ctx, p)
	if err != nil {
		fatalf("配对失败: %v", err)
	}
	defer c.Close()
	if err := controller.SaveProfile(p); err != nil {
		fatalf("保存配置失败: %v", err)
	}
	fmt.Printf("配对成功: %s (%s %s/%s)\n",
		protocol.FormatDeviceID(target.DeviceID), target.Hostname, target.OS, target.Arch)
}

func cmdInfo(args []string) {
	fs := flag.NewFlagSet("info", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	c, cancel := connectOnce(ov, 20*time.Second)
	defer cancel()
	defer c.Close()
	info, err := c.SysInfo(context.Background())
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(info)
}

func cmdExec(args []string) {
	fs := flag.NewFlagSet("exec", flag.ExitOnError)
	ov := addConnFlags(fs)
	cwd := fs.String("cwd", "", "remote working directory")
	shell := fs.String("shell", "", "shell override")
	timeout := fs.Int("timeout", protocol.DefaultExecTimeoutSec, "timeout seconds")
	_ = fs.Parse(args)
	cmdStr := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(cmdStr) == "" {
		fatalf("usage: AgentRelay exec [flags] <command>")
	}
	c, cancel := connectOnce(ov, time.Duration(*timeout+20)*time.Second)
	defer cancel()
	defer c.Close()
	ctx, ccancel := context.WithTimeout(context.Background(), time.Duration(*timeout+10)*time.Second)
	defer ccancel()
	resp, err := c.Exec(ctx, protocol.ExecReq{Command: cmdStr, Cwd: *cwd, Shell: *shell, TimeoutSec: *timeout})
	if err != nil {
		fatalf("%v", err)
	}
	if resp.Stdout != "" {
		fmt.Print(resp.Stdout)
		if !strings.HasSuffix(resp.Stdout, "\n") {
			fmt.Println()
		}
	}
	if resp.Stderr != "" {
		fmt.Fprint(os.Stderr, resp.Stderr)
		if !strings.HasSuffix(resp.Stderr, "\n") {
			fmt.Fprintln(os.Stderr)
		}
	}
	if resp.ExitCode != 0 {
		os.Exit(resp.ExitCode)
	}
}

func cmdLS(args []string) {
	fs := flag.NewFlagSet("ls", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	p := ""
	if fs.NArg() > 0 {
		p = fs.Arg(0)
	}
	c, cancel := connectOnce(ov, 20*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.ListDir(context.Background(), p)
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdStat(args []string) {
	fs := flag.NewFlagSet("stat", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatalf("usage: AgentRelay stat <remote_path>")
	}
	c, cancel := connectOnce(ov, 20*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.Stat(context.Background(), fs.Arg(0))
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdCat(args []string) {
	fs := flag.NewFlagSet("cat", flag.ExitOnError)
	ov := addConnFlags(fs)
	offset := fs.Int64("offset", 0, "byte offset")
	limit := fs.Int64("limit", protocol.DefaultReadLimitBytes, "max bytes")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatalf("usage: AgentRelay cat <remote_path>")
	}
	c, cancel := connectOnce(ov, 25*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.ReadFile(context.Background(), protocol.ReadFileReq{Path: fs.Arg(0), Offset: *offset, Limit: *limit})
	if err != nil {
		fatalf("%v", err)
	}
	fmt.Print(resp.Content)
}

func cmdWrite(args []string) {
	fs := flag.NewFlagSet("write", flag.ExitOnError)
	ov := addConnFlags(fs)
	content := fs.String("content", "", "text content")
	fromStdin := fs.Bool("stdin", false, "read from stdin")
	appendMode := fs.Bool("append", false, "append")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatalf("usage: AgentRelay write <remote_path>")
	}
	text := *content
	if *fromStdin {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fatalf("%v", err)
		}
		text = string(b)
	}
	c, cancel := connectOnce(ov, 25*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.WriteFile(context.Background(), protocol.WriteFileReq{Path: fs.Arg(0), Content: text, Append: *appendMode, MkdirParents: true})
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdMkdir(args []string) {
	fs := flag.NewFlagSet("mkdir", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatalf("usage: AgentRelay mkdir <remote_path>")
	}
	c, cancel := connectOnce(ov, 20*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.Mkdir(context.Background(), fs.Arg(0))
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdRM(args []string) {
	fs := flag.NewFlagSet("rm", flag.ExitOnError)
	ov := addConnFlags(fs)
	rec := fs.Bool("r", false, "recursive")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatalf("usage: AgentRelay rm [-r] <remote_path>")
	}
	c, cancel := connectOnce(ov, 20*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.Delete(context.Background(), fs.Arg(0), *rec)
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdPush(args []string) {
	fs := flag.NewFlagSet("push", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	if fs.NArg() < 2 {
		fatalf("usage: AgentRelay push <local_path> <remote_path>")
	}
	c, cancel := connectOnce(ov, 10*time.Minute)
	defer cancel()
	defer c.Close()
	resp, err := c.UploadFile(context.Background(), fs.Arg(0), fs.Arg(1))
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdPull(args []string) {
	fs := flag.NewFlagSet("pull", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	if fs.NArg() < 2 {
		fatalf("usage: AgentRelay pull <remote_path> <local_path>")
	}
	c, cancel := connectOnce(ov, 10*time.Minute)
	defer cancel()
	defer c.Close()
	resp, err := c.DownloadFile(context.Background(), fs.Arg(0), fs.Arg(1))
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdMCP(args []string) {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	srv := controller.NewMCPServer(mergeProfile(ov))
	if err := srv.Serve(context.Background()); err != nil {
		fatalf("mcp server error: %v", err)
	}
}

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func printUsage() {
	fmt.Print(`AgentRelay - 单文件远程配对控制工具 (GUI + CLI + MCP)

直接双击 AgentRelay.exe 打开图形界面（内置 AWS 中继，无需任何 json 配置文件）。

命令行子命令:
  AgentRelay.exe gui | agent | login | logout | info | exec | ls | stat | cat | write | mkdir | rm | push | pull | mcp
`)
}
