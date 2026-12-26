package agent

import (
	"agentrelay/internal/protocol"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHostCeilingAndTrustDowngrade(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "allowed")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{ServerURL: "ws://127.0.0.1", RootDir: root, ReadOnly: true, RequireConfirm: true})
	if err != nil {
		t.Fatal(err)
	}
	c.paired = "test"
	ordinary := protocol.DevicePermissions{AllowFiles: true, AllowDesktop: true, AllowExec: true}
	c.installBaseLocked(ordinary)
	fs, p := c.sessionAccess()
	if fs == nil || !fs.ReadOnly() || p.AllowExec || p.AllowDesktop || !p.RequireConfirm || fs.RootDir() != c.fs.RootDir() {
		t.Fatal(p)
	}
	if _, err := c.handleElevationRequest(context.Background(), protocol.ElevateReq{Permissions: protocol.DevicePermissions{FullTrust: true, AllowExec: true}}); err == nil {
		t.Fatal("remote request exceeded host restrictions")
	}
	c.installBaseLocked(protocol.DevicePermissions{FullTrust: true, RequireConfirm: true})
	fs, p = c.sessionAccess()
	if fs == nil || fs.ReadOnly() || fs.RootDir() != "" || !p.AllowExec || !p.RequireConfirm || !p.FullTrust {
		t.Fatal(p)
	}
	ordinary.RootDir = sub
	c.installBaseLocked(ordinary)
	fs, p = c.sessionAccess()
	if fs == nil || filepath.Base(fs.RootDir()) != "allowed" || !p.ReadOnly || p.FullTrust {
		t.Fatal(p)
	}
	regular := filepath.Join(root, "regular")
	if err := os.WriteFile(regular, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{filepath.Join(root, "missing"), t.TempDir(), regular} {
		ordinary.RootDir = bad
		c.installBaseLocked(ordinary)
		fs, p = c.sessionAccess()
		if fs != nil || p.AllowFiles || c.Snapshot().SessionFSError == "" {
			t.Fatalf("invalid root %s: %+v", bad, p)
		}
	}
}

func TestWhitelistPersistenceRollback(t *testing.T) {
	seed, _ := protocol.GenerateIdentitySeed()
	_, pub, kid, _ := protocol.IdentityFromSeedHex(seed)
	peer := protocol.TrustedPeer{PubKeyHex: pub, Permissions: protocol.DefaultTrustedPermissions()}
	c, err := New(Config{ServerURL: "ws://127.0.0.1", TrustedPeers: []protocol.TrustedPeer{peer}, SaveTrustedPeers: func([]protocol.TrustedPeer) error { return errors.New("disk full") }})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveTrustedPeer(kid); err == nil {
		t.Fatal("remove reported success")
	}
	if _, err := c.UpdateTrustedPeerPermissions(kid, "changed", protocol.DevicePermissions{FullTrust: true}); err == nil {
		t.Fatal("edit reported success")
	}
	if peers := c.ListTrustedPeers(); len(peers) != 1 || peers[0].Permissions.FullTrust || peers[0].Name == "changed" {
		t.Fatal(peers)
	}
}

func TestCodeConfirmationWithSavedPeers(t *testing.T) {
	c, err := New(Config{ServerURL: "ws://127.0.0.1", RootDir: t.TempDir(), ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	c.trustedPeers = []protocol.TrustedPeer{{KeyID: "existing", Permissions: protocol.DevicePermissions{FullTrust: true}}}
	scope := c.confirmScopeLocked(protocol.PairConfirmPayload{AuthMode: protocol.AuthModeCode, KeyID: "existing"})
	if scope != "文件只读 ("+c.fs.RootDir()+") · 禁止命令 · 禁止桌面" {
		t.Fatal(scope)
	}
}
