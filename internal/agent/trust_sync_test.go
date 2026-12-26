package agent

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"agentrelay/internal/protocol"
)

func TestTrustAckWhileSnapshotAndEditPending(t *testing.T) {
	seed, _ := protocol.GenerateIdentitySeed()
	_, pub, kid, _ := protocol.IdentityFromSeedHex(seed)
	started, ack, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	c, err := New(Config{ServerURL: "ws://localhost", TrustedPeers: []protocol.TrustedPeer{{PubKeyHex: pub}},
		SaveTrustedPeers: func(list []protocol.TrustedPeer) error {
			close(started)
			select {
			case <-ack:
				return nil
			case <-time.After(3 * time.Second):
				return fmt.Errorf("missing ack")
			}
		},
		OnTrustResult: func(id uint64, ok bool, reason string) {
			if id == 1 && ok {
				close(ack)
			}
		},
		OnTrustedChanged: func(list []protocol.TrustedPeer) { close(done) },
	})
	if err != nil {
		t.Fatal(err)
	}
	c.SetOutput(io.Discard)
	reader, writer := io.Pipe()
	defer writer.Close()
	defer reader.Close()
	go c.readCommands(reader)
	fmt.Fprintf(writer, "{\"cmd\":\"whitelist_remove\",\"key_id\":%q}\n", kid)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("edit did not start")
	}
	snap := make(chan Snapshot, 1)
	go func() { snap <- c.Snapshot() }()
	select {
	case s := <-snap:
		if len(s.TrustedPeers) != 1 {
			t.Fatal("published before confirmation")
		}
	case <-time.After(time.Second):
		t.Fatal("snapshot blocked on save")
	}
	fmt.Fprintln(writer, "{\"cmd\":\"trusted_peers_result\",\"id\":1,\"ok\":true}")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("blocked waiting for confirmation")
	}
	if len(c.ListTrustedPeers()) != 0 {
		t.Fatal("removal not committed")
	}
}

func TestCancelBeforeDispatch(t *testing.T) {
	c, err := New(Config{ServerURL: "ws://localhost"})
	if err != nil {
		t.Fatal(err)
	}
	run := c.prepareReq(context.Background(), nil, protocol.Envelope{ID: "r1"}, 0)
	c.cancelReq("r1")
	run()
	if len(c.cancels) != 0 {
		t.Fatal("stale request")
	}
}
