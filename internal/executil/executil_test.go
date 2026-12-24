package executil

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"agentrelay/internal/protocol"
)

func TestEnvWithoutColorReplacesExisting(t *testing.T) {
	got := envWithoutColor([]string{"PATH=/usr/bin", "NO_COLOR=0", "FOO=bar"})
	var count int
	for _, kv := range got {
		if strings.EqualFold(kv[:min(9, len(kv))], "NO_COLOR=") {
			count++
			if kv != "NO_COLOR=1" {
				t.Fatalf("unexpected NO_COLOR entry: %q", kv)
			}
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one NO_COLOR=1, got %d (%v)", count, got)
	}
}

func TestRunSuppressesPWSHANSI(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows pwsh test")
	}
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("pwsh not installed")
	}
	resp := Run(context.Background(), protocol.ExecReq{
		Shell:   "pwsh",
		Command: "Write-Output ($PSStyle.Foreground.Green + 'ok' + $PSStyle.Reset); Write-Warning 'warn'",
	}, "pwsh", t.TempDir())
	if resp.ExitCode != 0 {
		t.Fatalf("unexpected exit code %d: stderr=%q", resp.ExitCode, resp.Stderr)
	}
	if strings.Contains(resp.Stdout, "\x1b[") || strings.Contains(resp.Stderr, "\x1b[") {
		t.Fatalf("ANSI escape leaked: stdout=%q stderr=%q", resp.Stdout, resp.Stderr)
	}
	if strings.Contains(resp.Stdout, "[33;1m") || strings.Contains(resp.Stdout, "[32;1m") {
		t.Fatalf("SGR fragment leaked: stdout=%q", resp.Stdout)
	}
}
