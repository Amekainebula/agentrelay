//go:build !windows

package credentials

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func protect(data, server []byte) (string, error) {
	var buf [16]byte
	rand.Read(buf[:])
	ref := hex.EncodeToString(buf[:])
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "secret-tool", "store", "--label=AgentRelay", "agentrelay", ref, "server", string(server))
	cmd.Stdin = bytes.NewReader(data)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("需要可用的系统密钥环和 secret-tool，未保存明文凭据: %w", err)
	}
	return ref, nil
}
func unprotect(ref string, server []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "secret-tool", "lookup", "agentrelay", ref, "server", string(server)).Output()
}

// forget removes only the exact item referenced by a former settings file.
func forget(path string) func() {
	data, err := os.ReadFile(path)
	var doc map[string]json.RawMessage
	var ref string
	if err != nil || json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc[sealed], &ref) != nil || len(ref) != 32 {
		return func() {}
	}
	if _, err = hex.DecodeString(ref); err != nil {
		return func() {}
	}
	return func() { clearEntry(ref, doc["server"]) }
}
func clearEntry(ref string, server []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "secret-tool", "clear", "agentrelay", ref, "server", string(server)).Run()
}
