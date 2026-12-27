package main

import (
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

// pbUpgradeFixture is a fake server: a PocketBase home with an "old" binary
// (a shell script that reports its version), a projects.conf, fake PocketBase
// instances answering the backup API, and stubbed systemd / waits.
type pbUpgradeFixture struct {
	alpha, beta     Project
	pbs             map[string]*fakePB
	mu              sync.Mutex
	systemctl       []string
	healthyCalls    []string
	waitHealthyErrs map[string]int // instance → how many upcoming health waits fail
}

func (f *pbUpgradeFixture) failHealthFor(name string, times int) {
	f.mu.Lock()
	f.waitHealthyErrs[name] = times
	f.mu.Unlock()
}

func writeVersionScript(t *testing.T, path, version string) {
	t.Helper()
	script := "#!/bin/sh\necho \"pocketbase version " + version + "\"\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func setupPBUpgradeFixture(t *testing.T) *pbUpgradeFixture {
	t.Helper()
	oldHome, oldConfig := *pbHome, *configPath
	oldDemo := *demo
	*pbHome = t.TempDir()
	*configPath = filepath.Join(*pbHome, "projects.conf")
	*demo = false

	f := &pbUpgradeFixture{pbs: map[string]*fakePB{}, waitHealthyErrs: map[string]int{}}
	var ports []string
	for _, name := range []string{"alpha", "beta"} {
		fp := &fakePB{healthy: true}
		f.pbs[name] = fp
		srv := httptest.NewServer(fp)
		t.Cleanup(srv.Close)
		ports = append(ports, strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
		os.MkdirAll(filepath.Join(*pbHome, name), 0o755)
	}
	f.alpha = Project{Name: "alpha", Port: ports[0]}
	f.beta = Project{Name: "beta", Port: ports[1]}
	os.WriteFile(*configPath, []byte("alpha "+ports[0]+"\nbeta "+ports[1]+"\n"), 0o644)
	writeVersionScript(t, filepath.Join(*pbHome, "pocketbase"), "0.39.10")

	// stubs
	oldDownload, oldVer, oldSys, oldStopped, oldHealthy := pbDownloadBinary, pbVersionOfBinary, systemctlRun, waitStopped, waitHealthy
	oldLatestVersion, oldHealthWait, oldStopWait := pbLatestVersion, pbUpgradeHealthWait, pbUpgradeStopWait
	pbUpgradeHealthWait, pbUpgradeStopWait = 50*time.Millisecond, 50*time.Millisecond
	pbVersionOfBinary = pocketBaseVersionAt // real: runs the script
	pbDownloadBinary = func(dest, version string) error { writeVersionScript(t, dest, version); return nil }
	systemctlRun = func(args ...string) (string, error) {
		f.mu.Lock()
		f.systemctl = append(f.systemctl, strings.Join(args, " "))
		f.mu.Unlock()
		return "", nil
	}
	waitStopped = func(string, time.Duration) error { return nil }
	waitHealthy = func(p Project, _ time.Duration) error {
		f.mu.Lock()
		f.healthyCalls = append(f.healthyCalls, p.Name)
		fail := false
		if f.waitHealthyErrs[p.Name] > 0 {
			f.waitHealthyErrs[p.Name]--
			fail = true
		}
		f.mu.Unlock()
		if fail {
			return errString("instance not healthy after 50ms: connection refused")
		}
		return nil
	}
	cachedVersion = ""
	t.Cleanup(func() {
		*pbHome, *configPath, *demo = oldHome, oldConfig, oldDemo
		pbDownloadBinary, pbVersionOfBinary, systemctlRun, waitStopped, waitHealthy = oldDownload, oldVer, oldSys, oldStopped, oldHealthy
		pbLatestVersion, pbUpgradeHealthWait, pbUpgradeStopWait = oldLatestVersion, oldHealthWait, oldStopWait
		cachedVersion = ""
		pbUpgradeMu.Lock()
		pbUpgradeCur = nil
		pbUpgradeMu.Unlock()
		pbLatestMu.Lock()
		pbLatestCache.at = time.Time{}
		pbLatestMu.Unlock()
	})
	return f
}

type errString string

func (e errString) Error() string { return string(e) }

func newTestJob(from, to string) *PBUpgradeJob {
	return &PBUpgradeJob{From: from, To: to, Running: true, Log: []string{}, StartedAt: time.Now().UTC().Format(time.RFC3339)}
}

func hasCall(calls []string, want string) bool {
	for _, c := range calls {
		if c == want {
			return true
		}
	}
	return false
}

func TestPBUpgradeSuccess(t *testing.T) {
	f := setupPBUpgradeFixture(t)
	job := newTestJob("0.39.10", "0.40.6")
	runPBUpgrade(job)

	if !job.Done || !job.OK || job.Running || job.Error != "" {
		t.Fatalf("job = %+v\nlog:\n%s", job, strings.Join(job.Log, "\n"))
	}
	bin := filepath.Join(*pbHome, "pocketbase")
	if v := pocketBaseVersionAt(bin); v != "0.40.6" {
		t.Errorf("installed binary reports %q, want 0.40.6", v)
	}
	if v := pocketBaseVersionAt(bin + ".prev"); v != "0.39.10" {
		t.Errorf("previous binary reports %q, want 0.39.10", v)
	}
	// every instance was stopped, the canary started FIRST, then the rest
	wantOrder := []string{"stop pocketbase-alpha", "stop pocketbase-beta", "start pocketbase-alpha", "start pocketbase-beta"}
	if strings.Join(f.systemctl, "|") != strings.Join(wantOrder, "|") {
		t.Errorf("systemctl order = %v, want %v", f.systemctl, wantOrder)
	}
	if strings.Join(f.healthyCalls, ",") != "alpha,beta" {
		t.Errorf("health waits = %v, want canary alpha first then beta", f.healthyCalls)
	}
	if f.pbs["alpha"].created < 1 || f.pbs["beta"].created < 1 {
		t.Errorf("pre-upgrade backups: alpha=%d beta=%d, want ≥1 each", f.pbs["alpha"].created, f.pbs["beta"].created)
	}
	out := strings.Join(job.Log, "\n")
	for _, want := range []string{"pre-upgrade backup safety-backup.zip", "canary alpha is healthy on PocketBase v0.40.6", "all 2 instance(s) healthy", "upgraded v0.39.10 → v0.40.6"} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q\n%s", want, out)
		}
	}
	if cachedVersion != "0.40.6" {
		t.Errorf("cachedVersion = %q, want 0.40.6", cachedVersion)
	}
}

