package relay

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/protocol"
	"agentrelay/internal/wsutil"
)

const (
	maxFailedAttemptsPerDevice = 5
	deviceLockDuration         = 60 * time.Second
	maxPairAttemptsPerIPPerMin = 15
	confirmTimeout             = 30 * time.Second
	handshakeTimeout           = 15 * time.Second
)

// Config configures the relay server.
type Config struct {
	ServerKey string
	Logger    *log.Logger
}

// Server brokers pairing and forwards messages between agents and controllers.
type Server struct {
	cfg      Config
	upgrader websocket.Upgrader
	log      *log.Logger

	mu        sync.RWMutex
	devices   map[string]*deviceSession
	ipHits    map[string][]time.Time
	probeHits map[string][]time.Time
}

type deviceSession struct {
	id             string
	hostname       string
	os             string
	arch           string
	requireConfirm bool
	conn           *wsutil.Conn
	done           chan struct{}

	mu          sync.Mutex
	codeHash    string
	trustedKeys map[string]protocol.TrustedKeyEntry // keyID -> trusted key entry
	bindTokens  map[string]protocol.BindTokenAuth
	failed      int
	lockedTill  time.Time
	ctrl        *controllerSession
	pending     chan protocol.PairDecisionPayload
}

type controllerSession struct {
	conn       *wsutil.Conn
	deviceID   string
	clientName string
	remoteAddr string
	done       chan struct{}
}

// New creates a new relay Server.
func New(cfg Config) *Server {
	l := cfg.Logger
	if l == nil {
		l = log.Default()
	}
	return &Server{
		cfg: cfg,
		log: l,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  64 * 1024,
			WriteBufferSize: 64 * 1024,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
		devices:   make(map[string]*deviceSession),
		ipHits:    make(map[string][]time.Time),
		probeHits: make(map[string][]time.Time),
	}
}

// Handler returns the HTTP mux for the relay server.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/probe-trusted", s.handleProbeTrusted)
	mux.HandleFunc("/ws/agent", s.handleAgentWS)
	mux.HandleFunc("/ws/ctrl", s.handleCtrlWS)
	return mux
}

const maxProbeAttemptsPerIPPerMin = 60

func (s *Server) allowProbeAttempt(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-1 * time.Minute)
	s.mu.Lock()
	defer s.mu.Unlock()
	hits := s.probeHits[ip]
	kept := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= maxProbeAttemptsPerIPPerMin {
		s.probeHits[ip] = kept
		return false
	}
	kept = append(kept, now)
	s.probeHits[ip] = kept
	return true
}

func (s *Server) handleProbeTrusted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ip := clientIP(r)
	if !s.allowProbeAttempt(ip) {
		http.Error(w, "too many probe requests, slow down", http.StatusTooManyRequests)
		return
	}
	var req protocol.ProbeTrustedReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		http.Error(w, "invalid probe payload", http.StatusBadRequest)
		return
	}
	if !s.checkServerKey(req.ServerKey) {
		http.Error(w, "invalid server key", http.StatusForbidden)
		return
	}
	now := time.Now().Unix()
	if req.Timestamp < now-90 || req.Timestamp > now+90 {
		http.Error(w, "probe timestamp expired", http.StatusBadRequest)
		return
	}
	keyID := strings.ToLower(strings.TrimSpace(req.KeyID))
	if len(keyID) != 16 || len(req.DeviceIDs) == 0 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(protocol.ProbeTrustedResp{Statuses: []protocol.ProbeDeviceStatus{}})
		return
	}
	if len(req.DeviceIDs) > 30 {
		req.DeviceIDs = req.DeviceIDs[:30]
	}
	normIDs := make([]string, 0, len(req.DeviceIDs))
	for _, raw := range req.DeviceIDs {
		normIDs = append(normIDs, protocol.NormalizeDeviceID(raw))
	}

	statuses := make([]protocol.ProbeDeviceStatus, 0, len(normIDs))
	for _, id := range normIDs {
		st := protocol.ProbeDeviceStatus{DeviceID: id}
		if id != "" {
			s.mu.RLock()
			dev := s.devices[id]
			s.mu.RUnlock()
			if dev != nil {
				dev.mu.Lock()
				tk, ok := dev.trustedKeys[keyID]
				busy := dev.ctrl != nil || dev.pending != nil
				dev.mu.Unlock()
				if ok && tk.PubKeyHex != "" && protocol.VerifyProbeRequest(tk.PubKeyHex, keyID, req.Timestamp, normIDs, req.Sig) {
					st.Trusted = true
					st.Online = true
					st.Busy = busy
					st.Hostname = dev.hostname
					st.OS = dev.os
				}
			}
		}
		statuses = append(statuses, st)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(protocol.ProbeTrustedResp{Statuses: statuses})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	online := len(s.devices)
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":         "ok",
		"online_devices": online,
		"version":        protocol.Version,
	})
}

