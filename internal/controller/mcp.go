package controller

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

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
	defer s.client.Close()

	// Auto-connect if a full profile is pre-configured (best effort).
	if s.defProfile.Server != "" && s.defProfile.DeviceID != "" && s.defProfile.AccessCode != "" {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, _ = s.client.Connect(cctx, s.defProfile)
		cancel()
	}

	scanner := bufio.NewScanner(s.in)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(s.out)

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
		text, isErr := s.callTool(ctx, params.Name, params.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": text},
				},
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
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	toJSON := func(v any) string {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b)
	}

	switch name {
	case "remote_connect":
		var args struct {
			ID          string `json:"id"`
			Code        string `json:"code"`
			Server      string `json:"server"`
			ServerKey   string `json:"server_key"`
			InsecureTLS bool   `json:"insecure_tls"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return err.Error(), true
		}
		p := s.defProfile
		if args.Server != "" {
			p.Server = args.Server
		}
		if args.ServerKey != "" {
			p.ServerKey = args.ServerKey
		}
		if args.InsecureTLS {
			p.InsecureTLS = true
		}
		p.DeviceID = args.ID
		p.AccessCode = args.Code
		cctx, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		target, err := s.client.Connect(cctx, p)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(target), false

	case "remote_disconnect":
		s.client.Close()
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
		resp, err := s.client.Exec(cctx, req)
		if err != nil {
			return err.Error(), true
		}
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
		cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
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
		cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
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
			"description": "Connect and pair to a target machine using its pairing ID and access code.",
			"inputSchema": objSchema(map[string]any{
				"id":           strProp("Target pairing ID, e.g. '482 917 305'"),
				"code":         strProp("Target temporary access code, e.g. 'K7M9-P4X2'"),
				"server":       strProp("Optional relay server URL (defaults to configured server)"),
				"server_key":   strProp("Optional relay shared server key"),
				"insecure_tls": boolProp("Skip TLS certificate verification (only for self-signed testing)"),
			}, "id", "code"),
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
	}
}
