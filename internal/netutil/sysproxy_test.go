package netutil

import "testing"

func TestParseWindowsProxyServer(t *testing.T) {
	cases := []struct {
		raw    string
		scheme string
		want   string
	}{
		{"127.0.0.1:7897", "https", "http://127.0.0.1:7897"},
		{"127.0.0.1:7897", "wss", "http://127.0.0.1:7897"},
		{"http://127.0.0.1:7897", "https", "http://127.0.0.1:7897"},
		{"http=127.0.0.1:7897;https=127.0.0.1:7898", "https", "http://127.0.0.1:7898"},
		{"http=127.0.0.1:7897;https=127.0.0.1:7898", "http", "http://127.0.0.1:7897"},
		{"socks=127.0.0.1:1080", "wss", "socks5://127.0.0.1:1080"},
		{"http=127.0.0.1:7897;socks=127.0.0.1:1080", "wss", "http://127.0.0.1:7897"},
		{"", "https", ""},
	}
	for _, tc := range cases {
		u, err := parseWindowsProxyServer(tc.raw, tc.scheme)
		if err != nil {
			t.Fatalf("parseWindowsProxyServer(%q, %q) err=%v", tc.raw, tc.scheme, err)
		}
		got := ""
		if u != nil {
			got = u.String()
		}
		if got != tc.want {
			t.Fatalf("parseWindowsProxyServer(%q, %q) = %q, want %q", tc.raw, tc.scheme, got, tc.want)
		}
	}
}

func TestMatchesProxyOverride(t *testing.T) {
	override := "localhost;127.*;10.*;192.168.*;*.corp.local;<local>"
	shouldBypass := []string{"localhost", "127.0.0.1", "::1", "10.0.0.5", "192.168.1.20", "git.corp.local", "intranet"}
	for _, h := range shouldBypass {
		if !matchesProxyOverride(h, override) {
			t.Fatalf("expected %q to bypass override %q", h, override)
		}
	}
	shouldProxy := []string{"example.com", "8.8.8.8", "corp.local.example.com"}
	for _, h := range shouldProxy {
		if matchesProxyOverride(h, override) {
			t.Fatalf("expected %q NOT to bypass override %q", h, override)
		}
	}
}
