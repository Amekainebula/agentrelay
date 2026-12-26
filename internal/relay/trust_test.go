package relay

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/protocol"
	"agentrelay/internal/wsutil"
)

func TestRelayTrustedKeyAndSingleUseBindAuth(t *testing.T) {
	srv := New(Config{})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")

	// Register agent with require_confirm=true to prove trusted/bind bypass interactive confirm.
	aRaw, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/agent", nil)
	if err != nil {
		t.Fatal(err)
	}
	agentConn := wsutil.Wrap(aRaw, protocol.MaxFrameBytes)
	defer agentConn.Close()

	regP, _ := protocol.MarshalPayload(protocol.RegisterPayload{
		DeviceID:       "246208752",
		Hostname:       "HOST-PC",
		OS:             "windows",
		Arch:           "amd64",
		RequireConfirm: true,
	})
	if err := agentConn.WriteJSON(protocol.Envelope{Type: protocol.TypeRegister, Payload: regP}); err != nil {
		t.Fatal(err)
	}
	var regResp protocol.Envelope
	if err := agentConn.ReadJSON(&regResp); err != nil || regResp.Type != protocol.TypeRegistered {
		t.Fatalf("register failed: %+v err=%v", regResp, err)
	}

	// Generate controller Ed25519 keypair and a single-use bind token.
	seed, _ := protocol.GenerateIdentitySeed()
	priv, pubHex, keyID, _ := protocol.IdentityFromSeedHex(seed)
	bindToken := "0123456789abcdef0123456789abcdef"
	bindID := "bind-1"

	setAuth := func(tkeys []protocol.TrustedKeyEntry, btoks []protocol.BindTokenAuth) {
		p, _ := protocol.MarshalPayload(protocol.SetAuthPayload{
			CodeHash:    protocol.ComputeCodeHash("246208752", "ABCD-EFGH"),
			TrustedKeys: tkeys,
			BindTokens:  btoks,
		})
		if err := agentConn.WriteJSON(protocol.Envelope{Type: protocol.TypeSetAuth, Payload: p}); err != nil {
			t.Fatal(err)
		}
		var ack protocol.Envelope
		if err := agentConn.ReadJSON(&ack); err != nil || ack.Type != protocol.TypeAuthUpdated {
			t.Fatalf("set_auth failed: %+v err=%v", ack, err)
		}
	}

	// 1. Register single-use bind token only (not yet in trustedKeys).
	setAuth(nil, []protocol.BindTokenAuth{{
		BindID:      bindID,
		TokenHash:   protocol.ComputeBindTokenHash("246208752", bindToken),
		ExpiresUnix: time.Now().Add(5 * time.Minute).Unix(),
	}})

	// Connect with single-use bind token.
	cRaw, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/ctrl", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctrlConn := wsutil.Wrap(cRaw, protocol.MaxFrameBytes)
	initP, _ := protocol.MarshalPayload(protocol.PairInitPayload{
		DeviceID:   "246208752",
		ClientName: "Redmi-K30",
		AuthMode:   protocol.AuthModeBind,
		KeyID:      keyID,
		PubKeyHex:  pubHex,
	})
	_ = ctrlConn.WriteJSON(protocol.Envelope{Type: protocol.TypePairInit, Payload: initP})
	var chEnv protocol.Envelope
	if err := ctrlConn.ReadJSON(&chEnv); err != nil || chEnv.Type != protocol.TypePairChallenge {
		t.Fatalf("bind challenge failed: %+v err=%v", chEnv, err)
	}
	var ch protocol.PairChallengePayload
	_ = json.Unmarshal(chEnv.Payload, &ch)
	if ch.RequireConfirm {
		t.Fatal("bind auth should not require interactive confirm")
	}
	authP, _ := protocol.MarshalPayload(protocol.PairAuthPayload{
		Proof:   protocol.ComputeAuthProof(protocol.ComputeBindTokenHash("246208752", bindToken), ch.Nonce),
		PeerSig: protocol.SignTrustChallenge(priv, protocol.TrustDomainBind, "246208752", ch.Nonce),
	})
	_ = ctrlConn.WriteJSON(protocol.Envelope{Type: protocol.TypePairAuth, Payload: authP})

	var okEnv protocol.Envelope
	if err := ctrlConn.ReadJSON(&okEnv); err != nil || okEnv.Type != protocol.TypePairOK {
		t.Fatalf("bind pair_ok failed: %+v err=%v", okEnv, err)
	}
	var pairedEnv protocol.Envelope
	if err := agentConn.ReadJSON(&pairedEnv); err != nil || pairedEnv.Type != protocol.TypePaired {
		t.Fatalf("agent paired failed: %+v err=%v", pairedEnv, err)
	}
	var paired protocol.PairedPayload
	_ = json.Unmarshal(pairedEnv.Payload, &paired)
	if paired.AuthMode != protocol.AuthModeBind || paired.BindID != bindID || paired.KeyID != keyID {
		t.Fatalf("unexpected paired payload: %+v", paired)
	}
	_ = ctrlConn.Close()
	var unpairEnv protocol.Envelope
	_ = agentConn.ReadJSON(&unpairEnv)

	// 2. Reusing the same bind token MUST fail (strictly single-use).
	cRaw2, _, _ := websocket.DefaultDialer.Dial(wsBase+"/ws/ctrl", nil)
	ctrl2 := wsutil.Wrap(cRaw2, protocol.MaxFrameBytes)
	_ = ctrl2.WriteJSON(protocol.Envelope{Type: protocol.TypePairInit, Payload: initP})
	var errEnv protocol.Envelope
	if err := ctrl2.ReadJSON(&errEnv); err != nil || errEnv.Type != protocol.TypeError {
		t.Fatalf("expected error on reused bind token, got %+v err=%v", errEnv, err)
	}
	_ = ctrl2.Close()

	// 3. Register controller pubkey in trustedKeys -> direct Ed25519 connect succeeds without code!
	setAuth([]protocol.TrustedKeyEntry{{KeyID: keyID, PubKeyHex: pubHex}}, nil)

	cRaw3, _, _ := websocket.DefaultDialer.Dial(wsBase+"/ws/ctrl", nil)
	ctrl3 := wsutil.Wrap(cRaw3, protocol.MaxFrameBytes)
	tInitP, _ := protocol.MarshalPayload(protocol.PairInitPayload{
		DeviceID:   "246208752",
		ClientName: "Redmi-K30",
		AuthMode:   protocol.AuthModeTrusted,
		KeyID:      keyID,
	})
	_ = ctrl3.WriteJSON(protocol.Envelope{Type: protocol.TypePairInit, Payload: tInitP})
	var tChEnv protocol.Envelope
	if err := ctrl3.ReadJSON(&tChEnv); err != nil || tChEnv.Type != protocol.TypePairChallenge {
		t.Fatalf("trusted challenge failed: %+v err=%v", tChEnv, err)
	}
	var tCh protocol.PairChallengePayload
	_ = json.Unmarshal(tChEnv.Payload, &tCh)
	if tCh.RequireConfirm {
		t.Fatal("default trusted peer should bypass host confirmation even when agent RequireConfirm=true")
	}
	tAuthP, _ := protocol.MarshalPayload(protocol.PairAuthPayload{
		Proof: protocol.SignTrustChallenge(priv, protocol.TrustDomainAuth, "246208752", tCh.Nonce),
	})
	_ = ctrl3.WriteJSON(protocol.Envelope{Type: protocol.TypePairAuth, Payload: tAuthP})
	var tOK protocol.Envelope
	if err := ctrl3.ReadJSON(&tOK); err != nil || tOK.Type != protocol.TypePairOK {
		t.Fatalf("trusted pair_ok failed: %+v err=%v", tOK, err)
	}
	var tPaired protocol.Envelope
	if err := agentConn.ReadJSON(&tPaired); err != nil || tPaired.Type != protocol.TypePaired {
		t.Fatalf("agent trusted paired failed: %+v err=%v", tPaired, err)
	}
	_ = ctrl3.Close()
	var tUnpair protocol.Envelope
	_ = agentConn.ReadJSON(&tUnpair)

	// 4. Per-peer RequireConfirm=true overrides default skip-confirm and requires host approval.
	setAuth([]protocol.TrustedKeyEntry{{KeyID: keyID, PubKeyHex: pubHex, RequireConfirm: true}}, nil)
	cRaw4, _, _ := websocket.DefaultDialer.Dial(wsBase+"/ws/ctrl", nil)
	ctrl4 := wsutil.Wrap(cRaw4, protocol.MaxFrameBytes)
	_ = ctrl4.WriteJSON(protocol.Envelope{Type: protocol.TypePairInit, Payload: tInitP})
	var c4ChEnv protocol.Envelope
	if err := ctrl4.ReadJSON(&c4ChEnv); err != nil || c4ChEnv.Type != protocol.TypePairChallenge {
		t.Fatalf("trusted confirm challenge failed: %+v err=%v", c4ChEnv, err)
	}
	var c4Ch protocol.PairChallengePayload
	_ = json.Unmarshal(c4ChEnv.Payload, &c4Ch)
	if !c4Ch.RequireConfirm {
		t.Fatal("expected RequireConfirm=true when explicitly enabled for peer")
	}
	c4AuthP, _ := protocol.MarshalPayload(protocol.PairAuthPayload{
		Proof: protocol.SignTrustChallenge(priv, protocol.TrustDomainAuth, "246208752", c4Ch.Nonce),
	})
	_ = ctrl4.WriteJSON(protocol.Envelope{Type: protocol.TypePairAuth, Payload: c4AuthP})
	var confirmEnv protocol.Envelope
	if err := agentConn.ReadJSON(&confirmEnv); err != nil || confirmEnv.Type != protocol.TypePairConfirm {
		t.Fatalf("expected agent pair_confirm when peer RequireConfirm=true, got %+v err=%v", confirmEnv, err)
	}
	decP, _ := protocol.MarshalPayload(protocol.PairDecisionPayload{Allow: true})
	_ = agentConn.WriteJSON(protocol.Envelope{Type: protocol.TypePairDecision, Payload: decP})
	var c4OK protocol.Envelope
	if err := ctrl4.ReadJSON(&c4OK); err != nil || c4OK.Type != protocol.TypePairOK {
		t.Fatalf("trusted confirm pair_ok failed: %+v err=%v", c4OK, err)
	}
	_ = ctrl4.Close()
}

