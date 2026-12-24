package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"flag"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"time"

	"agentrelay/internal/relay"
)

func main() {
	addr := flag.String("addr", ":9443", "listen address (e.g. :9443 or 127.0.0.1:8080)")
	serverKey := flag.String("server-key", os.Getenv("AGENTRELAY_SERVER_KEY"), "optional shared key required for agent/ctrl")
	tlsCert := flag.String("tls-cert", "", "path to TLS certificate PEM")
	tlsKey := flag.String("tls-key", "", "path to TLS private key PEM")
	selfSignedIP := flag.String("self-signed-ip", "", "generate an in-memory self-signed TLS cert for this IP/host")
	flag.Parse()

	srv := relay.New(relay.Config{
		ServerKey: *serverKey,
		Logger:    log.New(os.Stdout, "", log.LstdFlags),
	})

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	if *tlsCert != "" && *tlsKey != "" {
		log.Printf("agentrelay relay-server listening with TLS on %s", *addr)
		log.Fatal(httpSrv.ListenAndServeTLS(*tlsCert, *tlsKey))
		return
	}

	if *selfSignedIP != "" {
		cert, err := generateSelfSigned(*selfSignedIP)
		if err != nil {
			log.Fatalf("generate self-signed cert: %v", err)
		}
		log.Printf("ephemeral certificate SHA-256: %x (changes on restart)", sha256.Sum256(cert.Certificate[0]))
		httpSrv.TLSConfig = &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}
		log.Printf("agentrelay relay-server listening with self-signed TLS on %s (host=%s)", *addr, *selfSignedIP)
		log.Fatal(httpSrv.ListenAndServeTLS("", ""))
		return
	}

	log.Printf("agentrelay relay-server listening (plain HTTP/WS; place behind TLS proxy) on %s", *addr)
	log.Fatal(httpSrv.ListenAndServe())
}

func generateSelfSigned(host string) (tls.Certificate, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "agentrelay-relay"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip := net.ParseIP(host); ip != nil {
		tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
	} else {
		tmpl.DNSNames = append(tmpl.DNSNames, host)
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}, nil
}