func TestPBUpgradeCanaryUnhealthyRollsBack(t *testing.T) {
	f := setupPBUpgradeFixture(t)
	f.failHealthFor("alpha", 1) // the canary fails its health check
	job := newTestJob("0.39.10", "0.40.6")
	runPBUpgrade(job)

	if job.OK || !job.Done {
		t.Fatalf("job should fail: %+v", job)
	}
	if !strings.Contains(job.Error, "canary alpha") || !strings.Contains(job.Error, "rolled back to v0.39.10") {
		t.Errorf("error = %q", job.Error)
	}
	bin := filepath.Join(*pbHome, "pocketbase")
	if v := pocketBaseVersionAt(bin); v != "0.39.10" {
		t.Errorf("binary after rollback reports %q, want 0.39.10", v)
	}
	if _, err := os.Stat(bin + ".prev"); !os.IsNotExist(err) {
		t.Error(".prev should be consumed by the rollback")
	}
	// the beta instance must never be started on the new binary before the canary passed
	betaStarts := 0
	for _, c := range f.systemctl {
		if c == "start pocketbase-beta" {
			betaStarts++
		}
	}
	if betaStarts != 1 {
		t.Errorf("beta started %d time(s), want exactly 1 (the rollback start)", betaStarts)
	}
	if !strings.Contains(strings.Join(job.Log, "\n"), "rolling back to PocketBase v0.39.10") {
		t.Errorf("log missing rollback:\n%s", strings.Join(job.Log, "\n"))
	}
}

func TestPBUpgradeLaterInstanceUnhealthyRollsBack(t *testing.T) {
	f := setupPBUpgradeFixture(t)
	f.failHealthFor("beta", 1) // canary ok, beta fails
	job := newTestJob("0.39.10", "0.40.6")
	runPBUpgrade(job)

	if job.OK || !strings.Contains(job.Error, "beta did not become healthy") || !strings.Contains(job.Error, "rolled back") {
		t.Fatalf("job = %+v", job)
	}
	if v := pocketBaseVersionAt(filepath.Join(*pbHome, "pocketbase")); v != "0.39.10" {
		t.Errorf("binary after rollback reports %q, want 0.39.10", v)
	}
	// rollback restarts both instances on the old binary
	if f.healthyCalls[len(f.healthyCalls)-2] != "alpha" || f.healthyCalls[len(f.healthyCalls)-1] != "beta" {
		t.Errorf("rollback health waits = %v", f.healthyCalls)
	}
}

func TestPBUpgradeDownloadFailureLeavesBinaryAlone(t *testing.T) {
	f := setupPBUpgradeFixture(t)
	pbDownloadBinary = func(dest, version string) error { return errString("HTTP 404") }
	job := newTestJob("0.39.10", "0.40.6")
	runPBUpgrade(job)

	if job.OK || !strings.Contains(job.Error, "download of PocketBase v0.40.6 failed") {
		t.Fatalf("job = %+v", job)
	}
	if v := pocketBaseVersionAt(filepath.Join(*pbHome, "pocketbase")); v != "0.39.10" {
		t.Errorf("binary changed on a failed download: %q", v)
	}
	if len(f.systemctl) != 0 {
		t.Errorf("no service should be touched when the download fails: %v", f.systemctl)
	}
}

