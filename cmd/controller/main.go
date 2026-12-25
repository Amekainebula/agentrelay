package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"agentrelay/internal/controller"
	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
	"agentrelay/internal/skill"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	sub := os.Args[1]
	args := os.Args[2:]

	switch sub {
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
	case "shell":
		cmdShell(args)
	case "screens":
		cmdScreens(args)
	case "screenshot":
		cmdScreenshot(args)
	case "mouse":
		cmdMouse(args)
	case "key":
		cmdKey(args)
	case "mcp":
		cmdMCP(args)
	case "skill":
		if err := skill.RunCLI(args, os.Stdout, os.Stderr); err != nil {
			fatalf("%v", err)
		}
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n\n", sub)
		printUsage()
		os.Exit(1)
	}
}

func addConnFlags(fs *flag.FlagSet) *controller.Profile {
	var p controller.Profile
	fs.StringVar(&p.Server, "server", "", "relay server URL")
	fs.StringVar(&p.DeviceID, "id", "", "target pairing ID")
	fs.StringVar(&p.AccessCode, "code", "", "target access code")
	fs.StringVar(&p.ServerKey, "server-key", "", "optional relay shared key")
	fs.StringVar(&p.TLSPin, "tls-pin", "", "trusted SHA-256 certificate fingerprint")
	return &p
}

