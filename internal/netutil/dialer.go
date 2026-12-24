package netutil

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// OutboundOptions controls outbound routing, proxy selection, and local socket binding.
// Zero value preserves Go's default behavior (http.ProxyFromEnvironment + OS default interface).
type OutboundOptions struct {
	ProxyMode string // "" or "default" | "direct" | "custom"
	ProxyURL  string // e.g. http://127.0.0.1:7897 or socks5://127.0.0.1:1080
	LocalAddr string // optional local IP or ip:port to bind outbound sockets
}

// NormalizeProxyMode maps empty/unknown modes to "default".
func NormalizeProxyMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "direct":
		return "direct"
	case "custom":
		return "custom"
	default:
		return "default"
	}
}

// Validate checks proxy URL syntax and local bind address format.
func (o OutboundOptions) Validate() error {
	mode := NormalizeProxyMode(o.ProxyMode)
	if mode == "custom" {
		if _, err := parseProxyURL(o.ProxyURL); err != nil {
			return err
		}
	}
	if strings.TrimSpace(o.LocalAddr) != "" {
		if _, err := parseLocalAddr(o.LocalAddr); err != nil {
			return err
		}
	}
	return nil
}

// ConfigureWSDialer applies outbound routing and proxy settings onto a WebSocket dialer.
func ConfigureWSDialer(d *websocket.Dialer, opts OutboundOptions) error {
	base, err := makeBaseDialer(opts.LocalAddr)
	if err != nil {
		return err
	}
	mode := NormalizeProxyMode(opts.ProxyMode)
	switch mode {
	case "direct":
		d.Proxy = nil
		d.NetDialContext = base.DialContext
	case "custom":
		u, err := parseProxyURL(opts.ProxyURL)
		if err != nil {
			return err
		}
		if isSOCKS5(u.Scheme) {
			d.Proxy = nil
			d.NetDialContext = socks5DialContext(u, base)
		} else {
			d.Proxy = http.ProxyURL(u)
			d.NetDialContext = base.DialContext
		}
	default:
		d.Proxy = defaultProxyFunc
		d.NetDialContext = defaultDialContext(base)
	}
	return nil
}

// NewHTTPTransport builds an http.Transport respecting outbound routing and TLS settings.
func NewHTTPTransport(opts OutboundOptions, config *tls.Config) (*http.Transport, error) {
	base, err := makeBaseDialer(opts.LocalAddr)
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{
		TLSClientConfig: config,
	}
	mode := NormalizeProxyMode(opts.ProxyMode)
	switch mode {
	case "direct":
		tr.Proxy = nil
		tr.DialContext = base.DialContext
	case "custom":
		u, err := parseProxyURL(opts.ProxyURL)
		if err != nil {
			return nil, err
		}
		if isSOCKS5(u.Scheme) {
			tr.Proxy = nil
			tr.DialContext = socks5DialContext(u, base)
		} else {
			tr.Proxy = http.ProxyURL(u)
			tr.DialContext = base.DialContext
		}
	default:
		tr.Proxy = defaultProxyFunc
		tr.DialContext = defaultDialContext(base)
	}
	return tr, nil
}

func isSOCKS5(scheme string) bool {
	s := strings.ToLower(scheme)
	return s == "socks5" || s == "socks5h"
}

func parseProxyURL(raw string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("已选择自定义代理，但代理地址为空")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("代理地址格式错误: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" && !isSOCKS5(scheme) {
		return nil, fmt.Errorf("不支持的代理协议 %q（仅支持 http / https / socks5）", u.Scheme)
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("代理地址缺少主机名")
	}
	if portStr := u.Port(); portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("代理端口无效: %s", portStr)
		}
	} else {
		if isSOCKS5(scheme) {
			u.Host = net.JoinHostPort(u.Hostname(), "1080")
		} else if scheme == "https" {
			u.Host = net.JoinHostPort(u.Hostname(), "443")
		} else {
			u.Host = net.JoinHostPort(u.Hostname(), "8080")
		}
	}
	return u, nil
}

