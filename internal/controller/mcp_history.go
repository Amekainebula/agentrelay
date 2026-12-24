package controller

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	maxMCPHistoryBytes = 1 << 20 // 1 MiB
)

// MCPEvent records one command or session event executed via the stdio MCP server
// for the desktop event summary. Sensitive fields are discarded before storage.
type MCPEvent struct {
	ID         int64  `json:"id"`
	TS         int64  `json:"ts"`
	Time       string `json:"time"`
	Kind       string `json:"kind"` // exec | connect | disconnect
	Target     string `json:"target,omitempty"`
	Cmd        string `json:"cmd"`
	Shell      string `json:"shell,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	ExitCode   int    `json:"exit_code"`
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
	ev = summary(ev)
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
			all = append(all, summary(ev))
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
	var result error
	for _, file := range []string{p, p + ".old"} {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			result = errors.Join(result, err)
		}
	}
	return result
}

func summary(e MCPEvent) MCPEvent {
	e.Cmd = map[string]string{"exec": "已执行命令", "connect": "已连接", "disconnect": "已断开"}[e.Kind]
	e.Stdout, e.Stderr, e.Cwd, e.Target, e.Shell = "", "", "", "", ""
	// Keep IDs exact in JavaScript, including legacy nanosecond timestamps.
	e.ID = e.ID & ((1 << 53) - 1)
	return e
}
