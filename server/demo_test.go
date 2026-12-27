package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDemoInstanceRows(t *testing.T) {
	rows := demoInstanceRows()
	if len(rows) != 3 {
		t.Fatalf("got %d demo rows, want 3", len(rows))
	}
	byName := map[string]demoInstance{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	if r, ok := byName["notes"]; !ok || !r.Health.Healthy || r.Ops.Version != "0.40.6" || r.Domain != "notes.example.com" {
		t.Errorf("notes row = %+v", r)
	}
	if r, ok := byName["atlas-api"]; !ok || r.Health.Healthy || !strings.Contains(r.Health.Message, "connection refused") || r.Domain != "" {
		t.Errorf("atlas-api row = %+v, want a simulated outage with no domain", r)
	}
	for _, name := range []string{"notes", "journal", "atlas-api"} {
		if h := demoHistory(name); len(h) != 60 {
			t.Errorf("demoHistory(%q) = %d points, want 60", name, len(h))
		}
	}
}

func TestDemoLogsLevelFilter(t *testing.T) {
	all := demoLogs("notes", 100, "")
	warn := demoLogs("notes", 100, "warn")
	errs := demoLogs("notes", 100, "error")
	limited := demoLogs("notes", 2, "")

	if !all.Available || len(all.Lines) != 8 {
		t.Fatalf("all logs = %+v, want 8 lines", all)
	}
	if len(errs.Lines) != 1 || !strings.Contains(errs.Lines[0], "ERROR") {
		t.Errorf("error filter = %v, want only the ERROR line", errs.Lines)
	}
	if len(warn.Lines) != 2 {
		t.Errorf("warn filter = %d lines, want 2 (WARN + ERROR)", len(warn.Lines))
	}
	if len(limited.Lines) != 2 {
		t.Errorf("lines=2 returned %d lines", len(limited.Lines))
	}
	if !strings.Contains(all.Lines[0], "notes pocketbase[") {
		t.Errorf("log line should mention the instance: %q", all.Lines[0])
	}
}

func TestDemoActionOutput(t *testing.T) {
	if out := demoActionOutput("deploy", "notes"); !strings.Contains(out, "notes") || !strings.Contains(out, "demo") {
		t.Errorf("deploy output = %q", out)
	}
	if out := demoActionOutput("restart", "notes"); !strings.Contains(out, "pocketbase-notes") {
		t.Errorf("restart output = %q", out)
	}
}

func TestDemoModeBypassesAuth(t *testing.T) {
	*demo = true
	defer func() { *demo = false }()

	if !authOK(httptest.NewRequest("GET", "/api/instances", nil)) {
		t.Error("authOK should allow requests in demo mode")
	}

	rec := httptest.NewRecorder()
	handleAuthStatus(rec, httptest.NewRequest("GET", "/api/auth/status", nil))
	if !strings.Contains(rec.Body.String(), `"authenticated":true`) || !strings.Contains(rec.Body.String(), `"setup_required":false`) {
		t.Errorf("auth status in demo = %s", rec.Body.String())
	}
}
