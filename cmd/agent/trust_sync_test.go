package main

import (
	"errors"
	"testing"
	"time"

	"agentrelay/internal/protocol"
)

func TestTrustSyncRequiresMatchingConfirmation(t *testing.T) {
	s := trustSync{timeout: 50 * time.Millisecond}
	for _, mode := range []string{"success", "failure", "stale", "send-error"} {
		t.Run(mode, func(t *testing.T) {
			s.emit = func(v any) error {
				id := v.(map[string]any)["id"].(uint64)
				s.result(id-1, true, "")
				switch mode {
				case "success":
					s.result(id, true, "")
					s.result(id, false, "late duplicate")
				case "failure":
					s.result(id, false, "disk full")
				case "send-error":
					return errors.New("pipe closed")
				}
				return nil
			}
			if err := s.save([]protocol.TrustedPeer{}); (err == nil) != (mode == "success") {
				t.Fatalf("mode %s: %v", mode, err)
			}
		})
	}
}