func parseLocalAddr(raw string) (net.Addr, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	// Bare IP (e.g. "192.168.1.10") binds port 0 on that interface.
	if ip := net.ParseIP(s); ip != nil {
		return &net.TCPAddr{IP: ip, Port: 0}, nil
	}
	host, portStr, err := net.SplitHostPort(s)
	if err != nil {
		return nil, fmt.Errorf("本机出口绑定地址无效 %q（示例: 192.168.1.10 或 0.0.0.0:0）", s)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil, fmt.Errorf("本机出口绑定 IP 无效: %s", host)
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p < 0 || p > 65535 {
		return nil, fmt.Errorf("本机出口绑定端口无效: %s", portStr)
	}
	return &net.TCPAddr{IP: ip, Port: p}, nil
}

func makeBaseDialer(localAddr string) (*net.Dialer, error) {
	d := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	if strings.TrimSpace(localAddr) != "" {
		addr, err := parseLocalAddr(localAddr)
		if err != nil {
			return nil, err
		}
		d.LocalAddr = addr
	}
	return d, nil
}

// defaultDialContext routes through SOCKS5 when the OS system proxy specifies a
// socks:// endpoint, and falls back to base.DialContext otherwise (HTTP proxies
// are already handled by defaultProxyFunc).
func defaultDialContext(base *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err == nil {
			u := &url.URL{Scheme: "https", Host: addr}
			if envU, envErr := http.ProxyFromEnvironment(&http.Request{URL: u}); envErr == nil && envU == nil {
				if p, _ := lookupSystemProxy(u); p != nil && isSOCKS5(p.Scheme) && !matchesProxyOverride(host, "") {
					return socks5DialContext(p, base)(ctx, network, addr)
				}
			}
		}
		return base.DialContext(ctx, network, addr)
	}
}

// socks5DialContext implements a minimal pure-Go RFC 1928 / RFC 1929 SOCKS5 client dialer.
func socks5DialContext(proxyURL *url.URL, base *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := base.DialContext(ctx, "tcp", proxyURL.Host)
		if err != nil {
			return nil, fmt.Errorf("connect socks5 proxy: %w", err)
		}
		if dl, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(dl)
		} else {
			_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
		}
		ok := false
		defer func() {
			if !ok {
				_ = conn.Close()
			}
		}()

		var user, pass string
		hasAuth := false
		if proxyURL.User != nil {
			user = proxyURL.User.Username()
			pass, _ = proxyURL.User.Password()
			hasAuth = user != "" || pass != ""
		}

		// Method greeting.
		greet := []byte{0x05, 0x01, 0x00}
		if hasAuth {
			greet = []byte{0x05, 0x02, 0x00, 0x02}
		}
		if _, err := conn.Write(greet); err != nil {
			return nil, err
		}
		resp := make([]byte, 2)
		if _, err := io.ReadFull(conn, resp); err != nil {
			return nil, err
		}
		if resp[0] != 0x05 {
			return nil, errors.New("socks5: invalid server version")
		}
		switch resp[1] {
		case 0x00:
			// no auth
		case 0x02:
			if len(user) > 255 || len(pass) > 255 {
				return nil, errors.New("socks5: username/password too long")
			}
			auth := make([]byte, 0, 3+len(user)+len(pass))
			auth = append(auth, 0x01, byte(len(user)))
			auth = append(auth, user...)
			auth = append(auth, byte(len(pass)))
			auth = append(auth, pass...)
			if _, err := conn.Write(auth); err != nil {
				return nil, err
			}
			aresp := make([]byte, 2)
			if _, err := io.ReadFull(conn, aresp); err != nil {
				return nil, err
			}
			if aresp[1] != 0x00 {
				return nil, errors.New("socks5: authentication failed")
			}
		default:
			return nil, fmt.Errorf("socks5: unsupported auth method 0x%02x", resp[1])
		}

		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("socks5: invalid target port %q", portStr)
		}

		req := []byte{0x05, 0x01, 0x00}
		if ip := net.ParseIP(host); ip != nil {
			if ip4 := ip.To4(); ip4 != nil {
				req = append(req, 0x01)
				req = append(req, ip4...)
			} else {
				req = append(req, 0x04)
				req = append(req, ip.To16()...)
			}
		} else {
			if len(host) > 255 {
				return nil, errors.New("socks5: hostname too long")
			}
			req = append(req, 0x03, byte(len(host)))
			req = append(req, host...)
		}
		var pb [2]byte
		binary.BigEndian.PutUint16(pb[:], uint16(port))
		req = append(req, pb[:]...)
		if _, err := conn.Write(req); err != nil {
			return nil, err
		}

		hdr := make([]byte, 4)
		if _, err := io.ReadFull(conn, hdr); err != nil {
			return nil, err
		}
		if hdr[0] != 0x05 || hdr[1] != 0x00 {
			return nil, fmt.Errorf("socks5: connect rejected (code=0x%02x)", hdr[1])
		}
		var skip int
		switch hdr[3] {
		case 0x01:
			skip = 4 + 2
		case 0x04:
			skip = 16 + 2
		case 0x03:
			var n [1]byte
			if _, err := io.ReadFull(conn, n[:]); err != nil {
				return nil, err
			}
			skip = int(n[0]) + 2
		default:
			return nil, errors.New("socks5: unknown bound address type")
		}
		if _, err := io.CopyN(io.Discard, conn, int64(skip)); err != nil {
			return nil, err
		}
		_ = conn.SetDeadline(time.Time{})
		ok = true
		return conn, nil
	}
}
