// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: hand-written tests for the base_url plaintext guard.

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadBaseURLGuard(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.json")
	cases := []struct {
		env     string
		wantErr bool
	}{
		{"", false}, // default https://api.fda.gov
		{"https://api.fda.gov", false},
		{"http://127.0.0.1:8080", false},
		{"http://localhost:3000", false},
		{"http://[::1]:3000", false},
		{"http://api.fda.gov", true},
		{"http://192.168.1.10:8080", true},
	}
	for _, tc := range cases {
		t.Run(tc.env, func(t *testing.T) {
			t.Setenv("OPENFDA_BASE_URL", tc.env)
			_, err := Load(missing)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Load with OPENFDA_BASE_URL=%q: err=%v, wantErr=%v", tc.env, err, tc.wantErr)
			}
		})
	}
}

func TestLoadBaseURLGuardFromFile(t *testing.T) {
	t.Setenv("OPENFDA_BASE_URL", "")
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"base_url": "http://api.fda.gov"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted plaintext base_url from config file")
	}
}
