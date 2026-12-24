package controller

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
)

// MCPServer implements a minimal JSON-RPC 2.0 MCP server over stdio.
type MCPServer struct {
	client     *Client
	defProfile Profile
	in         io.Reader
	out        io.Writer
}

// NewMCPServer creates a stdio MCP server backed by client.
func NewMCPServer(defaultProfile Profile) *MCPServer {
	return &MCPServer{
		client:     New(),
		defProfile: defaultProfile,
		in:         os.Stdin,
		out:        os.Stdout,
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Serve runs the stdio loop until EOF or ctx cancellation.
func (s *MCPServer) Serve(ctx context.Context) error {
	return s.ServeStreams(ctx, s.in, s.out)
}

// ServeStreams handles the same protocol over caller-provided streams.
func (s *MCPServer) ServeStreams(ctx context.Context, in io.Reader, out io.Writer) error {
	defer s.client.Close()
	defer s.client.ForgetTransfers("")

	// Auto-connect if a full profile is pre-configured (best effort).
	if s.defProfile.Server != "" && s.defProfile.DeviceID != "" && s.defProfile.AccessCode != "" {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, _ = s.client.Connect(cctx, s.defProfile)
		cancel()
	}

	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		// Notifications have no ID.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		resp := s.handle(ctx, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *MCPServer) handle(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "agentrelay",
					"version": "0.1.0",
				},
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": mcpTools(),
			},
		}

	case "tools/call":
		var params mcpToolCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid params: " + err.Error()},
			}
		}
		content, isErr := s.callToolContent(ctx, params.Name, params.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": content,
				"isError": isErr,
			},
		}

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *MCPServer) callTool(ctx context.Context, name string, raw json.RawMessage) (string, bool) {
	blocks, isErr := s.callToolContent(ctx, name, raw)
	for _, b := range blocks {
		if t, ok := b["text"].(string); ok {
			return t, isErr
		}
	}
	return "", isErr
}

