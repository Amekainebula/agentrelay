package executil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"agentrelay/internal/protocol"
)

// DefaultShell returns the default shell name for this platform.
func DefaultShell(preferred string) string {
	p := strings.ToLower(strings.TrimSpace(preferred))
	if p != "" && p != "auto" {
		return p
	}
	if runtime.GOOS == "windows" {
		if _, err := exec.LookPath("pwsh"); err == nil {
			return "pwsh"
		}
		if _, err := exec.LookPath("powershell"); err == nil {
			return "powershell"
		}
		return "cmd"
	}
	if _, err := exec.LookPath("bash"); err == nil {
		return "bash"
	}
	if _, err := exec.LookPath("sh"); err == nil {
		return "sh"
	}
	if _, err := exec.LookPath("/system/bin/sh"); err == nil {
		return "/system/bin/sh"
	}
	return "sh"
}

// Run executes a shell command with timeout, cancellation, and capped output capture.
func Run(ctx context.Context, req protocol.ExecReq, defaultShell, defaultCwd string) protocol.ExecResp {
	start := time.Now()
	shell := DefaultShell(req.Shell)
	if strings.TrimSpace(req.Shell) == "" && defaultShell != "" {
		shell = DefaultShell(defaultShell)
	}
	cwd := req.Cwd
	if strings.TrimSpace(cwd) == "" {
		cwd = defaultCwd
	}
	timeoutSec := req.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = protocol.DefaultExecTimeoutSec
	}
	if timeoutSec > protocol.MaxExecTimeoutSec {
		timeoutSec = protocol.MaxExecTimeoutSec
	}
	maxOut := req.MaxOutputBytes
	if maxOut <= 0 {
		maxOut = protocol.DefaultMaxOutputBytes
	}
	if maxOut > protocol.MaxOutputBytesLimit {
		maxOut = protocol.MaxOutputBytesLimit
	}

	execCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	cmd := buildCommand(execCtx, shell, req.Command)
	cmd.Dir = cwd
	cmd.Env = envWithoutColor(os.Environ())
	configureProcGroup(cmd)

	stdout := newLimitedBuffer(maxOut)
	stderr := newLimitedBuffer(maxOut)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	resp := protocol.ExecResp{
		Shell: shell,
		Cwd:   cwd,
	}

	if err := cmd.Start(); err != nil {
		resp.Stderr = fmt.Sprintf("start command failed: %v", err)
		resp.ExitCode = -1
		resp.DurationMs = time.Since(start).Milliseconds()
		return resp
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-done:
	case <-execCtx.Done():
		killProcessTree(cmd)
		waitErr = <-done
		if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
			resp.TimedOut = true
		} else {
			resp.Canceled = true
		}
	}

	resp.Stdout = stdout.String()
	resp.Stderr = stderr.String()
	resp.Truncated = stdout.Truncated() || stderr.Truncated()
	resp.DurationMs = time.Since(start).Milliseconds()

	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			resp.ExitCode = exitErr.ExitCode()
		} else {
			resp.ExitCode = -1
			if resp.Stderr == "" {
				resp.Stderr = waitErr.Error()
			}
		}
	}
	return resp
}

func envWithoutColor(base []string) []string {
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if len(kv) >= 9 && strings.EqualFold(kv[:9], "NO_COLOR=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "NO_COLOR=1")
}

func buildCommand(ctx context.Context, shell, command string) *exec.Cmd {
	switch strings.ToLower(shell) {
	case "powershell", "pwsh":
		wrapped := "[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); $OutputEncoding = [System.Text.UTF8Encoding]::new($false); if (Get-Variable PSStyle -ErrorAction SilentlyContinue) { $PSStyle.OutputRendering = 'PlainText' }; " + command
		return exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", wrapped)
	case "cmd":
		return exec.CommandContext(ctx, "cmd.exe", "/C", "chcp 65001 >nul && "+command)
	case "bash":
		return exec.CommandContext(ctx, "bash", "-c", command)
	case "/system/bin/sh":
		return exec.CommandContext(ctx, "/system/bin/sh", "-c", command)
	default:
		if _, err := exec.LookPath("sh"); err != nil {
			if _, err2 := exec.LookPath("/system/bin/sh"); err2 == nil {
				return exec.CommandContext(ctx, "/system/bin/sh", "-c", command)
			}
		}
		return exec.CommandContext(ctx, "sh", "-c", command)
	}
}

type limitedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	origLen := len(p)
	remain := b.limit - b.buf.Len()
	if remain <= 0 {
		b.truncated = true
		return origLen, nil
	}
	if len(p) > remain {
		b.buf.Write(p[:remain])
		b.truncated = true
		return origLen, nil
	}
	b.buf.Write(p)
	return origLen, nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *limitedBuffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated
}
