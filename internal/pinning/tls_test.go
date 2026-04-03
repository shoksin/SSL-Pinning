package pinning

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTLSConfig_AcceptsPinnedLeaf(t *testing.T) {
	certA := readTestCert(t, filepath.Join("..", "..", "certs", "server-a.pem"))
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	cert, err := tls.LoadX509KeyPair(
		filepath.Join("..", "..", "certs", "server-a.pem"),
		filepath.Join("..", "..", "certs", "server-a.key"),
	)
	if err != nil {
		t.Fatal(err)
	}
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	defer srv.Close()

	cfg := TLSConfig(certA)
	tr := &http.Transport{TLSClientConfig: cfg}
	hc := &http.Client{Transport: tr}
	res, err := hc.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %s", res.Status)
	}
}

func TestTLSConfig_RejectsOtherLeaf(t *testing.T) {
	pin := readTestCert(t, filepath.Join("..", "..", "certs", "server-a.pem"))
	certB, err := tls.LoadX509KeyPair(
		filepath.Join("..", "..", "certs", "server-b.pem"),
		filepath.Join("..", "..", "certs", "server-b.key"),
	)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{certB}}
	srv.StartTLS()
	defer srv.Close()

	cfg := TLSConfig(pin)
	tr := &http.Transport{TLSClientConfig: cfg}
	hc := &http.Client{Transport: tr}
	_, err = hc.Get(srv.URL)
	if err == nil {
		t.Fatal("expected pinning error")
	}
	if !strings.Contains(err.Error(), "pinning") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func readTestCert(t *testing.T, p string) *x509.Certificate {
	t.Helper()
	b, err := os.ReadFile(filepath.Clean(p))
	if err != nil {
		t.Skip("нет файлов certs/ — сначала ./scripts/gen-certs.sh")
	}
	block, _ := pem.Decode(b)
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatal("bad pem")
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
