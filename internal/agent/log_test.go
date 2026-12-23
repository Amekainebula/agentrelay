package agent

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditLogPersistenceAndRotation(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "sub", "audit.log")
	c, err := New(Config{
		ServerURL:     "wss://example.invalid:9443",
		NoInteractive: true,
		LogFile:       logPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	c.SetOutput(io.Discard)

	c.logf("DELETE [回收站] %s (recursive=true)", `D:\tmp\demo`)
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("expected audit log file to be created: %v", err)
	}
	line := string(data)
	if !strings.Contains(line, "[DELETE]") || !strings.Contains(line, "DELETE [回收站]") {
		t.Fatalf("unexpected audit log line: %q", line)
	}

	// Force rotation when file reaches maxAuditLogBytes.
	if err := os.WriteFile(logPath, make([]byte, maxAuditLogBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	c.logf("EXEC [powershell] whoami (exit=0, 10ms)")
	if _, err := os.Stat(logPath + ".old"); err != nil {
		t.Fatalf("expected rotated .old audit log: %v", err)
	}
	fresh, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(fresh) >= maxAuditLogBytes || !strings.Contains(string(fresh), "[EXEC]") {
		t.Fatalf("unexpected post-rotation audit log size=%d content=%q", len(fresh), string(fresh))
	}
}
