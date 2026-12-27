package main

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNormalizePBTime(t *testing.T) {
	cases := map[string]string{
		"2026-12-27 20:21:27.255Z": "2026-12-27T20:21:27Z",
		"2026-12-27 20:21:27Z":     "2026-12-27T20:21:27Z",
		"2026-12-27T20:21:27Z":     "2026-12-27T20:21:27Z",
		"":                         "",
	}
	for in, want := range cases {
		if got := normalizePBTime(in); got != want {
			t.Errorf("normalizePBTime(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBackupKeyValidation(t *testing.T) {
	valid := []string{"pb_backup_acme_20261227202127.zip", "manual-test.zip", "a.zip"}
	for _, k := range valid {
		if !backupKeyRe.MatchString(k) {
			t.Errorf("%q should be a valid backup key", k)
		}
	}
	invalid := []string{"", "../pb_backup.zip", "dir/x.zip", "x.txt", ".hidden.zip", "a b.zip"}
	for _, k := range invalid {
		if backupKeyRe.MatchString(k) {
			t.Errorf("%q must be rejected", k)
		}
	}
}

func writeTestZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestInspectAndExtractBackupZip(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.zip")
	writeTestZip(t, good, map[string]string{"data.db": "DB", "auxiliary.db": "AUX", "types.d.ts": "types"})
	names, err := inspectBackupZip(good)
	if err != nil || len(names) != 3 {
		t.Fatalf("inspect good zip = %v, %v", names, err)
	}
	out := filepath.Join(dir, "out")
	os.MkdirAll(out, 0o755)
	if err := extractBackupZip(good, out); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "data.db")); string(b) != "DB" {
		t.Errorf("extracted data.db = %q", b)
	}

	evil := filepath.Join(dir, "evil.zip")
	writeTestZip(t, evil, map[string]string{"data.db": "DB", "../escape.txt": "x"})
	if _, err := inspectBackupZip(evil); err == nil || !strings.Contains(err.Error(), "unexpected entry") {
		t.Errorf("zip with path traversal must be refused, got %v", err)
	}

	nodb := filepath.Join(dir, "nodb.zip")
	writeTestZip(t, nodb, map[string]string{"readme.txt": "hi"})
	if _, err := inspectBackupZip(nodb); err == nil || !strings.Contains(err.Error(), "data.db is missing") {
		t.Errorf("zip without data.db must be refused, got %v", err)
	}
}

// fakePB is a minimal stand-in for an instance's PocketBase backup API.
type fakePB struct {
	mu        sync.Mutex
	backups   []Backup
	healthy   bool
	created   int
	lastCron  string
	lastKeep  int
	patched   bool
	healthHit int
	authFails int // number of auth attempts to reject before accepting
	authCalls int
}

func (f *fakePB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/api/health":
		f.healthHit++
		if f.healthy {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"code":200}`))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	case r.URL.Path == "/api/collections/_superusers/auth-with-password":
		f.authCalls++
		if f.authCalls <= f.authFails {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"status":400,"message":"Failed to authenticate.","data":{}}`))
			return
		}
		w.Write([]byte(`{"token":"superuser-token"}`))
	case r.URL.Path == "/api/backups" && r.Method == http.MethodGet:
		json.NewEncoder(w).Encode(f.backups)
	case r.URL.Path == "/api/backups" && r.Method == http.MethodPost:
		f.created++
		key := "safety-backup.zip"
		if f.created > 1 {
			key = "safety-backup-2.zip"
		}
		f.backups = append(f.backups, Backup{Key: key, Size: 123, Modified: "2026-12-27T21:00:00Z"})
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/api/settings" && r.Method == http.MethodGet:
		w.Write([]byte(`{"backups":{"cron":"` + f.lastCron + `","cronMaxKeep":3}}`))
	case r.URL.Path == "/api/settings" && r.Method == http.MethodPatch:
		var body struct {
			Backups BackupSchedule `json:"backups"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		f.patched = true
		f.lastCron, f.lastKeep = body.Backups.Cron, body.Backups.CronMaxKeep
		w.Write([]byte(`{}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func pbPort(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	return strings.TrimPrefix(srv.URL, "http://127.0.0.1:")
}

// setupRestoreFixture prepares a fake instance: an old data dir with a stale
// WAL, a backup archive to restore, Locket's backup-account file and a fake PB.
func setupRestoreFixture(t *testing.T, healthyAfterStart bool) (Project, string, *fakePB) {
	t.Helper()
	old := *pbHome
	*pbHome = t.TempDir()
	t.Cleanup(func() { *pbHome = old })

	f := &fakePB{healthy: true, backups: []Backup{{Key: "old-backup.zip", Size: 10, Modified: "2026-12-26T03:00:00Z"}}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	p := Project{Name: "proj", Port: pbPort(t, srv)}

	instDir := filepath.Join(*pbHome, "proj")
	dataDir := filepath.Join(instDir, "data")
	os.MkdirAll(filepath.Join(dataDir, "backups"), 0o755)
	os.WriteFile(filepath.Join(dataDir, "data.db"), []byte("OLD-DB"), 0o644)
	os.WriteFile(filepath.Join(dataDir, "data.db-wal"), []byte("STALE-WAL"), 0o644)
	os.WriteFile(filepath.Join(dataDir, "data.db-shm"), []byte("STALE-SHM"), 0o644)
	os.WriteFile(filepath.Join(instDir, ".locket-backup.json"), []byte(`{"email":"locket-backup@proj.local","password":"pw"}`), 0o600)
	writeTestZip(t, filepath.Join(dataDir, "backups", "good.zip"), map[string]string{"data.db": "NEW-DB", "auxiliary.db": "NEW-AUX", "types.d.ts": "types"})

	origSys := systemctlRun
	origStop, origHealth, origWait := restoreStopTimeout, restoreHealthTimeout, waitStopped
	restoreStopTimeout, restoreHealthTimeout = 3*time.Second, 400*time.Millisecond
	waitStopped = func(string, time.Duration) error { return nil } // the fake PB isn't really stopped
	var calls []string
	systemctlRun = func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		if len(args) == 2 && args[0] == "start" && !healthyAfterStart {
			f.mu.Lock()
			f.healthy = false // the restored instance never becomes healthy
			f.mu.Unlock()
		}
		return "", nil
	}
	t.Cleanup(func() {
		systemctlRun = origSys
		restoreStopTimeout, restoreHealthTimeout, waitStopped = origStop, origHealth, origWait
	})
	return p, dataDir, f
}

func TestRestoreInstanceBackup(t *testing.T) {
	p, dataDir, f := setupRestoreFixture(t, true)
	out, err := restoreInstanceBackup(p, "good.zip")
	if err != nil {
		t.Fatalf("restore failed: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dataDir, "data.db")); string(b) != "NEW-DB" {
		t.Errorf("data.db after restore = %q, want NEW-DB", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dataDir, "auxiliary.db")); string(b) != "NEW-AUX" {
		t.Errorf("auxiliary.db after restore = %q", b)
	}
	for _, side := range []string{"data.db-wal", "data.db-shm"} {
		if _, err := os.Stat(filepath.Join(dataDir, side)); !os.IsNotExist(err) {
			t.Errorf("stale %s must be removed after restore", side)
		}
	}
	// previous files kept for rollback / inspection
	prev, _ := filepath.Glob(filepath.Join(*pbHome, "proj", ".pre-restore-*", "data.db"))
	if len(prev) != 1 {
		t.Fatalf("expected a .pre-restore-* copy of data.db, got %v", prev)
	}
	if b, _ := os.ReadFile(prev[0]); string(b) != "OLD-DB" {
		t.Errorf("pre-restore copy = %q", b)
	}
	if f.created < 1 {
		t.Error("restore must take a safety backup first")
	}
	if !strings.Contains(out, "safety-backup.zip") || !strings.Contains(out, "is healthy") {
		t.Errorf("output missing expected lines:\n%s", out)
	}
}

func TestRestoreInstanceBackupRollsBackWhenUnhealthy(t *testing.T) {
	p, dataDir, _ := setupRestoreFixture(t, false)
	out, err := restoreInstanceBackup(p, "good.zip")
	if err == nil {
		t.Fatalf("expected error when restored instance is unhealthy\n%s", out)
	}
	if !strings.Contains(out, "rolling back") {
		t.Errorf("output should mention the rollback:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(dataDir, "data.db")); string(b) != "OLD-DB" {
		t.Errorf("data.db after rollback = %q, want the previous OLD-DB", b)
	}
}

func TestRestoreRejectsBadKeyAndMissingFile(t *testing.T) {
	p, _, _ := setupRestoreFixture(t, true)
	if _, err := restoreInstanceBackup(p, "../evil.zip"); err == nil {
		t.Error("bad key must be rejected")
	}
	if _, err := restoreInstanceBackup(p, "not-there.zip"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing backup file must be rejected, got %v", err)
	}
}

func TestScheduleValidation(t *testing.T) {
	old := *pbHome
	*pbHome = t.TempDir()
	defer func() { *pbHome = old }()
	p := Project{Name: "proj", Port: "1"}

	for _, body := range []string{`{"cron":"0 3 * *"}`, `{"cron":"0 3 * * * *"}`, `{"cron":"0 3 * * *","cronMaxKeep":-1}`, `not json`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/instances/proj/backups/schedule", strings.NewReader(body))
		setBackupSchedule(rec, req, p)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %s → %d %s, want 400", body, rec.Code, rec.Body.String())
		}
	}
}

func TestHandleInstanceBackupsRouting(t *testing.T) {
	oldDemo, oldHome := *demo, *pbHome
	*demo, *pbHome = false, t.TempDir()
	defer func() { *demo, *pbHome = oldDemo, oldHome }()
	p := Project{Name: "proj", Port: "1"}

	rec := httptest.NewRecorder()
	handleInstanceBackups(rec, httptest.NewRequest(http.MethodGet, "/api/instances/proj/backups/../x/download", nil), p, []string{"../x", "download"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad key download = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handleInstanceBackups(rec, httptest.NewRequest(http.MethodGet, "/api/instances/proj/backups/x/nope", nil), p, []string{"x", "nope"})
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown sub-path = %d, want 404", rec.Code)
	}

	*demo = true
	rec = httptest.NewRecorder()
	handleInstanceBackups(rec, httptest.NewRequest(http.MethodGet, "/api/instances/proj/backups", nil), p, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available":true`) {
		t.Errorf("demo list = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	handleInstanceBackups(rec, httptest.NewRequest(http.MethodPost, "/api/instances/proj/backups", nil), p, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "demo mode") {
		t.Errorf("demo create = %d %s", rec.Code, rec.Body.String())
	}
}

// After a restore to an older backup the Locket backup superuser may no longer
// exist in the instance database — pbAuth recreates it via the official CLI.
func TestPBAuthRecreatesMissingAccount(t *testing.T) {
	old := *pbHome
	*pbHome = t.TempDir()
	defer func() { *pbHome = old }()

	// a stand-in for `<pbhome>/pocketbase` that records the CLI call
	cliLog := filepath.Join(*pbHome, "cli.log")
	script := "#!/bin/sh\necho \"$@\" >> " + cliLog + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(*pbHome, "pocketbase"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakePB{authFails: 1}
	srv := httptest.NewServer(f)
	defer srv.Close()
	p := Project{Name: "proj", Port: pbPort(t, srv)}
	os.MkdirAll(filepath.Join(*pbHome, "proj"), 0o755)
	os.WriteFile(filepath.Join(*pbHome, "proj", ".locket-backup.json"), []byte(`{"email":"locket-backup@proj.local","password":"pw"}`), 0o600)

	if _, err := pbAuth(p); err != nil {
		t.Fatalf("pbAuth should self-heal after re-upserting the account: %v", err)
	}
	b, _ := os.ReadFile(cliLog)
	if !strings.Contains(string(b), "superuser upsert locket-backup@proj.local pw") {
		t.Errorf("expected the official CLI upsert to be called, log: %q", b)
	}
	if f.authCalls != 2 {
		t.Errorf("auth calls = %d, want 2 (failed + retried)", f.authCalls)
	}
}
