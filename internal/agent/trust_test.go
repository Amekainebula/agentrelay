package agent_test

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/protocol"
	"agentrelay/internal/relay"
)

func TestWhitelistBindDirectConnectAndOneTimeElevation(t *testing.T) {
	srv := relay.New(relay.Config{})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")

	sandbox := t.TempDir()
	ag, err := agent.New(agent.Config{
		ServerURL:      wsURL,
		DeviceID:       "314159265",
		StaticCode:     "ABCD-EFGH",
		RequireConfirm: true,
		AllowDesktop:   true,
		FilesOnly:      false,
		NoInteractive:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ag.Run(ctx) }()

	// Wait until agent is ready on relay.
	deadline := time.Now().Add(5 * time.Second)
	for !ag.Snapshot().Ready {
		if time.Now().After(deadline) {
			t.Fatal("agent did not become ready in time")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 1. Host creates a single-use binding code granting READ-ONLY files inside sandbox (no exec, no desktop).
	offer, err := ag.CreateBindOffer("MyPhone", protocol.DevicePermissions{
		ReadOnly:     true,
		AllowFiles:   true,
		AllowDesktop: false,
		AllowExec:    false,
		RootDir:      sandbox,
	})
	if err != nil {
		t.Fatalf("CreateBindOffer failed: %v", err)
	}
	inv, err := protocol.DecodeBindInvite(offer.Invite)
	if err != nil {
		t.Fatalf("DecodeBindInvite failed: %v", err)
	}

	// Host confirmation overrides the ordinary whitelist preference on bind and reconnect.
	scopes := make(chan string, 3)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Millisecond):
				if pending := ag.Snapshot().PendingConfirm; pending != nil && ag.RespondConfirm(true) {
					select {
					case scopes <- pending.Scope:
					default:
					}
				}
			}
		}
	}()
	// 2. Controller generates Ed25519 identity and binds using single-use invite (host confirmation required).
	seed, _ := protocol.GenerateIdentitySeed()
	ctrl := controller.New()
	defer ctrl.Close()

	_, err = ctrl.Connect(ctx, controller.Profile{
		Server:       wsURL,
		DeviceID:     inv.DeviceID,
		AuthMode:     protocol.AuthModeBind,
		BindToken:    inv.Token,
		IdentitySeed: seed,
		ClientName:   "Redmi-K30",
	})
	if err != nil {
		t.Fatalf("bind connect failed: %v", err)
	}
	info, err := ctrl.SysInfo(ctx)
	if err != nil {
		t.Fatalf("SysInfo failed: %v", err)
	}
	if !info.Trusted || !info.ReadOnly || info.AllowDesktop || !info.FilesOnly {
		t.Fatalf("unexpected bound session sysinfo: %+v", info)
	}

	// Write must be blocked under baseline read-only whitelist permissions.
	if _, err := ctrl.WriteFile(ctx, protocol.WriteFileReq{Path: "blocked.txt", Content: "no"}); err == nil {
		t.Fatal("expected WriteFile to be rejected under read-only whitelist permissions")
	}
	ctrl.Close()
	time.Sleep(80 * time.Millisecond)

	// 3. Direct passwordless Ed25519 reconnect (no ID/code input, no bind token, host confirmation required!).
	_, err = ctrl.Connect(ctx, controller.Profile{
		Server:       wsURL,
		DeviceID:     "314159265",
		AuthMode:     protocol.AuthModeTrusted,
		IdentitySeed: seed,
		ClientName:   "Redmi-K30",
	})
	if err != nil {
		t.Fatalf("trusted direct connect failed: %v", err)
	}

	// 4. Request one-time session elevation (unlock file write + exec for THIS session only).
	elevDone := make(chan protocol.ElevateResp, 1)
	elevErr := make(chan error, 1)
	go func() {
		resp, eerr := ctrl.RequestElevation(ctx, protocol.ElevateReq{
			Permissions: protocol.DevicePermissions{
				ReadOnly:   false,
				AllowFiles: true,
				AllowExec:  true,
			},
			Reason: "需要临时修改文件",
		})
		if eerr != nil {
			elevErr <- eerr
			return
		}
		elevDone <- resp
	}()

	// Wait for host PendingElevation and approve it.
	waitElev := time.Now().Add(3 * time.Second)
	for ag.Snapshot().PendingElevation == nil {
		if time.Now().After(waitElev) {
			t.Fatal("host never received pending elevation request")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ag.RespondElevation(true) {
		t.Fatal("RespondElevation(true) returned false")
	}

	select {
	case eerr := <-elevErr:
		t.Fatalf("RequestElevation failed: %v", eerr)
	case resp := <-elevDone:
		if !resp.Approved || resp.Permissions.ReadOnly || !resp.Permissions.AllowExec {
			t.Fatalf("unexpected elevation resp: %+v", resp)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("elevation response timed out")
	}

	// Write MUST now succeed!
	targetFile := filepath.Join(sandbox, "elevated.txt")
	if _, err := ctrl.WriteFile(ctx, protocol.WriteFileReq{Path: targetFile, Content: "ok"}); err != nil {
		t.Fatalf("expected WriteFile to succeed after elevation: %v", err)
	}
	if data, err := os.ReadFile(targetFile); err != nil || string(data) != "ok" {
		t.Fatalf("unexpected written file: data=%q err=%v", string(data), err)
	}

	// 5. Disconnect and reconnect -> elevation MUST automatically reset to baseline read-only!
	ctrl.Close()
	time.Sleep(80 * time.Millisecond)

	_, err = ctrl.Connect(ctx, controller.Profile{
		Server:       wsURL,
		DeviceID:     "314159265",
		AuthMode:     protocol.AuthModeTrusted,
		IdentitySeed: seed,
		ClientName:   "Redmi-K30",
	})
	if err != nil {
		t.Fatalf("second trusted connect failed: %v", err)
	}
	info2, err := ctrl.SysInfo(ctx)
	if err != nil {
		t.Fatalf("second SysInfo failed: %v", err)
	}
	if !info2.ReadOnly || info2.Elevated {
		t.Fatalf("expected elevation to reset on reconnect, got %+v", info2)
	}
	if _, err := ctrl.WriteFile(ctx, protocol.WriteFileReq{Path: filepath.Join(sandbox, "again.txt"), Content: "no"}); err == nil {
		t.Fatal("expected WriteFile to be blocked again after reconnect")
	}

	canonical, err := filepath.EvalSymlinks(sandbox)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		select {
		case scope := <-scopes:
			if !strings.Contains(scope, "文件只读") || !strings.Contains(scope, canonical) {
				t.Fatalf("wrong scope %q", scope)
			}
		case <-time.After(time.Second):
			t.Fatal("missing host approval")
		}
	}
	// 6. Revoking peer from whitelist immediately kicks and blocks future direct connects!
	peers := ag.ListTrustedPeers()
	if len(peers) != 1 {
		t.Fatalf("expected 1 trusted peer, got %d", len(peers))
	}
	kid := peers[0].KeyID
	if _, err := ag.UpdateTrustedPeerPermissions(kid, "", protocol.DevicePermissions{FullTrust: true}); err != nil {
		t.Fatal(err)
	}
	full, err := ctrl.SysInfo(ctx)
	if err != nil || full.Permissions == nil || !full.Permissions.FullTrust || full.FilesOnly || full.ReadOnly || full.RootDir != "" {
		t.Fatalf("full trust: %+v %v", full, err)
	}
	if _, err := ag.UpdateTrustedPeerPermissions(kid, "", protocol.DevicePermissions{AllowFiles: true, RootDir: filepath.Join(sandbox, "missing")}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.WriteFile(ctx, protocol.WriteFileReq{Path: filepath.Join(sandbox, "denied.txt"), Content: "no"}); err == nil {
		t.Fatal("invalid root allowed writes")
	}
	if _, err := ag.UpdateTrustedPeerPermissions(kid, "", peers[0].Permissions); err != nil {
		t.Fatal(err)
	}
	restored, err := ctrl.SysInfo(ctx)
	if err != nil || !restored.ReadOnly || !restored.AllowFiles || restored.RootDir != canonical {
		t.Fatalf("downgrade: %+v %v", restored, err)
	}
	if err := ag.RemoveTrustedPeer(kid); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)

	_, err = ctrl.Connect(ctx, controller.Profile{
		Server:       wsURL,
		DeviceID:     "314159265",
		AuthMode:     protocol.AuthModeTrusted,
		IdentitySeed: seed,
	})
	if err == nil {
		t.Fatal("expected revoked peer to be rejected")
	}
}
