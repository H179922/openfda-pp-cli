// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: hand-written tests for tls.go.

package cliutil

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// startTLSServer starts an httptest TLS server whose config is adjusted by
// mutate, and returns it with a hardened client that trusts its certificate.
func startTLSServer(t *testing.T, mutate func(*tls.Config)) (*httptest.Server, *http.Client) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.TLS = &tls.Config{}
	if mutate != nil {
		mutate(srv.TLS)
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	c := NewSecureHTTPClient(5 * time.Second)
	c.Transport.(*http.Transport).TLSClientConfig.RootCAs =
		srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	return srv, c
}

func getTLS(t *testing.T, c *http.Client, url string) tls.ConnectionState {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatalf("handshake failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.TLS == nil {
		t.Fatal("no TLS connection state")
	}
	return *resp.TLS
}

func TestSecureTransportNegotiatesX25519MLKEM768(t *testing.T) {
	srv, c := startTLSServer(t, nil)
	st := getTLS(t, c, srv.URL)
	if st.Version != tls.VersionTLS13 {
		t.Errorf("version = %s, want TLS 1.3", tls.VersionName(st.Version))
	}
	if st.CurveID != tls.X25519MLKEM768 {
		t.Errorf("key exchange = %s, want X25519MLKEM768", st.CurveID)
	}
}

// TestSecureTransportFallsBackToP384 models api.fda.gov, which offers
// neither hybrid group and negotiates TLS 1.3 with CurveP384.
func TestSecureTransportFallsBackToP384(t *testing.T) {
	srv, c := startTLSServer(t, func(cfg *tls.Config) {
		cfg.CurvePreferences = []tls.CurveID{tls.CurveP256, tls.CurveP384}
	})
	st := getTLS(t, c, srv.URL)
	if st.Version != tls.VersionTLS13 || st.CurveID != tls.CurveP384 {
		t.Errorf("got %s/%s, want TLS 1.3/CurveP384", tls.VersionName(st.Version), st.CurveID)
	}
}

func TestSecureTransportRejectsWeakServers(t *testing.T) {
	cases := map[string]func(*tls.Config){
		"tls12_only":            func(c *tls.Config) { c.MaxVersion = tls.VersionTLS12 },
		"classical_x25519_only": func(c *tls.Config) { c.CurvePreferences = []tls.CurveID{tls.X25519} },
		"classical_p256_only":   func(c *tls.Config) { c.CurvePreferences = []tls.CurveID{tls.CurveP256} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			srv, c := startTLSServer(t, mutate)
			resp, err := c.Get(srv.URL)
			if err == nil {
				resp.Body.Close()
				t.Fatalf("handshake succeeded (version %s, group %s); want failure",
					tls.VersionName(resp.TLS.Version), resp.TLS.CurveID)
			}
		})
	}
}

func TestSecureTransportConfig(t *testing.T) {
	def := http.DefaultTransport.(*http.Transport)
	before := def.TLSClientConfig
	tr := NewSecureTransport()
	if def.TLSClientConfig != before || (before != nil && before.MinVersion == tls.VersionTLS13) {
		t.Error("NewSecureTransport mutated http.DefaultTransport")
	}
	if tr.TLSClientConfig == def.TLSClientConfig {
		t.Error("secure transport shares tls.Config with http.DefaultTransport")
	}
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Errorf("MinVersion = %x, want TLS 1.3", tr.TLSClientConfig.MinVersion)
	}
	for _, id := range tr.TLSClientConfig.CurvePreferences {
		if id == tls.X25519 || id == tls.CurveP256 {
			t.Errorf("classical-only group %s must not be offered", id)
		}
	}
	if tr.Proxy == nil {
		t.Error("clone of DefaultTransport lost ProxyFromEnvironment")
	}
}

func TestCheckSecureURL(t *testing.T) {
	ok := []string{
		"https://api.fda.gov",
		"https://example.com/hook?x=1",
		"http://localhost:8080",
		"http://LOCALHOST/x",
		"http://127.0.0.1:9999/feedback",
		"http://127.10.0.1",
		"http://[::1]:8080/",
	}
	bad := []string{
		"http://api.fda.gov",
		"http://example.com/hook",
		"http://10.0.0.5:8080",
		"http://localhost.evil.com",
		"http://127.0.0.1.nip.io",
		"ftp://example.com",
		"api.fda.gov",
		"https://",
		"",
	}
	for _, u := range ok {
		if err := CheckSecureURL(u); err != nil {
			t.Errorf("CheckSecureURL(%q) = %v, want nil", u, err)
		}
	}
	for _, u := range bad {
		if err := CheckSecureURL(u); err == nil {
			t.Errorf("CheckSecureURL(%q) = nil, want error", u)
		}
	}
}

// TestDefaultGODEBUGKeepsPQC guards the go.mod "go" directive. Below go 1.24
// the toolchain bakes tlsmlkem=0 (and friends) into the binaries, which
// silently disables ML-KEM no matter what CurvePreferences says.
func TestDefaultGODEBUGKeepsPQC(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out, err := exec.Command("go", "list", "-f", "{{.DefaultGODEBUG}}", "openfda-pp-cli/cmd/...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, bad := range []string{"tlsmlkem=0", "tlssecpmlkem=0", "tlssha1=1", "rsa1024min=0"} {
		if strings.Contains(string(out), bad) {
			t.Errorf("DefaultGODEBUG for ./cmd/... contains %s:\n%s", bad, out)
		}
	}
}

// TestLiveAPIHandshake checks the production API. Opt-in because it needs
// network: OPENFDA_LIVE_TLS=1 go test ./internal/cliutil -run Live -v
func TestLiveAPIHandshake(t *testing.T) {
	if os.Getenv("OPENFDA_LIVE_TLS") != "1" {
		t.Skip("set OPENFDA_LIVE_TLS=1 to run")
	}
	c := NewSecureHTTPClient(15 * time.Second)
	resp, err := c.Get("https://api.fda.gov/drug/event.json?limit=1")
	if err != nil {
		t.Fatalf("live handshake failed: %v", err)
	}
	defer resp.Body.Close()
	t.Logf("status %d, %s, %s", resp.StatusCode, tls.VersionName(resp.TLS.Version), resp.TLS.CurveID)
	if resp.TLS.Version != tls.VersionTLS13 {
		t.Errorf("version = %s, want TLS 1.3", tls.VersionName(resp.TLS.Version))
	}
	switch resp.TLS.CurveID {
	case tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384:
	default:
		t.Errorf("key exchange = %s, outside the offered set", resp.TLS.CurveID)
	}
}
