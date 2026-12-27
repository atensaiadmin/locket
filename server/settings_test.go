package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestChangeAccessKey(t *testing.T) {
	oldFile := *authFile
	*authFile = filepath.Join(t.TempDir(), "auth.json")
	t.Setenv("LOCKET_TOKEN", "")
	defer func() { *authFile = oldFile }()

	if err := writeKeyHash(hashKey("old-key-123")); err != nil {
		t.Fatal(err)
	}

	do := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/change-key", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r := httptest.NewRecorder()
		handleAuthChangeKey(r, req)
		return r
	}

	if r := do(`{"current":"wrong-key-xx","next":"new-key-456"}`); r.Code != http.StatusUnauthorized {
		t.Errorf("wrong current key = %d, want 401", r.Code)
	}
	if r := do(`{"current":"old-key-123","next":"short"}`); r.Code != http.StatusBadRequest {
		t.Errorf("short new key = %d, want 400", r.Code)
	}
	if r := do(`{"current":"old-key-123","next":"new-key-456"}`); r.Code != http.StatusOK {
		t.Errorf("valid change = %d, want 200 (body: %s)", r.Code, r.Body.String())
	}
	if !validKey("new-key-456") {
		t.Error("new key should be valid after the change")
	}
	if validKey("old-key-123") {
		t.Error("old key should no longer be valid")
	}
}

func TestChangeAccessKeyRefusedWhenEnvManaged(t *testing.T) {
	oldFile := *authFile
	*authFile = filepath.Join(t.TempDir(), "auth.json")
	t.Setenv("LOCKET_TOKEN", "env-managed-key")
	defer func() { *authFile = oldFile }()

	req := httptest.NewRequest(http.MethodPost, "/api/auth/change-key", strings.NewReader(`{"current":"env-managed-key","next":"new-key-456"}`))
	rec := httptest.NewRecorder()
	handleAuthChangeKey(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("env-managed change = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "LOCKET_TOKEN") {
		t.Errorf("error should explain the env var override: %s", rec.Body.String())
	}
}

func TestHandleSettings(t *testing.T) {
	oldFile := *authFile
	*authFile = filepath.Join(t.TempDir(), "auth.json")
	t.Setenv("LOCKET_TOKEN", "some-key")
	defer func() { *authFile = oldFile }()

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	handleSettings(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/settings = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["auth_source"] != "env" {
		t.Errorf("auth_source = %v, want env", body["auth_source"])
	}
	for _, k := range []string{"version", "config", "pbhome", "install_dir", "auth_file"} {
		if _, ok := body[k]; !ok {
			t.Errorf("missing key %q in settings response", k)
		}
	}
}
