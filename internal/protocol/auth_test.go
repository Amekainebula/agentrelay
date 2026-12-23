package protocol

import "testing"

func TestNormalizeAndFormat(t *testing.T) {
	if got := NormalizeDeviceID("482 917-305"); got != "482917305" {
		t.Fatalf("NormalizeDeviceID got %q", got)
	}
	if got := FormatDeviceID("482917305"); got != "482 917 305" {
		t.Fatalf("FormatDeviceID got %q", got)
	}
	if got := NormalizeAccessCode(" k7m9 - p4x2 "); got != "K7M9P4X2" {
		t.Fatalf("NormalizeAccessCode got %q", got)
	}
	if got := FormatAccessCode("k7m9p4x2"); got != "K7M9-P4X2" {
		t.Fatalf("FormatAccessCode got %q", got)
	}
}

func TestAuthProofRoundTrip(t *testing.T) {
	id, err := GenerateDeviceID()
	if err != nil {
		t.Fatal(err)
	}
	code, err := GenerateAccessCode(AccessCodeLength)
	if err != nil {
		t.Fatal(err)
	}
	nonce, err := GenerateNonce(16)
	if err != nil {
		t.Fatal(err)
	}

	hash := ComputeCodeHash(id, code)
	proof := ComputeAuthProof(hash, nonce)

	if !VerifyAuthProof(hash, nonce, proof) {
		t.Fatal("expected valid proof to verify")
	}
	// Formatting differences must normalize to the same hash.
	altHash := ComputeCodeHash(FormatDeviceID(id), FormatAccessCode(code))
	if !VerifyAuthProof(altHash, nonce, proof) {
		t.Fatal("expected formatted id/code to produce matching hash")
	}
	if VerifyAuthProof(hash, nonce, proof+"0") {
		t.Fatal("expected modified proof to fail")
	}
	if VerifyAuthProof(ComputeCodeHash(id, "WRONGCODE"), nonce, proof) {
		t.Fatal("expected wrong code to fail")
	}
}
