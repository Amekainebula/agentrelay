package controller

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	maxMCPHistoryBytes = 1 << 20 // 1 MiB
	maxMCPStdoutBytes  = 8 << 10 // 8 KiB
	maxMCPStderrBytes  = 4 << 10 // 4 KiB
)

// MCPEvent records one command or session event executed via the stdio MCP server
// so the desktop GUI terminal can display AI-driven commands live.
type MCPEvent struct {
	ID         int64  `json:"id"`
	TS         int64  `json:"ts"`
	Time       string `json:"time"`
	Kind       string `json:"kind"` // exec | connect | disconnect
	Target     string `json:"target,omitempty"`
	Cmd        string `json:"cmd"`
	Shell      string `json:"shell,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	ExitCode   int    `json:"exit_code,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	TimedOut   bool   `json:"timed_out,omitempty"`
	Canceled   bool   `json:"canceled,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
}

var mcpHistMu sync.Mutex

// MCPHistoryPath returns %APPDATA%\AgentRelay\mcp_history.jsonl (or OS equivalent).
func MCPHistoryPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = home
	}
	return filepath.Join(dir, "AgentRelay", "mcp_history.jsonl")
}

// AppendMCPEvent appends one event line to the shared MCP history file.
func AppendMCPEvent(ev MCPEvent) {
	now := time.Now()
	if ev.ID == 0 {
		ev.ID = now.UnixNano()
	}
	if ev.TS == 0 {
		ev.TS = now.UnixMilli()
	}
	if ev.Time == "" {
		ev.Time = now.Format("15:04:05")
	}
	ev.Stdout = clipUTF8(ev.Stdout, maxMCPStdoutBytes)
	ev.Stderr = clipUTF8(ev.Stderr, maxMCPStderrBytes)

	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	p := MCPHistoryPath()
	mcpHistMu.Lock()
	defer mcpHistMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	if info, err := os.Stat(p); err == nil && info.Size() >= maxMCPHistoryBytes {
		_ = os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(data, '\n'))
}

// LoadMCPEvents reads up to the most recent limit events from the shared history file.
func LoadMCPEvents(limit int) []MCPEvent {
	if limit <= 0 {
		limit = 40
	}
	p := MCPHistoryPath()
	mcpHistMu.Lock()
	defer mcpHistMu.Unlock()
	f, err := os.Open(p)
	if err != nil {
		return []MCPEvent{}
	}
	defer f.Close()

	var all []MCPEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var ev MCPEvent
		if err := json.Unmarshal(sc.Bytes(), &ev); err == nil {
			all = append(all, ev)
		}
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	if all == nil {
		return []MCPEvent{}
	}
	return all
}

// ClearMCPEvents removes the shared MCP history file.
func ClearMCPEvents() error {
	p := MCPHistoryPath()
	mcpHistMu.Lock()
	defer mcpHistMu.Unlock()
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func clipUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut] + "\n...(输出已截断)"
}
