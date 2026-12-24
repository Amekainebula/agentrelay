package controller

import (
	"os"
	"strings"
	"testing"
)

func TestMCPHistoryAppendLoadClear(t *testing.T) {
	root := t.TempDir()
	for _, k := range []string{"APPDATA", "USERPROFILE", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(k, root)
	}
	if err := ClearMCPEvents(); err != nil {
		t.Fatal(err)
	}
	AppendMCPEvent(MCPEvent{Kind: "connect", Target: "demo", Cmd: "[已连接] demo"})
	AppendMCPEvent(MCPEvent{Kind: "exec", Target: "demo", Cmd: "whoami", Stdout: "root\n", ExitCode: 0, DurationMs: 12})
	data, err := os.ReadFile(MCPHistoryPath())
	if err != nil || strings.Contains(string(data), "whoami") || strings.Contains(string(data), "root") {
		t.Fatal("history contains command or output")
	}
	if err = os.WriteFile(MCPHistoryPath()+".old", data, 0600); err != nil {
		t.Fatal(err)
	}
	evs := LoadMCPEvents(10)
	if len(evs) != 2 {
		t.Fatalf("expected 2 events, got %d", len(evs))
	}
	if evs[1].Kind != "exec" || evs[1].Cmd != "已执行命令" || evs[1].Stdout != "" {
		t.Fatalf("unexpected event: %+v", evs[1])
	}
	if err := ClearMCPEvents(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(MCPHistoryPath() + ".old"); !os.IsNotExist(err) {
		t.Fatal("old history retained")
	}
	if got := LoadMCPEvents(10); len(got) != 0 {
		t.Fatalf("expected empty history after clear, got %d", len(got))
	}
}
