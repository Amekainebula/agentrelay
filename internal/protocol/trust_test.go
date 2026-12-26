package protocol

import "testing"

func TestEd25519TrustChallengeAndBindInvite(t *testing.T) {
	seed, err := GenerateIdentitySeed()
	if err != nil {
		t.Fatal(err)
	}
	priv, pubHex, keyID, err := IdentityFromSeedHex(seed)
	if err != nil {
		t.Fatal(err)
	}
	if len(keyID) != 16 || len(pubHex) != 64 {
		t.Fatalf("unexpected key lengths: keyID=%q pubHex=%q", keyID, pubHex)
	}
	gotID, err := KeyIDFromPubKeyHex(pubHex)
	if err != nil || gotID != keyID {
		t.Fatalf("KeyIDFromPubKeyHex = %q err=%v, want %q", gotID, err, keyID)
	}

	nonce, _ := GenerateNonce(24)
	sig := SignTrustChallenge(priv, TrustDomainAuth, "123 456 789", nonce)
	if !VerifyTrustChallenge(pubHex, TrustDomainAuth, "123456789", nonce, sig) {
		t.Fatal("expected valid signature to verify")
	}
	if VerifyTrustChallenge(pubHex, TrustDomainBind, "123456789", nonce, sig) {
		t.Fatal("cross-domain signature must not verify")
	}
	if VerifyTrustChallenge(pubHex, TrustDomainAuth, "999999999", nonce, sig) {
		t.Fatal("wrong device id must not verify")
	}
	if VerifyTrustChallenge(pubHex, TrustDomainAuth, "123456789", nonce+"00", sig) {
		t.Fatal("wrong nonce must not verify")
	}

	inv := BindInvite{
		DeviceID: "246 208 752",
		Token:    "0123456789abcdef0123456789abcdef",
		Server:   "wss://relay.example.com:9443",
		HostName: "DESKTOP-PC",
	}
	enc, err := EncodeBindInvite(inv)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := DecodeBindInvite("AgentRelay 一次性绑定码：\n" + enc + "\n5分钟有效")
	if err != nil {
		t.Fatal(err)
	}
	if dec.DeviceID != "246208752" || dec.Token != inv.Token || dec.Server != inv.Server || dec.HostName != inv.HostName {
		t.Fatalf("decoded invite mismatch: %+v", dec)
	}

	// Permissions invariants: ReadOnly disables exec and forces desktop view-only.
	p := NormalizePermissions(DevicePermissions{ReadOnly: true, AllowFiles: true, AllowDesktop: true, AllowExec: true})
	if p.AllowExec || !p.DesktopViewOnly {
		t.Fatalf("unexpected normalized permissions: %+v", p)
	}
	merged := MergeElevation(p, DevicePermissions{ReadOnly: false, AllowDesktop: true, DesktopViewOnly: false, AllowExec: true})
	if merged.ReadOnly || merged.DesktopViewOnly || !merged.AllowExec {
		t.Fatalf("unexpected elevated permissions: %+v", merged)
	}
}

func TestIndependentElevation(t *testing.T) {
	base := DefaultTrustedPermissions()
	if base.FullTrust || !base.RequireConfirm || !base.ReadOnly || base.AllowExec || base.AllowDesktop {
		t.Fatal(base)
	}
	for _, req := range []DevicePermissions{{AllowDesktop: true}, {AllowExec: true}, {FullTrust: true}} {
		p := MergeElevation(base, req)
		if p.FullTrust || !p.FilesReadOnly() || p.AllowDesktop != req.AllowDesktop || p.AllowExec != req.AllowExec {
			t.Fatal(p)
		}
	}
	p := MergeElevation(DevicePermissions{}, DevicePermissions{AllowDesktop: true})
	if p.AllowFiles {
		t.Fatal("desktop request enabled files")
	}
}