func (s *Server) checkServerKey(provided string) bool {
	if s.cfg.ServerKey == "" {
		return true
	}
	if len(provided) != len(s.cfg.ServerKey) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(s.cfg.ServerKey)) == 1
}

func (s *Server) allowIPAttempt(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-1 * time.Minute)
	s.mu.Lock()
	defer s.mu.Unlock()
	hits := s.ipHits[ip]
	kept := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= maxPairAttemptsPerIPPerMin {
		s.ipHits[ip] = kept
		return false
	}
	kept = append(kept, now)
	s.ipHits[ip] = kept
	return true
}

func (s *Server) allocDeviceIDLocked(preferred string) (string, error) {
	norm := protocol.NormalizeDeviceID(preferred)
	if len(norm) == 9 {
		if _, exists := s.devices[norm]; !exists {
			return norm, nil
		}
	}
	for i := 0; i < 64; i++ {
		id, err := protocol.GenerateDeviceID()
		if err != nil {
			return "", err
		}
		if _, exists := s.devices[id]; !exists {
			return id, nil
		}
	}
	return "", errors.New("failed to allocate unique device id")
}

func (s *Server) handleAgentWS(w http.ResponseWriter, r *http.Request) {
	raw, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn := wsutil.Wrap(raw, protocol.MaxFrameBytes)
	defer conn.Close()

	// Expect initial register message.
	var env protocol.Envelope
	if err := conn.ReadJSON(&env); err != nil {
		return
	}
	if env.Type != protocol.TypeRegister {
		_ = sendErr(conn, "", "expected register message")
		return
	}
	var reg protocol.RegisterPayload
	if err := json.Unmarshal(env.Payload, &reg); err != nil {
		_ = sendErr(conn, "", "invalid register payload")
		return
	}
	if !s.checkServerKey(reg.ServerKey) {
		_ = sendErr(conn, "", "invalid server key")
		return
	}

	s.mu.Lock()
	deviceID, err := s.allocDeviceIDLocked(reg.DeviceID)
	if err != nil {
		s.mu.Unlock()
		_ = sendErr(conn, "", "failed to allocate device id")
		return
	}
	dev := &deviceSession{
		id:             deviceID,
		hostname:       reg.Hostname,
		os:             reg.OS,
		arch:           reg.Arch,
		requireConfirm: reg.RequireConfirm,
		conn:           conn,
		done:           make(chan struct{}),
	}
	s.devices[deviceID] = dev
	s.mu.Unlock()

	defer func() {
		close(dev.done)
		s.unregisterDevice(dev)
	}()

	conn.StartPinger(dev.done)

	regPayload, _ := protocol.MarshalPayload(protocol.RegisteredPayload{
		DeviceID:     deviceID,
		Version:      protocol.Version,
		BinaryFrames: true,
	})
	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypeRegistered,
		Payload: regPayload,
	}); err != nil {
		return
	}
	s.log.Printf("[agent] online id=%s host=%s os=%s/%s addr=%s confirm=%v",
		deviceID, reg.Hostname, reg.OS, reg.Arch, clientIP(r), reg.RequireConfirm)

	for {
		msgType, raw, err := conn.ReadMessage()
		if err != nil {
			s.log.Printf("[agent] offline id=%s err=%v", deviceID, err)
			return
		}
		if msgType == websocket.BinaryMessage {
			dev.mu.Lock()
			ctrl := dev.ctrl
			dev.mu.Unlock()
			if ctrl != nil {
				_ = ctrl.conn.WriteBinary(raw)
			}
			continue
		}
		var msg protocol.Envelope
		if err := json.Unmarshal(raw, &msg); err != nil {
			s.log.Printf("[agent] offline id=%s err=%v", deviceID, err)
			return
		}
		switch msg.Type {
		case protocol.TypeSetAuth:
			var p protocol.SetAuthPayload
			if err := json.Unmarshal(msg.Payload, &p); err != nil || len(p.CodeHash) != 64 {
				_ = sendErr(conn, msg.ID, "invalid code hash")
				continue
			}
			newHash := strings.ToLower(p.CodeHash)
			tkeys := make(map[string]protocol.TrustedKeyEntry, len(p.TrustedKeys))
			for _, tk := range p.TrustedKeys {
				kid := strings.ToLower(strings.TrimSpace(tk.KeyID))
				pub := strings.ToLower(strings.TrimSpace(tk.PubKeyHex))
				if derived, derr := protocol.KeyIDFromPubKeyHex(pub); derr == nil && derived == kid {
					tkeys[kid] = protocol.TrustedKeyEntry{
						KeyID:          kid,
						PubKeyHex:      pub,
						RequireConfirm: tk.RequireConfirm,
					}
				}
			}
			nowUnix := time.Now().Unix()
			btoks := make(map[string]protocol.BindTokenAuth, len(p.BindTokens))
			for _, bt := range p.BindTokens {
				if bt.BindID != "" && len(bt.TokenHash) == 64 && bt.ExpiresUnix > nowUnix && len(btoks) < 10 {
					bt.TokenHash = strings.ToLower(bt.TokenHash)
					btoks[bt.BindID] = bt
				}
			}
			dev.mu.Lock()
			if dev.codeHash != newHash {
				dev.codeHash = newHash
				dev.failed = 0
				dev.lockedTill = time.Time{}
			}
			dev.trustedKeys = tkeys
			dev.bindTokens = btoks
			dev.mu.Unlock()
			_ = conn.WriteJSON(protocol.Envelope{Type: protocol.TypeAuthUpdated, ID: msg.ID})
			s.log.Printf("[agent] auth updated id=%s trusted=%d bind=%d", deviceID, len(tkeys), len(btoks))

		case protocol.TypeKick:
			s.kickController(dev, "disconnected by target user")

		case protocol.TypePairDecision:
			var dec protocol.PairDecisionPayload
			if err := json.Unmarshal(msg.Payload, &dec); err != nil {
				continue
			}
			dev.mu.Lock()
			ch := dev.pending
			dev.mu.Unlock()
			if ch != nil {
				select {
				case ch <- dec:
				default:
				}
			}

		case protocol.TypeResp:
			dev.mu.Lock()
			ctrl := dev.ctrl
			dev.mu.Unlock()
			if ctrl != nil {
				_ = ctrl.conn.WriteJSON(msg)
			}
		}
	}
}

