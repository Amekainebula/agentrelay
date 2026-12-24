package netutil

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRelayTrust(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "{}") }))
	defer ts.Close()
	cert := ts.Certificate()
	pin := fmt.Sprintf("%X", sha256.Sum256(cert.Raw))
	for _, tc := range []struct {
		pin string
		ok  bool
	}{{"", false}, {pin, true}, {strings.Repeat("1", 64), false}, {"oops", false}} {
		got := PingRelay(ts.URL, tc.pin, OutboundOptions{ProxyMode: "direct"})
		if got["ok"] != tc.ok {
			t.Errorf("expected %v got %v", tc.ok, got)
		}
	}
	if _, err := RelayTLS("ws://localhost", pin); err == nil {
		t.Error("pin ignored over plaintext")
	}
	cfg, err := RelayTLS("wss://wrong.invalid", pin)
	if err != nil {
		t.Fatal(err)
	}
	cs := tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
	if err := cfg.VerifyConnection(cs); err == nil {
		t.Fatal("wrong hostname accepted")
	}
	cfg, err = RelayTLS(ts.URL, pin)
	if err != nil {
		t.Fatal(err)
	}
	expired := *cert
	expired.NotAfter = time.Now().Add(-time.Hour)
	cs.PeerCertificates[0] = &expired
	if err := cfg.VerifyConnection(cs); err == nil {
		t.Fatal("expired certificate accepted")
	}
}
func TestEnvironmentKeyBoundToRelay(t *testing.T) {
	t.Setenv("AGENTRELAY_SERVER", "wss://a.test")
	t.Setenv("AGENTRELAY_SERVER_KEY", "demo")
	if EnvServerKey("wss://b.test") != "" || EnvServerKey("wss://a.test") != "demo" {
		t.Fatal("invalid key scope")
	}
}
