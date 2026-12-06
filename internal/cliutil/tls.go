// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: hand-written (not generated). Shared hardened HTTP transport and
// plaintext-URL guard. Lives in cliutil because client, config, and cli all
// import cliutil, and cliutil imports none of them.

package cliutil

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// secureCurvePreferences is the set of key exchanges the CLI offers. Go 1.24+
// treats it as a set and picks the order itself, preferring the hybrids.
// CurveP384 is the single classical fallback; X25519 and P-256 alone are
// never offered. As of 2026-12-05 api.fda.gov accepts neither hybrid and
// negotiates TLS 1.3 with CurveP384, so the fallback is load-bearing.
var secureCurvePreferences = []tls.CurveID{
	tls.X25519MLKEM768,
	tls.SecP384r1MLKEM1024,
	tls.CurveP384,
}

// NewSecureTransport clones http.DefaultTransport (keeping proxy-from-env,
// dial timeouts, and HTTP/2) and pins TLS 1.3 with secureCurvePreferences.
func NewSecureTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: secureCurvePreferences,
	}
	return t
}

// NewSecureHTTPClient returns an *http.Client that uses NewSecureTransport.
func NewSecureHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: NewSecureTransport()}
}

// CheckSecureURL rejects anything except https:// URLs, with one exception:
// http:// is allowed when the host is loopback (localhost, 127.0.0.0/8, ::1)
// so local mock servers and tests keep working.
func CheckSecureURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", raw, err)
	}
	if u.Host == "" {
		return fmt.Errorf("invalid URL %q: missing host", raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if isLoopbackHost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("refusing plaintext http:// URL %q: use https:// (http:// is allowed only for localhost, 127.0.0.1, or ::1)", raw)
	default:
		return fmt.Errorf("unsupported URL scheme in %q: use https://", raw)
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
