package gui

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"

	"agentrelay/internal/netutil"
	"agentrelay/internal/protocol"
)

const handoffTTL = 10 * time.Minute

// Only the local desktop holds the code. Issue one proof for one relay challenge.
type handoff struct {
	token, server, id, code string
	until                   time.Time
	expiry                  *time.Timer
}

func (a *App) revokeLocked() {
	if a.grant != nil {
		a.grant.expiry.Stop()
		a.grant = nil
	}
}
func (a *App) handleGrant(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	if r.URL.Path == "/api/mcp/revoke" {
		a.mu.Lock()
		a.revokeLocked()
		a.mu.Unlock()
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	var in struct{ Server, ID, Code string }
	addr, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if addr == nil || !addr.IP.IsLoopback() || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		writeJSON(w, 400, map[string]string{"error": "请在本机窗口生成授权"})
		return
	}
	in.ID = protocol.NormalizeDeviceID(in.ID)
	in.Code = protocol.NormalizeAccessCode(in.Code)
	if _, err := netutil.RelayTLS(in.Server, ""); err != nil || protocol.ValidateDeviceID(in.ID) != nil || len(in.Code) < 4 || len(in.Code) > protocol.AccessCodeLength {
		writeJSON(w, 400, map[string]string{"error": "请检查中继地址并填写完整配对信息"})
		return
	}
	token, err := protocol.GenerateNonce(32)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.revokeLocked()
	g := &handoff{token: token, server: in.Server, id: in.ID, code: in.Code, until: time.Now().Add(handoffTTL)}
	a.grant = g
	g.expiry = time.AfterFunc(handoffTTL, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.grant == g {
			a.revokeLocked()
		}
	})
	writeJSON(w, 200, map[string]string{"authorization": fmt.Sprintf("%d:%s", addr.Port, token)})
}
func (a *App) handleRedeem(w http.ResponseWriter, r *http.Request) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	var in struct{ Server, Nonce string }
	if r.Method != "POST" || !net.ParseIP(host).IsLoopback() || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		w.WriteHeader(403)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	g := a.grant
	if g == nil || !time.Now().Before(g.until) || !netutil.SameRelay(g.server, in.Server) || subtle.ConstantTimeCompare([]byte(g.token), []byte(r.Header.Get("X-AgentRelay-Grant"))) != 1 {
		w.WriteHeader(403)
		return
	}
	if in.Nonce == "" {
		writeJSON(w, 200, map[string]string{"id": g.id})
		return
	}
	a.revokeLocked()
	proof := protocol.ComputeAuthProof(protocol.ComputeCodeHash(g.id, g.code), in.Nonce)
	writeJSON(w, 200, map[string]string{"proof": proof})
}
