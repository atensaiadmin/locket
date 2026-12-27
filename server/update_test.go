package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHandleUpdateRequiresPost(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/update", nil)
	rec := httptest.NewRecorder()
	handleUpdate(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/update = %d, want 405", rec.Code)
	}
}

func TestHandleUpdateMissingScript(t *testing.T) {
	old := *installDir
	*installDir = t.TempDir()
	defer func() { *installDir = old }()

	req := httptest.NewRequest(http.MethodPost, "/api/update", nil)
	rec := httptest.NewRecorder()
	handleUpdate(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/update without script = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if msg, _ := body["error"].(string); !strings.Contains(msg, "update script not found") {
		t.Errorf("error = %q, want mention of the missing update script", msg)
	}
}

func TestHandleUpdateStartsScript(t *testing.T) {
	old := *installDir
	*installDir = t.TempDir()
	defer func() { *installDir = old }()

	if err := os.MkdirAll(filepath.Join(*installDir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(*installDir, "ran.txt")
	script := filepath.Join(*installDir, "scripts", "update.sh")
	if err := os.WriteFile(script, []byte("#!/usr/bin/env bash\necho ran > "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/update", nil)
	rec := httptest.NewRecorder()
	handleUpdate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/update = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// The script runs detached — wait briefly for the marker file.
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(marker); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("update script did not run")
}
