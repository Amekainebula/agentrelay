package netutil

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

func TestValidateOutboundOptions(t *testing.T) {
	if err := (OutboundOptions{}).Validate(); err != nil {
		t.Fatalf("default options should be valid: %v", err)
	}
	if err := (OutboundOptions{ProxyMode: "direct"}).Validate(); err != nil {
		t.Fatalf("direct mode should be valid: %v", err)
	}
	if err := (OutboundOptions{ProxyMode: "custom", ProxyURL: "http://127.0.0.1:7897"}).Validate(); err != nil {
		t.Fatalf("http proxy should be valid: %v", err)
	}
	if err := (OutboundOptions{ProxyMode: "custom", ProxyURL: "socks5://127.0.0.1:1080"}).Validate(); err != nil {
		t.Fatalf("socks5 proxy should be valid: %v", err)
	}
	if err := (OutboundOptions{ProxyMode: "custom", ProxyURL: ""}).Validate(); err == nil {
		t.Fatal("empty custom proxy URL should fail")
	}
	if err := (OutboundOptions{ProxyMode: "custom", ProxyURL: "ftp://127.0.0.1:21"}).Validate(); err == nil {
		t.Fatal("unsupported proxy scheme should fail")
	}
	if err := (OutboundOptions{ProxyMode: "custom", ProxyURL: "http://127.0.0.1:99999"}).Validate(); err == nil {
		t.Fatal("out-of-range port should fail")
	}
	if err := (OutboundOptions{LocalAddr: "127.0.0.1"}).Validate(); err != nil {
		t.Fatalf("bare IP local addr should be valid: %v", err)
	}
	if err := (OutboundOptions{LocalAddr: "not-an-ip"}).Validate(); err == nil {
		t.Fatal("invalid local addr should fail")
	}
}

func TestSOCKS5DialerRoundTrip(t *testing.T) {
	// Target echo server.
	targetLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer targetLn.Close()
	go func() {
		c, err := targetLn.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = io.Copy(c, c)
	}()

	// Minimal fake SOCKS5 server (no-auth CONNECT IPv4).
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxyLn.Close()
	go func() {
		c, err := proxyLn.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 32)
		if _, err := io.ReadFull(c, buf[:3]); err != nil {
			return
		}
		_, _ = c.Write([]byte{0x05, 0x00})
		hdr := make([]byte, 10)
		if _, err := io.ReadFull(c, hdr); err != nil {
			return
		}
		up, err := net.Dial("tcp", targetLn.Addr().String())
		if err != nil {
			return
		}
		defer up.Close()
		_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
		go io.Copy(up, c)
		_, _ = io.Copy(c, up)
	}()

	tr, err := NewHTTPTransport(OutboundOptions{
		ProxyMode: "custom",
		ProxyURL:  "socks5://" + proxyLn.Addr().String(),
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := tr.DialContext(ctx, "tcp", targetLn.Addr().String())
	if err != nil {
		t.Fatalf("socks5 dial failed: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	if string(reply) != "ping" {
		t.Fatalf("expected echo 'ping', got %q", string(reply))
	}
}
