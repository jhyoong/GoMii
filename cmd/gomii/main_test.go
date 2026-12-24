package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jhyoong/GoMii/internal/auth"
)

const password = "correct horse battery"

func gomii(t *testing.T, dir, stdin string, args ...string) error {
	t.Helper()
	return run(t.Context(), dir, args, strings.NewReader(stdin), &bytes.Buffer{})
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPasswd(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".gomii")
	if err := gomii(t, dir, password+"\n", "passwd"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.Open(filepath.Join(dir, "auth.json")).Login("", password); err != nil {
		t.Error(err)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Errorf("mode %v", info.Mode())
	}
}

func TestStartNeedsConfigAndPassword(t *testing.T) {
	dir := t.TempDir()
	if err := gomii(t, dir, ""); err == nil || !strings.Contains(err.Error(), "config.json") {
		t.Errorf("no config: %v", err)
	}
	write(t, filepath.Join(dir, "config.json"), []byte(`{"hosts":["localhost"]}`))
	if err := gomii(t, dir, ""); err == nil || !strings.Contains(err.Error(), "gomii passwd") {
		t.Errorf("no password: %v", err)
	}
	if err := gomii(t, dir, "", "pasword"); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("unknown command: %v", err)
	}
}

// makeCert writes a new certificate and returns its serial number.
func makeCert(t *testing.T, dir string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<60))
	c := &x509.Certificate{SerialNumber: serial, DNSNames: []string{"localhost"}, NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "cert.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	write(t, filepath.Join(dir, "key.pem"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	return serial.String()
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// get returns the serial number of the certificate the server used.
func get(address string) (string, error) {
	client := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	res, err := client.Get("https://" + address + "/api/state")
	if err != nil {
		return "", err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		return "", fmt.Errorf("got %s", res.Status)
	}
	return res.TLS.PeerCertificates[0].SerialNumber.String(), nil
}

func TestServeHTTPSWithARenewedCertificate(t *testing.T) {
	dir, address := t.TempDir(), freeAddress(t)
	first := makeCert(t, dir)
	write(t, filepath.Join(dir, "config.json"), fmt.Appendf(nil,
		`{"listen":%q,"hosts":["127.0.0.1"],"tlsCert":%q,"tlsKey":%q}`,
		address, filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")))
	if err := gomii(t, dir, password+"\n", "passwd"); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- run(ctx, dir, nil, strings.NewReader(""), &bytes.Buffer{}) }()

	var got string
	var err error
	for range 100 {
		if got, err = get(address); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil || got != first {
		t.Fatalf("certificate %s, %v", got, err)
	}
	second := makeCert(t, dir)
	if got, err = get(address); err != nil || got != second {
		t.Errorf("after the renewal: certificate %s, %v", got, err)
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("does not stop")
	}
}
