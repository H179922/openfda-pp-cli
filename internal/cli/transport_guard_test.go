// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: hand-written tests for the webhook and feedback plaintext guards.

package cli

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseDeliverSinkWebhookGuard(t *testing.T) {
	ok := []string{
		"webhook:https://hooks.example.com/x",
		"webhook:http://127.0.0.1:9000/x",
		"webhook:http://localhost/x",
	}
	bad := []string{
		"webhook:http://hooks.example.com/x",
		"webhook:ftp://hooks.example.com/x",
		"webhook:",
	}
	for _, spec := range ok {
		if _, err := ParseDeliverSink(spec); err != nil {
			t.Errorf("ParseDeliverSink(%q) = %v, want nil", spec, err)
		}
	}
	for _, spec := range bad {
		if _, err := ParseDeliverSink(spec); err == nil {
			t.Errorf("ParseDeliverSink(%q) = nil, want error", spec)
		}
	}
}

// loopbackServer counts hits so tests can prove a rejected URL never
// reached the network and an accepted loopback URL did.
func loopbackServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestDeliverWebhookGuard(t *testing.T) {
	srv, hits := loopbackServer(t)
	if err := deliverWebhook(srv.URL, []byte(`{}`), false); err != nil {
		t.Fatalf("loopback http:// webhook rejected: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("loopback server hits = %d, want 1", hits.Load())
	}
	if err := deliverWebhook("http://hooks.example.com/x", []byte(`{}`), false); err == nil {
		t.Fatal("non-loopback http:// webhook accepted")
	}
}

func TestPostFeedbackGuard(t *testing.T) {
	srv, hits := loopbackServer(t)
	entry := FeedbackEntry{Text: "t", CLI: "openfda-pp-cli", Timestamp: time.Now()}
	if err := postFeedback(srv.URL, entry); err != nil {
		t.Fatalf("loopback http:// feedback rejected: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("loopback server hits = %d, want 1", hits.Load())
	}
	if err := postFeedback("http://feedback.example.com/x", entry); err == nil {
		t.Fatal("non-loopback http:// feedback endpoint accepted")
	}
}
