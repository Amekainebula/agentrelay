package controller

import (
	"testing"
)

func TestMCPHistoryAppendLoadClear(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	if err := ClearMCPEvents(); err != nil {
		t.Fatal(err)
	}
	AppendMCPEvent(MCPEvent{Kind: "connect", Target: "demo", Cmd: "[已连接] demo"})
	AppendMCPEvent(MCPEvent{Kind: "exec", Target: "demo", Cmd: "whoami", Stdout: "root\n", ExitCode: 0, DurationMs: 12})
	evs := LoadMCPEvents(10)
	if len(evs) != 2 {
		t.Fatalf("expected 2 events, got %d", len(evs))
	}
	if evs[1].Kind != "exec" || evs[1].Cmd != "whoami" || evs[1].Stdout != "root\n" {
		t.Fatalf("unexpected event: %+v", evs[1])
	}
	if err := ClearMCPEvents(); err != nil {
		t.Fatal(err)
	}
	if got := LoadMCPEvents(10); len(got) != 0 {
		t.Fatalf("expected empty history after clear, got %d", len(got))
	}
}