func mergeProfile(override *controller.Profile) controller.Profile {
	saved, err := controller.LoadProfile()
	if err != nil {
		fatalf("无法读取登录配置，请检查系统凭据或使用 logout 清理本机配置: %v", err)
	}
	p := controller.MergeProfile(saved, *override, "")
	if p.ServerKey == "" {
		p.ServerKey = netutil.EnvServerKey(p.Server)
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
	fmt.Printf("配对成功并已保存配置: %s (%s %s/%s)\n",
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
	shell := fs.String("shell", "", "shell override (pwsh/powershell/cmd/bash/sh)")
	timeout := fs.Int("timeout", protocol.DefaultExecTimeoutSec, "timeout seconds")
	jsonOut := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)

	cmdStr := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(cmdStr) == "" {
		fatalf("usage: agentrelay exec [flags] <command>")
	}
	c, cancel := connectOnce(ov, time.Duration(*timeout+20)*time.Second)
	defer cancel()
	defer c.Close()

	ctx, ccancel := context.WithTimeout(context.Background(), time.Duration(*timeout+10)*time.Second)
	defer ccancel()
	resp, err := c.Exec(ctx, protocol.ExecReq{
		Command:    cmdStr,
		Cwd:        *cwd,
		Shell:      *shell,
		TimeoutSec: *timeout,
	})
	if err != nil {
		fatalf("%v", err)
	}
	if *jsonOut {
		printJSON(resp)
		return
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
	if resp.TimedOut {
		fmt.Fprintln(os.Stderr, "[timed out]")
	}
	if resp.ExitCode != 0 {
		os.Exit(resp.ExitCode)
	}
}

func cmdLS(args []string) {
	fs := flag.NewFlagSet("ls", flag.ExitOnError)
	ov := addConnFlags(fs)
	jsonOut := fs.Bool("json", false, "output JSON")
	_ = fs.Parse(args)
	path := ""
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	c, cancel := connectOnce(ov, 20*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.ListDir(context.Background(), path)
	if err != nil {
		fatalf("%v", err)
	}
	if *jsonOut {
		printJSON(resp)
		return
	}
	fmt.Println(resp.Path)
	for _, e := range resp.Entries {
		kind := "F"
		if e.IsDir {
			kind = "D"
		}
		fmt.Printf("[%s] %10d  %s  %s\n", kind, e.Size, e.ModTime, e.Name)
	}
}

func cmdStat(args []string) {
	fs := flag.NewFlagSet("stat", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatalf("usage: agentrelay stat [flags] <remote_path>")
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
		fatalf("usage: agentrelay cat [flags] <remote_path>")
	}
	c, cancel := connectOnce(ov, 25*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.ReadFile(context.Background(), protocol.ReadFileReq{
		Path:   fs.Arg(0),
		Offset: *offset,
		Limit:  *limit,
	})
	if err != nil {
		fatalf("%v", err)
	}
	fmt.Print(resp.Content)
	if resp.Content != "" && !strings.HasSuffix(resp.Content, "\n") {
		fmt.Println()
	}
}

func cmdWrite(args []string) {
	fs := flag.NewFlagSet("write", flag.ExitOnError)
	ov := addConnFlags(fs)
	req, err := controller.ParseWrite(fs, args, os.Stdin)
	if err != nil {
		fatalf("%v", err)
	}
	c, cancel := connectOnce(ov, 25*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.WriteFile(context.Background(), req)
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
		fatalf("usage: agentrelay mkdir [flags] <remote_path>")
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
	recursive := fs.Bool("r", false, "recursive delete")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		fatalf("usage: agentrelay rm [-r] [flags] <remote_path>")
	}
	c, cancel := connectOnce(ov, 20*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.Delete(context.Background(), fs.Arg(0), *recursive)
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
		fatalf("usage: agentrelay push [flags] <local_path> <remote_path>")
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
		fatalf("usage: agentrelay pull [flags] <remote_path> <local_path>")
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

func cmdShell(args []string) {
	fs := flag.NewFlagSet("shell", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	c, cancel := connectOnce(ov, 40*time.Second)
	defer cancel()
	defer c.Close()

	info, err := c.SysInfo(context.Background())
	if err != nil {
		fatalf("%v", err)
	}
	fmt.Printf("已连接 %s (%s %s/%s, shell=%s, cwd=%s)\n输入 exit 退出。\n",
		protocol.FormatDeviceID(c.Target().DeviceID), info.Hostname, info.OS, info.Arch, info.Shell, info.Cwd)

	sc := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("remote> ")
		if !sc.Scan() {
			return
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" {
			return
		}
		resp, err := c.Exec(context.Background(), protocol.ExecReq{Command: line})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			continue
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
			fmt.Fprintf(os.Stderr, "[exit=%d]\n", resp.ExitCode)
		}
	}
}

func cmdScreens(args []string) {
	fs := flag.NewFlagSet("screens", flag.ExitOnError)
	ov := addConnFlags(fs)
	_ = fs.Parse(args)
	c, cancel := connectOnce(ov, 15*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.ListScreens(context.Background())
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdScreenshot(args []string) {
	fs := flag.NewFlagSet("screenshot", flag.ExitOnError)
	ov := addConnFlags(fs)
	display := fs.Int("display", 0, "display index (0 = primary, -1 = all)")
	maxW := fs.Int("max-width", 1280, "max width in pixels")
	format := fs.String("format", "jpeg", "jpeg or png")
	quality := fs.Int("quality", 80, "JPEG quality 30..95")
	outFile := fs.String("out", "screenshot.jpg", "output image file path")
	drawCursor := fs.Bool("cursor", true, "draw cursor marker")
	_ = fs.Parse(args)
	c, cancel := connectOnce(ov, 25*time.Second)
	defer cancel()
	defer c.Close()
	dc := *drawCursor
	resp, data, err := c.CaptureScreen(context.Background(), protocol.ScreenCaptureReq{
		DisplayID:  *display,
		MaxWidth:   *maxW,
		Format:     *format,
		Quality:    *quality,
		DrawCursor: &dc,
	})
	if err != nil {
		fatalf("%v", err)
	}
	if err := os.WriteFile(*outFile, data, 0o644); err != nil {
		fatalf("write %s: %v", *outFile, err)
	}
	printJSON(resp)
}

func cmdMouse(args []string) {
	fs := flag.NewFlagSet("mouse", flag.ExitOnError)
	ov := addConnFlags(fs)
	op := fs.String("op", "click", "move | click | down | up | drag | scroll")
	x := fs.Int("x", 0, "x coordinate")
	y := fs.Int("y", 0, "y coordinate")
	toX := fs.Int("to-x", 0, "drag destination x")
	toY := fs.Int("to-y", 0, "drag destination y")
	btn := fs.String("button", "left", "left | right | middle")
	clicks := fs.Int("clicks", 1, "click count 1..3")
	dx := fs.Int("dx", 0, "horizontal scroll delta")
	dy := fs.Int("dy", 0, "vertical scroll delta")
	space := fs.String("space", "screen", "image | normalized | screen")
	refW := fs.Int("ref-w", 0, "reference image width")
	refH := fs.Int("ref-h", 0, "reference image height")
	_ = fs.Parse(args)
	hasX, hasY := false, false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "x" {
			hasX = true
		} else if f.Name == "y" {
			hasY = true
		}
	})
	c, cancel := connectOnce(ov, 15*time.Second)
	defer cancel()
	defer c.Close()
	req := protocol.MouseInputReq{
		Op:         *op,
		ToX:        *toX,
		ToY:        *toY,
		Button:     *btn,
		Clicks:     *clicks,
		DeltaX:     *dx,
		DeltaY:     *dy,
		CoordSpace: *space,
		RefWidth:   *refW,
		RefHeight:  *refH,
	}
	if hasX {
		px := *x
		req.X = &px
	}
	if hasY {
		py := *y
		req.Y = &py
	}
	resp, err := c.MouseInput(context.Background(), req)
	if err != nil {
		fatalf("%v", err)
	}
	printJSON(resp)
}

func cmdKey(args []string) {
	fs := flag.NewFlagSet("key", flag.ExitOnError)
	ov := addConnFlags(fs)
	op := fs.String("op", "", "type | press | down | up")
	text := fs.String("text", "", "text to type")
	key := fs.String("key", "", "key or shortcut combo (e.g. enter, ctrl+c)")
	_ = fs.Parse(args)
	c, cancel := connectOnce(ov, 15*time.Second)
	defer cancel()
	defer c.Close()
	resp, err := c.KeyboardInput(context.Background(), protocol.KeyboardInputReq{
		Op:   *op,
		Text: *text,
		Key:  *key,
	})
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
	fmt.Print(`agentrelay - 配对码远程命令与文件传输工具 (CLI + MCP Server)

用法:
  agentrelay login  --server wss://HOST:9443 --id "123 456 789" --code ABCD-EFGH [--tls-pin SHA256]
  agentrelay logout
  agentrelay info
  agentrelay exec   [--cwd DIR] [--shell pwsh|powershell|cmd|bash|sh] [--timeout 30] <command>
  agentrelay ls     [remote_path]
  agentrelay stat   <remote_path>
  agentrelay cat    [--offset 0] [--limit 262144] <remote_path>
  agentrelay write  (--content TEXT | --stdin) [--append] <remote_path>
  agentrelay mkdir  <remote_path>
  agentrelay rm     [-r] <remote_path>
  agentrelay push   <local_path> <remote_path>
  agentrelay pull   <remote_path> <local_path>
  agentrelay shell
  agentrelay screens
  agentrelay screenshot [--display 0] [--max-width 1280] [--out screenshot.jpg]
  agentrelay mouse  -op click|move|drag|scroll [-x X -y Y] [-space screen|image|normalized]
  agentrelay key    -op type|press|down|up (-text TEXT | -key COMBO)
  agentrelay mcp    [--server wss://...] [--id ...] [--code ...] [--tls-pin SHA256]
  agentrelay skill  install|print|status|path [--dir DIR] [--force]
`)
}
