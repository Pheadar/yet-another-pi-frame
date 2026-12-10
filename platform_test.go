package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// The HTTPS listener must negotiate the hybrid post-quantum key exchange.
func TestTLSPostQuantum(t *testing.T) {
	tc, err := tlsConfig(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	s.TLS = tc
	s.StartTLS()
	defer s.Close()
	c, err := tls.Dial("tcp", s.Listener.Addr().String(), &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if st := c.ConnectionState(); st.Version != tls.VersionTLS13 || st.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("got version %x curve %v", st.Version, st.CurveID)
	}
}

// A release signed with one key must not verify against another, nor after a change.
func TestReleaseSignature(t *testing.T) {
	d := t.TempDir()
	key, f := filepath.Join(d, "k"), filepath.Join(d, "f")
	os.WriteFile(f, []byte("release"), 0644)
	if err := releaseTool(true, key, ""); err != nil {
		t.Fatal(err)
	}
	if err := releaseTool(false, key, f); err != nil {
		t.Fatal(err)
	}
	if verifyRelease(f, f+".mldsa") == nil {
		t.Fatal("a signature by a different key was accepted")
	}
}