func TestPBUpgradeWrongBinaryVersionAborts(t *testing.T) {
	_ = setupPBUpgradeFixture(t)
	pbDownloadBinary = func(dest, version string) error { writeVersionScript(t, dest, "0.0.0-bogus"); return nil }
	job := newTestJob("0.39.10", "0.40.6")
	runPBUpgrade(job)
	if job.OK || !strings.Contains(job.Error, "expected 0.40.6") {
		t.Fatalf("job = %+v", job)
	}
	if v := pocketBaseVersionAt(filepath.Join(*pbHome, "pocketbase")); v != "0.39.10" {
		t.Errorf("binary changed despite version mismatch: %q", v)
	}
}

func TestPBUpgradeHandlerValidation(t *testing.T) {
	_ = setupPBUpgradeFixture(t)
	cachedVersion = "0.39.10" // pretend the binary reports this without running it

	post := func(body string) (int, string) {
		rec := httptest.NewRecorder()
		startPBUpgradeHandler(rec, httptest.NewRequest(http.MethodPost, "/api/pocketbase/upgrade", strings.NewReader(body)))
		return rec.Code, rec.Body.String()
	}
	if code, body := post(`{"version":"nope"}`); code != http.StatusBadRequest || !strings.Contains(body, "invalid version") {
		t.Errorf("bad version: %d %s", code, body)
	}
	if code, body := post(`{"version":"0.39.10"}`); code != http.StatusBadRequest || !strings.Contains(body, "already on") {
		t.Errorf("same version: %d %s", code, body)
	}
	pbUpgradeMu.Lock()
	pbUpgradeCur = &PBUpgradeJob{Running: true}
	pbUpgradeMu.Unlock()
	if code, body := post(`{"version":"0.40.6"}`); code != http.StatusConflict || !strings.Contains(body, "already running") {
		t.Errorf("conflict: %d %s", code, body)
	}
	pbUpgradeMu.Lock()
	pbUpgradeCur = nil
	pbUpgradeMu.Unlock()
	*demo = true
	if code, body := post(`{"version":"0.40.6"}`); code != http.StatusBadRequest || !strings.Contains(body, "demo mode") {
		t.Errorf("demo: %d %s", code, body)
	}
}

func TestPBUpgradeHandlerStartsJob(t *testing.T) {
	f := setupPBUpgradeFixture(t)
	cachedVersion = "0.39.10"
	rec := httptest.NewRecorder()
	startPBUpgradeHandler(rec, httptest.NewRequest(http.MethodPost, "/api/pocketbase/upgrade", strings.NewReader(`{"version":"0.40.6"}`)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	var started PBUpgradeJob
	json.Unmarshal(rec.Body.Bytes(), &started)
	if started.To != "0.40.6" || started.From != "0.39.10" {
		t.Errorf("started job = %+v", started)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j := pbUpgradeSnapshot()
		if j.Done {
			if !j.OK {
				t.Fatalf("job finished not OK: %+v\n%s", j, strings.Join(j.Log, "\n"))
			}
			if len(j.Instances) != 2 || j.Instances[0] != "alpha" || j.Instances[1] != "beta" {
				t.Errorf("instances = %v", j.Instances)
			}
			if len(f.systemctl) == 0 {
				t.Error("expected systemctl calls")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("upgrade job did not finish in time: %+v", pbUpgradeSnapshot())
}

func TestPBVersionInfo(t *testing.T) {
	oldHome := *pbHome
	oldDemo := *demo
	*pbHome, *demo = t.TempDir(), false
	cachedVersion = "0.39.10"
	pbLatestVersion = func() (string, error) { return "0.40.6", nil }
	pbLatestMu.Lock()
	pbLatestCache.at = time.Time{}
	pbLatestMu.Unlock()
	t.Cleanup(func() {
		*pbHome, *demo = oldHome, oldDemo
		cachedVersion = ""
		pbLatestVersion = latestPocketBaseRelease
		pbLatestMu.Lock()
		pbLatestCache.at = time.Time{}
		pbLatestMu.Unlock()
	})

	info := pbVersionInfo()
	if info.Installed != "0.39.10" || info.Latest != "0.40.6" || !info.UpdateAvailable {
		t.Errorf("info = %+v, want an available 0.39.10 → 0.40.6 update", info)
	}
	cachedVersion = "0.40.6"
	if info := pbVersionInfo(); info.UpdateAvailable {
		t.Errorf("no update should be reported when installed == latest: %+v", info)
	}
	cachedVersion = "0.50.0"
	if info := pbVersionInfo(); info.UpdateAvailable {
		t.Errorf("no update should be reported when installed is newer: %+v", info)
	}
	*demo = true
	if info := pbVersionInfo(); info.UpdateAvailable || info.Installed != "0.40.6" {
		t.Errorf("demo info = %+v", info)
	}
}
