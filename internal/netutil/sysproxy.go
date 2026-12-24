package netutil

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// parseWindowsProxyServer parses the Windows Registry ProxyServer string.
// Supported forms:
//   - "127.0.0.1:7897"
//   - "http://127.0.0.1:7897"
//   - "http=127.0.0.1:7897;https=127.0.0.1:7897;socks=127.0.0.1:7898"
func parseWindowsProxyServer(raw, targetScheme string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	want := strings.ToLower(strings.TrimSpace(targetScheme))
	switch want {
	case "wss":
		want = "https"
	case "ws":
		want = "http"
	}

	if !strings.Contains(s, "=") {
		return parseProxyURL(s)
	}

	entries := make(map[string]string)
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			entries[k] = v
		}
	}

	pick := func(scheme string) string {
		if v := entries[scheme]; v != "" {
			return v
		}
		return ""
	}

	var chosen string
	var defaultScheme string
	if want == "https" {
		if v := pick("https"); v != "" {
			chosen, defaultScheme = v, "http"
		} else if v := pick("http"); v != "" {
			chosen, defaultScheme = v, "http"
		} else if v := pick("socks"); v != "" {
			chosen, defaultScheme = v, "socks5"
		}
	} else {
		if v := pick("http"); v != "" {
			chosen, defaultScheme = v, "http"
		} else if v := pick("https"); v != "" {
			chosen, defaultScheme = v, "http"
		} else if v := pick("socks"); v != "" {
			chosen, defaultScheme = v, "socks5"
		}
	}
	if chosen == "" {
		return nil, nil
	}
	if !strings.Contains(chosen, "://") {
		chosen = defaultScheme + "://" + chosen
	}
	return parseProxyURL(chosen)
}

// matchesProxyOverride reports whether host should bypass the Windows system proxy.
func matchesProxyOverride(host, override string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return true
	}
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	if strings.TrimSpace(override) == "" {
		return false
	}
	for _, rawRule := range strings.Split(override, ";") {
		rule := strings.ToLower(strings.TrimSpace(rawRule))
		if rule == "" {
			continue
		}
		if rule == "<local>" {
			if !strings.Contains(h, ".") {
				return true
			}
			continue
		}
		// Strip optional scheme or port from Windows override rules (e.g. "http://*.local:8080").
		if idx := strings.Index(rule, "://"); idx >= 0 {
			rule = rule[idx+3:]
		}
		if rh, _, err := net.SplitHostPort(rule); err == nil {
			rule = rh
		}
		if wildcardMatch(rule, h) {
			return true
		}
	}
	return false
}

func wildcardMatch(pattern, s string) bool {
	if pattern == "*" {
		return true
	}
	if !strings.Contains(pattern, "*") {
		return pattern == s
	}
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for i := 1; i < len(parts)-1; i++ {
		idx := strings.Index(s, parts[i])
		if idx < 0 {
			return false
		}
		s = s[idx+len(parts[i]):]
	}
	last := parts[len(parts)-1]
	return strings.HasSuffix(s, last)
}

// defaultProxyFunc resolves proxy settings in "default" mode:
// environment variables take precedence, falling back to OS system proxy.
func defaultProxyFunc(req *http.Request) (*url.URL, error) {
	if u, err := http.ProxyFromEnvironment(req); err != nil || u != nil {
		return u, err
	}
	if req == nil || req.URL == nil {
		return nil, nil
	}
	p, err := lookupSystemProxy(req.URL)
	if err != nil || p == nil || isSOCKS5(p.Scheme) {
		return nil, err
	}
	return p, nil
}