func (s *Server) unregisterDevice(dev *deviceSession) {
	s.mu.Lock()
	if cur, ok := s.devices[dev.id]; ok && cur == dev {
		delete(s.devices, dev.id)
	}
	s.mu.Unlock()

	s.kickController(dev, "target device went offline")
}

func (s *Server) kickController(dev *deviceSession, reason string) {
	dev.mu.Lock()
	ctrl := dev.ctrl
	dev.ctrl = nil
	dev.mu.Unlock()
	if ctrl != nil {
		_ = ctrl.conn.WriteJSON(protocol.Envelope{
			Type:  protocol.TypeUnpaired,
			Error: reason,
		})
		_ = ctrl.conn.Close()
		_ = dev.conn.WriteJSON(protocol.Envelope{
			Type:  protocol.TypeUnpaired,
			Error: reason,
		})
	}
}

func (s *Server) handleCtrlWS(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	raw, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn := wsutil.Wrap(raw, protocol.MaxFrameBytes)
	defer conn.Close()

	// Step 1: pair_init
	var initEnv protocol.Envelope
	if err := conn.ReadJSON(&initEnv); err != nil {
		return
	}
	if initEnv.Type != protocol.TypePairInit {
		_ = sendErr(conn, "", "expected pair_init message")
		return
	}
	var initPayload protocol.PairInitPayload
	if err := json.Unmarshal(initEnv.Payload, &initPayload); err != nil {
		_ = sendErr(conn, "", "invalid pair_init payload")
		return
	}
	if !s.checkServerKey(initPayload.ServerKey) {
		_ = sendErr(conn, "", "invalid server key")
		return
	}
	if !s.allowIPAttempt(ip) {
		_ = sendErr(conn, "", "too many pairing attempts from your IP; try again in a minute")
		return
	}
	deviceID := protocol.NormalizeDeviceID(initPayload.DeviceID)
	if err := protocol.ValidateDeviceID(deviceID); err != nil {
		_ = sendErr(conn, "", "invalid pairing ID")
		return
	}

	s.mu.RLock()
	dev, ok := s.devices[deviceID]
	s.mu.RUnlock()
	if !ok {
		_ = sendErr(conn, "", "target device is offline or pairing ID not found")
		return
	}

	authMode := strings.ToLower(strings.TrimSpace(initPayload.AuthMode))
	if authMode != protocol.AuthModeCode && authMode != protocol.AuthModeTrusted && authMode != protocol.AuthModeBind {
		_ = sendErr(conn, "", "unsupported auth mode")
		return
	}
	reqKeyID := strings.ToLower(strings.TrimSpace(initPayload.KeyID))
	reqPubHex := strings.ToLower(strings.TrimSpace(initPayload.PubKeyHex))

	dev.mu.Lock()
	if !dev.lockedTill.IsZero() && time.Now().Before(dev.lockedTill) {
		rem := int(time.Until(dev.lockedTill).Seconds()) + 1
		dev.mu.Unlock()
		_ = sendErr(conn, "", "device temporarily locked due to failed attempts; retry in "+itoa(rem)+"s")
		return
	}
	if dev.codeHash == "" {
		dev.mu.Unlock()
		_ = sendErr(conn, "", "target device is not ready yet")
		return
	}
	if dev.ctrl != nil {
		dev.mu.Unlock()
		_ = sendErr(conn, "", "target device already has an active controller session")
		return
	}
	var trustedEntry protocol.TrustedKeyEntry
	var bindMayConfirm bool
	if authMode == protocol.AuthModeTrusted {
		var ok bool
		trustedEntry, ok = dev.trustedKeys[reqKeyID]
		if !ok || trustedEntry.PubKeyHex == "" {
			dev.mu.Unlock()
			_ = sendErr(conn, "", "device is not in target whitelist or has been revoked")
			s.log.Printf("[pair] untrusted key id=%s ip=%s key=%s", deviceID, ip, reqKeyID)
			return
		}
	} else if authMode == protocol.AuthModeBind {
		derived, derr := protocol.KeyIDFromPubKeyHex(reqPubHex)
		if derr != nil || derived != reqKeyID {
			dev.mu.Unlock()
			_ = sendErr(conn, "", "invalid controller identity key for binding")
			return
		}
		hasValidBind := false
		nowUnix := time.Now().Unix()
		for _, bt := range dev.bindTokens {
			if bt.ExpiresUnix > nowUnix {
				hasValidBind = true
				bindMayConfirm = bindMayConfirm || bt.RequireConfirm
			}
		}
		if !hasValidBind {
			dev.mu.Unlock()
			_ = sendErr(conn, "", "binding token expired or already used")
			return
		}
	}
	devRequireConfirm := dev.requireConfirm
	dev.mu.Unlock()

	// Step 2: challenge nonce
	nonce, err := protocol.GenerateNonce(24)
	if err != nil {
		_ = sendErr(conn, "", "internal error generating challenge")
		return
	}
	// Whitelisted devices bypass host confirmation by default (RequireConfirm=false).
	needConfirm := bindMayConfirm || (devRequireConfirm && authMode == protocol.AuthModeCode)
	if authMode == protocol.AuthModeTrusted {
		needConfirm = trustedEntry.RequireConfirm
	}
	chPayload, _ := protocol.MarshalPayload(protocol.PairChallengePayload{
		RequireConfirm: needConfirm,
		DeviceID:       deviceID,
		Nonce:          nonce,
		AuthMode:       authMode,
	})
	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypePairChallenge,
		Payload: chPayload,
	}); err != nil {
		return
	}

	// Step 3: verify proof (code HMAC, Ed25519 trusted challenge, or single-use bind token + Ed25519)
	var authEnv protocol.Envelope
	if err := conn.ReadJSON(&authEnv); err != nil {
		return
	}
	if authEnv.Type != protocol.TypePairAuth {
		_ = sendErr(conn, "", "expected pair_auth message")
		return
	}
	var authPayload protocol.PairAuthPayload
	if err := json.Unmarshal(authEnv.Payload, &authPayload); err != nil {
		_ = sendErr(conn, "", "invalid pair_auth payload")
		return
	}

	var matchedBindID string
	var verifiedKeyID, verifiedPubHex, verifiedPeerSig string

	dev.mu.Lock()
	if !dev.lockedTill.IsZero() && time.Now().Before(dev.lockedTill) {
		dev.mu.Unlock()
		_ = sendErr(conn, "", "device temporarily locked due to failed attempts")
		return
	}
	valid := false
	switch authMode {
	case protocol.AuthModeTrusted:
		curEntry, ok := dev.trustedKeys[reqKeyID]
		if ok && curEntry.PubKeyHex != "" && protocol.VerifyTrustChallenge(curEntry.PubKeyHex, protocol.TrustDomainAuth, deviceID, nonce, authPayload.Proof) {
			valid = true
			needConfirm = curEntry.RequireConfirm
			verifiedKeyID = reqKeyID
			verifiedPubHex = curEntry.PubKeyHex
			verifiedPeerSig = strings.ToLower(strings.TrimSpace(authPayload.Proof))
		}
	case protocol.AuthModeBind:
		nowUnix := time.Now().Unix()
		for bid, bt := range dev.bindTokens {
			if bt.ExpiresUnix <= nowUnix {
				delete(dev.bindTokens, bid)
				continue
			}
			if protocol.VerifyAuthProof(bt.TokenHash, nonce, authPayload.Proof) &&
				protocol.VerifyTrustChallenge(reqPubHex, protocol.TrustDomainBind, deviceID, nonce, authPayload.PeerSig) {
				valid = true
				matchedBindID = bid
				needConfirm = bt.RequireConfirm
				verifiedKeyID = reqKeyID
				verifiedPubHex = reqPubHex
				verifiedPeerSig = strings.ToLower(strings.TrimSpace(authPayload.PeerSig))
				// Consume single-use bind token atomically.
				delete(dev.bindTokens, bid)
				break
			}
		}
	default:
		if protocol.VerifyAuthProof(dev.codeHash, nonce, authPayload.Proof) {
			valid = true
			if reqPubHex != "" && authPayload.PeerSig != "" {
				if derived, derr := protocol.KeyIDFromPubKeyHex(reqPubHex); derr == nil &&
					protocol.VerifyTrustChallenge(reqPubHex, protocol.TrustDomainPeer, deviceID, nonce, authPayload.PeerSig) {
					verifiedKeyID = derived
					verifiedPubHex = reqPubHex
					verifiedPeerSig = strings.ToLower(strings.TrimSpace(authPayload.PeerSig))
				}
			}
		}
	}
	if !valid {
		dev.failed++
		attempts := dev.failed
		locked := false
		if dev.failed >= maxFailedAttemptsPerDevice {
			dev.lockedTill = time.Now().Add(deviceLockDuration)
			dev.failed = 0
			locked = true
		}
		dev.mu.Unlock()
		failPayload, _ := protocol.MarshalPayload(protocol.AuthFailedPayload{
			RemoteAddr: ip,
			Attempts:   attempts,
			Locked:     locked,
		})
		_ = dev.conn.WriteJSON(protocol.Envelope{
			Type:    protocol.TypeAuthFailed,
			Payload: failPayload,
		})
		if locked {
			_ = sendErr(conn, "", "authentication failed; device locked for 60s")
		} else if authMode == protocol.AuthModeBind {
			_ = sendErr(conn, "", "invalid or expired binding code")
		} else if authMode == protocol.AuthModeTrusted {
			_ = sendErr(conn, "", "trusted device signature verification failed")
		} else {
			_ = sendErr(conn, "", "invalid access code")
		}
		s.log.Printf("[pair] failed id=%s mode=%q ip=%s attempts=%d locked=%v", deviceID, authMode, ip, attempts, locked)
		return
	}
	dev.failed = 0
	if dev.ctrl != nil {
		dev.mu.Unlock()
		_ = sendErr(conn, "", "target device already has an active controller session")
		return
	}
	if dev.pending != nil {
		dev.mu.Unlock()
		_ = sendErr(conn, "", "another pairing confirmation is pending on target device")
		return
	}

	var decisionCh chan protocol.PairDecisionPayload
	if needConfirm {
		decisionCh = make(chan protocol.PairDecisionPayload, 1)
		dev.pending = decisionCh
	}
	dev.mu.Unlock()

	clientName := strings.TrimSpace(initPayload.ClientName)
	if clientName == "" {
		clientName = "controller"
	}

	// Step 4: optional interactive confirmation on target machine
	if decisionCh != nil {
		confirmPayload, _ := protocol.MarshalPayload(protocol.PairConfirmPayload{AuthMode: authMode, KeyID: verifiedKeyID, BindID: matchedBindID,
			ClientName: clientName,
			RemoteAddr: ip,
		})
		_ = dev.conn.WriteJSON(protocol.Envelope{
			Type:    protocol.TypePairConfirm,
			Payload: confirmPayload,
		})
		select {
		case dec := <-decisionCh:
			dev.mu.Lock()
			dev.pending = nil
			dev.mu.Unlock()
			if !dec.Allow {
				msg := "pairing rejected by target user"
				if dec.Note != "" {
					msg += ": " + dec.Note
				}
				_ = sendErr(conn, "", msg)
				s.log.Printf("[pair] rejected id=%s ip=%s client=%s", deviceID, ip, clientName)
				return
			}
		case <-time.After(confirmTimeout):
			dev.mu.Lock()
			dev.pending = nil
			dev.mu.Unlock()
			_ = sendErr(conn, "", "pairing confirmation timed out on target device")
			return
		case <-dev.done:
			return
		}
	}

	ctrl := &controllerSession{
		conn:       conn,
		deviceID:   deviceID,
		clientName: clientName,
		remoteAddr: ip,
		done:       make(chan struct{}),
	}

	dev.mu.Lock()
	if dev.ctrl != nil {
		dev.mu.Unlock()
		_ = sendErr(conn, "", "target device already paired")
		return
	}
	dev.ctrl = ctrl
	dev.mu.Unlock()

	defer func() {
		close(ctrl.done)
		dev.mu.Lock()
		if dev.ctrl == ctrl {
			dev.ctrl = nil
			_ = dev.conn.WriteJSON(protocol.Envelope{
				Type:  protocol.TypeUnpaired,
				Error: "controller disconnected",
			})
		}
		dev.mu.Unlock()
		s.log.Printf("[pair] ended id=%s ip=%s client=%s", deviceID, ip, clientName)
	}()

	conn.StartPinger(ctrl.done)

	okPayload, _ := protocol.MarshalPayload(protocol.PairOKPayload{
		DeviceID:     deviceID,
		Hostname:     dev.hostname,
		OS:           dev.os,
		Arch:         dev.arch,
		BinaryFrames: true,
		AuthMode:     authMode,
	})
	if err := conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypePairOK,
		Payload: okPayload,
	}); err != nil {
		return
	}

	pairedPayload, _ := protocol.MarshalPayload(protocol.PairedPayload{
		ClientName: clientName,
		RemoteAddr: ip,
		AuthMode:   authMode,
		KeyID:      verifiedKeyID,
		PubKeyHex:  verifiedPubHex,
		Nonce:      nonce,
		PeerSig:    verifiedPeerSig,
		BindID:     matchedBindID,
	})
	_ = dev.conn.WriteJSON(protocol.Envelope{
		Type:    protocol.TypePaired,
		Payload: pairedPayload,
	})
	s.log.Printf("[pair] connected id=%s mode=%q ip=%s client=%s key=%s", deviceID, authMode, ip, clientName, verifiedKeyID)

	// Step 5: forward requests/cancels/binary frames to agent
	for {
		msgType, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if msgType == websocket.BinaryMessage {
			if err := dev.conn.WriteBinary(raw); err != nil {
				_ = sendErr(conn, "", "failed to forward to target device")
				return
			}
			continue
		}
		var msg protocol.Envelope
		if err := json.Unmarshal(raw, &msg); err != nil {
			return
		}
		switch msg.Type {
		case protocol.TypeReq, protocol.TypeCancel:
			if err := dev.conn.WriteJSON(msg); err != nil {
				_ = sendErr(conn, msg.ID, "failed to forward to target device")
				return
			}
		}
	}
}

func sendErr(conn *wsutil.Conn, id, msg string) error {
	return conn.WriteJSON(protocol.Envelope{
		Type:  protocol.TypeError,
		ID:    id,
		Error: msg,
	})
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if p := strings.TrimSpace(parts[0]); p != "" {
			return p
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