func TestRelayProbeTrustedStatus(t *testing.T) {
	srv := New(Config{})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")

	aRaw, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws/agent", nil)
	if err != nil {
		t.Fatal(err)
	}
	agentConn := wsutil.Wrap(aRaw, protocol.MaxFrameBytes)
	defer agentConn.Close()

	regP, _ := protocol.MarshalPayload(protocol.RegisterPayload{
		DeviceID: "246208752",
		Hostname: "HOST-PC",
		OS:       "windows",
		Arch:     "amd64",
	})
	_ = agentConn.WriteJSON(protocol.Envelope{Type: protocol.TypeRegister, Payload: regP})
	var regResp protocol.Envelope
	if err := agentConn.ReadJSON(&regResp); err != nil || regResp.Type != protocol.TypeRegistered {
		t.Fatalf("register failed: %+v err=%v", regResp, err)
	}

	seed1, _ := protocol.GenerateIdentitySeed()
	priv1, pub1, kid1, _ := protocol.IdentityFromSeedHex(seed1)
	seed2, _ := protocol.GenerateIdentitySeed()
	priv2, _, kid2, _ := protocol.IdentityFromSeedHex(seed2)

	authP, _ := protocol.MarshalPayload(protocol.SetAuthPayload{
		CodeHash:    protocol.ComputeCodeHash("246208752", "ABCD-EFGH"),
		TrustedKeys: []protocol.TrustedKeyEntry{{KeyID: kid1, PubKeyHex: pub1}},
	})
	_ = agentConn.WriteJSON(protocol.Envelope{Type: protocol.TypeSetAuth, Payload: authP})
	var ack protocol.Envelope
	_ = agentConn.ReadJSON(&ack)

	doProbe := func(priv []byte, kid string, ids []string) protocol.ProbeTrustedResp {
		now := time.Now().Unix()
		reqBody, _ := json.Marshal(protocol.ProbeTrustedReq{
			KeyID:     kid,
			Timestamp: now,
			DeviceIDs: ids,
			Sig:       protocol.SignProbeRequest(priv, kid, now, ids),
		})
		resp, err := http.Post(ts.URL+"/api/probe-trusted", "application/json", bytes.NewReader(reqBody))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("unexpected probe status: %d", resp.StatusCode)
		}
		var out protocol.ProbeTrustedResp
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// 1. Whitelisted caller sees online=true, busy=false.
	p1 := doProbe(priv1, kid1, []string{"246208752", "999999999"})
	if len(p1.Statuses) != 2 || !p1.Statuses[0].Trusted || !p1.Statuses[0].Online || p1.Statuses[0].Busy {
		t.Fatalf("expected whitelisted idle device, got %+v", p1.Statuses)
	}
	if p1.Statuses[1].Trusted || p1.Statuses[1].Online {
		t.Fatalf("expected offline device false, got %+v", p1.Statuses[1])
	}

	// 2. Non-whitelisted caller sees online=false (zero information leak).
	p2 := doProbe(priv2, kid2, []string{"246208752"})
	if p2.Statuses[0].Trusted || p2.Statuses[0].Online || p2.Statuses[0].Busy {
		t.Fatalf("untrusted caller should see nothing, got %+v", p2.Statuses[0])
	}

	// 3. Connect controller -> whitelisted caller sees busy=true!
	cRaw, _, _ := websocket.DefaultDialer.Dial(wsBase+"/ws/ctrl", nil)
	ctrlConn := wsutil.Wrap(cRaw, protocol.MaxFrameBytes)
	defer ctrlConn.Close()
	initP, _ := protocol.MarshalPayload(protocol.PairInitPayload{
		DeviceID: "246208752", ClientName: "Phone", AuthMode: protocol.AuthModeTrusted, KeyID: kid1,
	})
	_ = ctrlConn.WriteJSON(protocol.Envelope{Type: protocol.TypePairInit, Payload: initP})
	var chEnv protocol.Envelope
	_ = ctrlConn.ReadJSON(&chEnv)
	var ch protocol.PairChallengePayload
	_ = json.Unmarshal(chEnv.Payload, &ch)
	pa, _ := protocol.MarshalPayload(protocol.PairAuthPayload{
		Proof: protocol.SignTrustChallenge(priv1, protocol.TrustDomainAuth, "246208752", ch.Nonce),
	})
	_ = ctrlConn.WriteJSON(protocol.Envelope{Type: protocol.TypePairAuth, Payload: pa})
	var okEnv protocol.Envelope
	_ = ctrlConn.ReadJSON(&okEnv)

	p3 := doProbe(priv1, kid1, []string{"246208752"})
	if !p3.Statuses[0].Trusted || !p3.Statuses[0].Online || !p3.Statuses[0].Busy {
		t.Fatalf("expected whitelisted busy device, got %+v", p3.Statuses[0])
	}
}