func (s *MCPServer) callToolContent(ctx context.Context, name string, raw json.RawMessage) ([]map[string]any, bool) {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	toJSON := func(v any) string {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b)
	}
	textResp := func(text string, isErr bool) ([]map[string]any, bool) {
		return []map[string]any{{"type": "text", "text": text}}, isErr
	}

	switch name {
	case "remote_screens":
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		resp, err := s.client.ListScreens(cctx)
		if err != nil {
			return textResp(err.Error(), true)
		}
		return textResp(toJSON(resp), false)

	case "remote_screenshot":
		var args struct {
			DisplayID  int                  `json:"display_id"`
			Region     *protocol.ScreenRect `json:"region"`
			MaxWidth   int                  `json:"max_width"`
			Format     string               `json:"format"`
			Quality    int                  `json:"quality"`
			DrawCursor *bool                `json:"draw_cursor"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return textResp(err.Error(), true)
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		resp, imgBytes, err := s.client.CaptureScreen(cctx, protocol.ScreenCaptureReq{
			DisplayID:  args.DisplayID,
			Region:     args.Region,
			MaxWidth:   args.MaxWidth,
			Format:     args.Format,
			Quality:    args.Quality,
			DrawCursor: args.DrawCursor,
		})
		if err != nil {
			return textResp(err.Error(), true)
		}
		AppendMCPEvent(MCPEvent{
			Kind:   "screen",
			Target: s.client.Target().Hostname,
			Cmd:    fmt.Sprintf("remote_screenshot display=%d %dx%d", resp.DisplayID, resp.ImageWidth, resp.ImageHeight),
		})
		return []map[string]any{
			{
				"type":     "image",
				"data":     base64.StdEncoding.EncodeToString(imgBytes),
				"mimeType": resp.MimeType,
			},
			{
				"type": "text",
				"text": toJSON(resp),
			},
		}, false

	case "remote_mouse":
		var req protocol.MouseInputReq
		if err := json.Unmarshal(raw, &req); err != nil {
			return textResp(err.Error(), true)
		}
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		resp, err := s.client.MouseInput(cctx, req)
		if err != nil {
			return textResp(err.Error(), true)
		}
		AppendMCPEvent(MCPEvent{
			Kind:   "input",
			Target: s.client.Target().Hostname,
			Cmd:    fmt.Sprintf("remote_mouse %s (%d,%d)", req.Op, resp.CursorX, resp.CursorY),
		})
		return textResp(toJSON(resp), false)

	case "remote_keyboard":
		var req protocol.KeyboardInputReq
		if err := json.Unmarshal(raw, &req); err != nil {
			return textResp(err.Error(), true)
		}
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		resp, err := s.client.KeyboardInput(cctx, req)
		if err != nil {
			return textResp(err.Error(), true)
		}
		summary := fmt.Sprintf("remote_keyboard %s", resp.Op)
		if resp.Op == "type" {
			summary = fmt.Sprintf("remote_keyboard type (%d chars)", resp.Count)
		} else if req.Key != "" {
			summary = fmt.Sprintf("remote_keyboard %s %s", resp.Op, req.Key)
		}
		AppendMCPEvent(MCPEvent{
			Kind:   "input",
			Target: s.client.Target().Hostname,
			Cmd:    summary,
		})
		return textResp(toJSON(resp), false)

	case "remote_desktop_batch":
		var req protocol.DesktopBatchReq
		if err := json.Unmarshal(raw, &req); err != nil {
			return textResp(err.Error(), true)
		}
		cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		resp, imgBytes, err := s.client.DesktopBatch(cctx, req)
		if err != nil {
			return textResp(err.Error(), true)
		}
		AppendMCPEvent(MCPEvent{
			Kind:   "input",
			Target: s.client.Target().Hostname,
			Cmd:    fmt.Sprintf("remote_desktop_batch steps=%d screenshot=%v", resp.Completed, resp.Screenshot != nil),
		})
		if resp.Screenshot != nil && len(imgBytes) > 0 {
			return []map[string]any{
				{
					"type":     "image",
					"data":     base64.StdEncoding.EncodeToString(imgBytes),
					"mimeType": resp.Screenshot.MimeType,
				},
				{
					"type": "text",
					"text": toJSON(resp),
				},
			}, false
		}
		return textResp(toJSON(resp), false)

	case "remote_ui_tree":
		var req protocol.UITreeReq
		if err := json.Unmarshal(raw, &req); err != nil {
			return textResp(err.Error(), true)
		}
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		resp, err := s.client.UITree(cctx, req)
		if err != nil {
			return textResp(err.Error(), true)
		}
		AppendMCPEvent(MCPEvent{
			Kind:   "screen",
			Target: s.client.Target().Hostname,
			Cmd:    fmt.Sprintf("remote_ui_tree windows=%d elements=%d", len(resp.Windows), len(resp.Elements)),
		})
		return textResp(toJSON(resp), false)

	default:
		text, isErr := s.callTextTool(ctx, name, raw, toJSON)
		return textResp(text, isErr)
	}
}

func (s *MCPServer) callTextTool(ctx context.Context, name string, raw json.RawMessage, toJSON func(any) string) (string, bool) {
	switch name {
	case "remote_connect":
		var args struct {
			ID             string `json:"id"`
			Code           string `json:"code"`
			Server         string `json:"server"`
			ServerKey      string `json:"server_key"`
			TLSPin         string `json:"tls_pin"`
			Authorization  string `json:"authorization"`
			LegacyInsecure bool   `json:"insecure_tls"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		if args.LegacyInsecure {
			return "不再支持跳过 TLS 校验，请设置 tls_pin", true
		}
		p := MergeProfile(s.defProfile, Profile{Server: args.Server, ServerKey: args.ServerKey, TLSPin: args.TLSPin}, "")
		p.DeviceID = args.ID
		p.AccessCode = args.Code
		cctx, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		if args.Authorization != "" {
			if args.ID != "" || args.Code != "" || args.ServerKey != "" || args.TLSPin != "" || !netutil.SameRelay(p.Server, s.defProfile.Server) {
				return "本机授权只能使用已配置的中继，不能覆盖配对信息或凭据", true
			}
			p.grant = args.Authorization
			id, err := p.redeem(cctx, "")
			if err != nil {
				return err.Error(), true
			}
			p.DeviceID = id
		} else if args.ID == "" || args.Code == "" {
			return "请提供一次性 authorization 或同时提供 id 和 code", true
		}
		target, err := s.client.Connect(cctx, p)
		if err != nil {
			msg := err.Error()
			if strings.Contains(strings.ToLower(msg), "already has an active controller session") {
				msg += "（提示：同一时间仅允许一个主控端接入，请先在 AgentRelay 桌面窗口点击「断开连接」或使用「断开并复制接管指令」释放会话后再试）"
			}
			return msg, true
		}
		AppendMCPEvent(MCPEvent{
			Kind:   "connect",
			Target: target.Hostname,
			Cmd:    fmt.Sprintf("[已连接] %s (%s/%s, ID %s)", target.Hostname, target.OS, target.Arch, protocol.FormatDeviceID(target.DeviceID)),
		})
		return toJSON(target), false

	case "remote_disconnect":
		t := s.client.Target()
		s.client.Close()
		AppendMCPEvent(MCPEvent{
			Kind:   "disconnect",
			Target: t.Hostname,
			Cmd:    "[已断开] AI MCP 会话已断开",
		})
		return "disconnected", false

	case "remote_status":
		if !s.client.Connected() {
			return `{"connected": false}`, false
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		info, err := s.client.SysInfo(cctx)
		if err != nil {
			return toJSON(map[string]any{"connected": true, "target": s.client.Target(), "error": err.Error()}), false
		}
		return toJSON(map[string]any{"connected": true, "target": s.client.Target(), "sys_info": info}), false

	case "remote_exec":
		var req protocol.ExecReq
		if err := json.Unmarshal(raw, &req); err != nil {
			return err.Error(), true
		}
		timeout := time.Duration(req.TimeoutSec) * time.Second
		if timeout <= 0 {
			timeout = protocol.DefaultExecTimeoutSec * time.Second
		}
		cctx, cancel := context.WithTimeout(ctx, timeout+10*time.Second)
		defer cancel()
		t := s.client.Target()
		resp, err := s.client.Exec(cctx, req)
		if err != nil {
			AppendMCPEvent(MCPEvent{
				Kind:     "exec",
				Target:   t.Hostname,
				Cmd:      req.Command,
				Shell:    req.Shell,
				Cwd:      req.Cwd,
				ExitCode: -1,
				Stderr:   err.Error(),
			})
			return err.Error(), true
		}
		AppendMCPEvent(MCPEvent{
			Kind:       "exec",
			Target:     t.Hostname,
			Cmd:        req.Command,
			Shell:      resp.Shell,
			Cwd:        resp.Cwd,
			ExitCode:   resp.ExitCode,
			DurationMs: resp.DurationMs,
			Stdout:     resp.Stdout,
			Stderr:     resp.Stderr,
			TimedOut:   resp.TimedOut,
			Canceled:   resp.Canceled,
			Truncated:  resp.Truncated,
		})
		return toJSON(resp), false

	case "remote_list_dir":
		var args struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		resp, err := s.client.ListDir(cctx, args.Path)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	case "remote_stat":
		var args struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		resp, err := s.client.Stat(cctx, args.Path)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	case "remote_read_file":
		var req protocol.ReadFileReq
		if err := json.Unmarshal(raw, &req); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		resp, err := s.client.ReadFile(cctx, req)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	case "remote_write_file":
		var req protocol.WriteFileReq
		if err := json.Unmarshal(raw, &req); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		resp, err := s.client.WriteFile(cctx, req)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	case "remote_mkdir":
		var args struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		resp, err := s.client.Mkdir(cctx, args.Path)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	case "remote_delete":
		var args struct {
			Path      string `json:"path"`
			Recursive bool   `json:"recursive"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		resp, err := s.client.Delete(cctx, args.Path, args.Recursive)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	case "remote_upload_file":
		var args struct {
			LocalPath  string `json:"local_path"`
			RemotePath string `json:"remote_path"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithCancel(WithResume(ctx, "mcp"))
		defer cancel()
		resp, err := s.client.UploadFile(cctx, args.LocalPath, args.RemotePath)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	case "remote_download_file":
		var args struct {
			RemotePath string `json:"remote_path"`
			LocalPath  string `json:"local_path"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		cctx, cancel := context.WithCancel(WithResume(ctx, "mcp"))
		defer cancel()
		resp, err := s.client.DownloadFile(cctx, args.RemotePath, args.LocalPath)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(resp), false

	default:
		return fmt.Sprintf("unknown tool: %s", name), true
	}
}

func mcpTools() []map[string]any {
	strProp := func(desc string) map[string]any {
		return map[string]any{"type": "string", "description": desc}
	}
	intProp := func(desc string) map[string]any {
		return map[string]any{"type": "integer", "description": desc}
	}
	boolProp := func(desc string) map[string]any {
		return map[string]any{"type": "boolean", "description": desc}
	}
	objSchema := func(props map[string]any, req ...string) map[string]any {
		m := map[string]any{
			"type":       "object",
			"properties": props,
		}
		if len(req) > 0 {
			m["required"] = req
		}
		return m
	}

	return []map[string]any{
		{
			"name":        "remote_connect",
			"description": "Connect and pair to a target machine with a single-use local authorization, or both id and code.",
			"inputSchema": objSchema(map[string]any{
				"authorization": strProp("Local single-use desktop grant, valid for 10 minutes"),
				"id":            strProp("Target pairing ID, e.g. '482 917 305'"),
				"code":          strProp("Target temporary access code, e.g. 'K7M9-P4X2'"),
				"server":        strProp("Optional relay server URL (defaults to configured server)"),
				"server_key":    strProp("Optional relay shared server key"),
				"tls_pin":       strProp("Optional trusted SHA-256 fingerprint of this relay certificate"),
			}),
		},
		{
			"name":        "remote_disconnect",
			"description": "Disconnect from the currently paired target machine.",
			"inputSchema": objSchema(map[string]any{}),
		},
		{
			"name":        "remote_status",
			"description": "Check current connection status and fetch target machine system info.",
			"inputSchema": objSchema(map[string]any{}),
		},
		{
			"name":        "remote_exec",
			"description": "Execute a shell command on the paired target machine.",
			"inputSchema": objSchema(map[string]any{
				"command":     strProp("Command line to execute"),
				"cwd":         strProp("Optional working directory on the target"),
				"shell":       strProp("Optional shell override: pwsh, powershell, cmd, bash, sh"),
				"timeout_sec": intProp("Timeout in seconds (default 30, max 300)"),
			}, "command"),
		},
		{
			"name":        "remote_list_dir",
			"description": "List files and directories at a path on the target machine.",
			"inputSchema": objSchema(map[string]any{
				"path": strProp("Directory path (defaults to agent default directory)"),
			}),
		},
		{
			"name":        "remote_stat",
			"description": "Get metadata for a file or directory on the target machine.",
			"inputSchema": objSchema(map[string]any{
				"path": strProp("File or directory path"),
			}, "path"),
		},
		{
			"name":        "remote_read_file",
			"description": "Read a UTF-8 text slice (or base64 if binary) from a remote file.",
			"inputSchema": objSchema(map[string]any{
				"path":   strProp("Remote file path"),
				"offset": intProp("Byte offset to start reading from"),
				"limit":  intProp("Maximum bytes to read (default 262144, max 1048576)"),
			}, "path"),
		},
		{
			"name":        "remote_write_file",
			"description": "Write or append UTF-8 text to a file on the target machine.",
			"inputSchema": objSchema(map[string]any{
				"path":          strProp("Remote file path"),
				"content":       strProp("UTF-8 text content to write"),
				"append":        boolProp("Append instead of overwrite"),
				"mkdir_parents": boolProp("Create parent directories if missing"),
			}, "path", "content"),
		},
		{
			"name":        "remote_mkdir",
			"description": "Create a directory (including parents) on the target machine.",
			"inputSchema": objSchema(map[string]any{
				"path": strProp("Remote directory path"),
			}, "path"),
		},
		{
			"name":        "remote_delete",
			"description": "Delete a file or directory on the target machine.",
			"inputSchema": objSchema(map[string]any{
				"path":      strProp("Remote path to remove"),
				"recursive": boolProp("Allow removing non-empty directories"),
			}, "path"),
		},
		{
			"name":        "remote_upload_file",
			"description": "Upload a local file (binary-safe, chunked, SHA-256 verified) to the target machine.",
			"inputSchema": objSchema(map[string]any{
				"local_path":  strProp("Local source file path"),
				"remote_path": strProp("Remote destination file path"),
			}, "local_path", "remote_path"),
		},
		{
			"name":        "remote_download_file",
			"description": "Download a remote file (binary-safe, chunked, SHA-256 verified) to the host machine.",
			"inputSchema": objSchema(map[string]any{
				"remote_path": strProp("Remote source file path"),
				"local_path":  strProp("Local destination file path"),
			}, "remote_path", "local_path"),
		},
		{
			"name":        "remote_screens",
			"description": "List active displays, DPI scales, virtual desktop bounds, and live cursor position on the target machine (requires Allow Desktop enabled on the target).",
			"inputSchema": objSchema(map[string]any{}),
		},
		{
			"name":        "remote_screenshot",
			"description": "Capture a screenshot of a target display or cropped region and return the image plus exact coordinate metadata for subsequent remote_mouse calls.",
			"inputSchema": objSchema(map[string]any{
				"display_id":  intProp("Display index from remote_screens (0 = primary, -1 = full virtual desktop)"),
				"max_width":   intProp("Maximum output image width in pixels (default 1280, range 320..2560)"),
				"format":      strProp("Image format: 'jpeg' (default, compact) or 'png' (lossless for small crops)"),
				"quality":     intProp("JPEG quality 30..95 (default 80)"),
				"draw_cursor": boolProp("Draw a visible blue/white cursor marker on the screenshot (default true)"),
				"region": map[string]any{
					"type":        "object",
					"description": "Optional crop rectangle in virtual desktop physical pixels {left, top, width, height}",
					"properties": map[string]any{
						"left":   intProp("Left X coordinate"),
						"top":    intProp("Top Y coordinate"),
						"width":  intProp("Crop width"),
						"height": intProp("Crop height"),
					},
					"required": []string{"left", "top", "width", "height"},
				},
			}),
		},
		{
			"name":        "remote_mouse",
			"description": "Control the remote mouse cursor (move, click, double-click, right-click, down, up, drag, scroll). Defaults to image coordinates matching the most recent remote_screenshot.",
			"inputSchema": objSchema(map[string]any{
				"op":          strProp("Operation: 'move', 'click', 'down', 'up', 'drag', or 'scroll'"),
				"x":           intProp("X coordinate (in coord_space; optional for scroll)"),
				"y":           intProp("Y coordinate (in coord_space; optional for scroll)"),
				"to_x":        intProp("Destination X coordinate for 'drag'"),
				"to_y":        intProp("Destination Y coordinate for 'drag'"),
				"button":      strProp("Mouse button: 'left' (default), 'right', or 'middle'"),
				"clicks":      intProp("Click count for 'click': 1 (default), 2 (double-click), or 3"),
				"delta_x":     intProp("Horizontal scroll notches for 'scroll' (positive = right)"),
				"delta_y":     intProp("Vertical scroll notches for 'scroll' (positive = up, negative = down)"),
				"coord_space": strProp("Coordinate space: 'image' (default, matches last screenshot), 'normalized' (0..1000), or 'screen' (virtual pixels)"),
				"ref_width":   intProp("Optional screenshot width override when coord_space='image'"),
				"ref_height":  intProp("Optional screenshot height override when coord_space='image'"),
				"display_id":  intProp("Optional display index when no screenshot context is present"),
				"steps":       intProp("Interpolation steps for 'drag' (default 12)"),
			}, "op"),
		},
		{
			"name":        "remote_keyboard",
			"description": "Type Unicode text or press keys/shortcuts (e.g. 'enter', 'ctrl+c', 'alt+tab') on the target machine.",
			"inputSchema": objSchema(map[string]any{
				"op":        strProp("Operation: 'type' (Unicode text), 'press' (tap key/combo), 'down', or 'up'"),
				"text":      strProp("Text to type when op='type' (supports Unicode/Chinese regardless of IME)"),
				"key":       strProp("Key name or shortcut combo when op='press'/'down'/'up', e.g. 'enter', 'esc', 'tab', 'ctrl+c', 'ctrl+shift+s'"),
				"modifiers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional modifier keys: ctrl, shift, alt, win"},
			}),
		},
		{
			"name":        "remote_desktop_batch",
			"description": "Execute a sequence of desktop actions (mouse, keyboard, wait, focus_window) in a single fast RPC and optionally capture a trailing screenshot to drastically reduce LLM round-trips.",
			"inputSchema": objSchema(map[string]any{
				"steps": map[string]any{
					"type":        "array",
					"description": "Ordered list of up to 30 steps. Each item has type: 'mouse' | 'keyboard' | 'wait' | 'focus_window'",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"type":        strProp("Step type: 'mouse', 'keyboard', 'wait', or 'focus_window'"),
							"mouse":       map[string]any{"type": "object", "description": "Same fields as remote_mouse when type='mouse'"},
							"keyboard":    map[string]any{"type": "object", "description": "Same fields as remote_keyboard when type='keyboard'"},
							"wait_ms":     intProp("Milliseconds to pause when type='wait' (max 10000)"),
							"window_hwnd": intProp("Window HWND from remote_ui_tree to restore & focus when type='focus_window'"),
						},
						"required": []string{"type"},
					},
				},
				"screenshot": map[string]any{
					"type":        "object",
					"description": "Optional trailing screenshot parameters (same as remote_screenshot) captured automatically after all steps finish",
				},
			}, "steps"),
		},
		{
			"name":        "remote_ui_tree",
			"description": "List all visible top-level windows (with HWND, process, minimized state, bounds) and inspect accessible UI Automation controls (buttons, inputs, tabs, links with exact screen & image coordinates) of the foreground or specified window.",
			"inputSchema": objSchema(map[string]any{
				"hwnd":         intProp("Optional target window HWND (0 = current foreground window)"),
				"max_depth":    intProp("UI tree traversal depth (default 6, max 12)"),
				"max_elements": intProp("Maximum UI elements returned (default 120, max 300)"),
				"filter":       strProp("Optional case-insensitive substring filter on element name, automation_id, or control_type"),
			}),
		},
	}
}
