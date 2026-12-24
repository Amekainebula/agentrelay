package netutil

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// SameRelay intentionally treats different paths, schemes and ports as distinct.
func SameRelay(a, b string) bool {
	a = strings.TrimRight(strings.TrimSpace(a), "/")
	return a != "" && a == strings.TrimRight(strings.TrimSpace(b), "/")
}

// RelayTLS verifies system trust by default. For private certificates, only a
// separately provisioned leaf fingerprint can replace system trust, never DNS
// identity, server usage or validity checks.
func RelayTLS(server, pin string) (*tls.Config, error) {
	raw := strings.TrimSpace(server)
	if !strings.Contains(raw, "://") {
		raw = "wss://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("中继地址无效")
	}
	switch u.Scheme {
	case "ws", "http":
		if strings.TrimSpace(pin) != "" {
			return nil, errors.New("证书指纹只能用于 WSS 或 HTTPS")
		}
	case "wss", "https":
	default:
		return nil, errors.New("不支持的中继协议")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if strings.TrimSpace(pin) == "" {
		return cfg, nil
	}
	expected, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(pin), ":", ""))
	if err != nil || len(expected) != sha256.Size {
		return nil, errors.New("证书 SHA-256 指纹应为 64 位十六进制，可包含冒号")
	}
	// VerifyConnection below performs the full verification against the explicitly
	// pinned trust anchor. Passing an empty pin never enters this branch.
	cfg.InsecureSkipVerify = true
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("中继未出示证书")
		}
		leaf := cs.PeerCertificates[0]
		if sha256.Sum256(leaf.Raw) != [sha256.Size]byte(expected) {
			return errors.New("中继证书指纹不匹配，请核对服务器证书")
		}
		roots := x509.NewCertPool()
		roots.AddCert(leaf)
		if _, err := leaf.Verify(x509.VerifyOptions{DNSName: u.Hostname(), Roots: roots}); err != nil {
			return fmt.Errorf("中继证书验证失败: %w", err)
		}
		return nil
	}
	return cfg, nil
}

// An environment key is usable only for its named server.
func EnvServerKey(server string) string {
	if SameRelay(server, os.Getenv("AGENTRELAY_SERVER")) {
		return os.Getenv("AGENTRELAY_SERVER_KEY")
	}
	return ""
}
