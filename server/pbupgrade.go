package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// PocketBase binary upgrade: Locket downloads the official PocketBase release
// zip (same download as `locket init` — never a patched build), takes a
// pre-upgrade backup of every instance through PocketBase's own backup API,
// stops the instances, swaps the shared binary, starts ONE canary instance
// first, and only then starts the rest — rolling back to the previous binary
// automatically if the canary (or any other instance) does not become healthy.
// ADR-008: official binary + official API + systemd only.

var pbVersionRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// PocketBaseInfo is the response for GET /api/pocketbase/version.
type PocketBaseInfo struct {
	Installed       string `json:"installed"`
	Latest          string `json:"latest"`
	UpdateAvailable bool   `json:"update_available"`
	Error           string `json:"error,omitempty"`
}

// PBUpgradeJob is the state of the current (or last) binary upgrade.
type PBUpgradeJob struct {
	From       string   `json:"from"`
	To         string   `json:"to"`
	Running    bool     `json:"running"`
	Done       bool     `json:"done"`
	OK         bool     `json:"ok"`
	Error      string   `json:"error,omitempty"`
	Log        []string `json:"log"`
	Instances  []string `json:"instances,omitempty"`
	StartedAt  string   `json:"started_at"`
	FinishedAt string   `json:"finished_at,omitempty"`
}

// Package vars so tests can stub the network download, version lookups and waits.
var (
	pbLatestVersion     = latestPocketBaseRelease
	pbDownloadBinary    = downloadPocketBase
	pbVersionOfBinary   = pocketBaseVersionAt
	pbUpgradeHealthWait = 30 * time.Second
	pbUpgradeStopWait   = 20 * time.Second
	pbLatestMu          sync.Mutex
	pbLatestCache       struct {
		version string
		err     error
		at      time.Time
	}
	pbUpgradeMu  sync.Mutex
	pbUpgradeCur *PBUpgradeJob
)

// latestPocketBaseCached asks GitHub for the latest official PocketBase release
// and caches the answer for 30 minutes (the dashboard checks on every load).
func latestPocketBaseCached() (string, error) {
	pbLatestMu.Lock()
	defer pbLatestMu.Unlock()
	if !pbLatestCache.at.IsZero() && time.Since(pbLatestCache.at) < 30*time.Minute {
		return pbLatestCache.version, pbLatestCache.err
	}
	v, err := pbLatestVersion()
	pbLatestCache.version, pbLatestCache.err, pbLatestCache.at = v, err, time.Now()
	return v, err
}

func pbVersionInfo() PocketBaseInfo {
	if *demo {
		// demo mode never phones home; sample fleet runs the latest
		return PocketBaseInfo{Installed: "0.40.6", Latest: "0.40.6"}
	}
	info := PocketBaseInfo{Installed: pocketBaseVersion()}
	latest, err := latestPocketBaseCached()
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Latest = latest
	info.UpdateAvailable = info.Installed != "" && latest != "" &&
		semverCompare("v"+latest, "v"+info.Installed) > 0
	return info
}

// handlePocketBase routes /api/pocketbase/*:
//
//	GET  /api/pocketbase/version  → installed/latest version + update flag
//	POST /api/pocketbase/upgrade  → start an upgrade job {"version":"0.40.6"}
//	GET  /api/pocketbase/upgrade  → job status + log (poll while running)
func handlePocketBase(w http.ResponseWriter, r *http.Request) {
	sub := strings.TrimPrefix(r.URL.Path, "/api/pocketbase/")
	switch sub {
	case "version":
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, pbVersionInfo())
	case "upgrade":
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, pbUpgradeSnapshot())
		case http.MethodPost:
			startPBUpgradeHandler(w, r)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		}
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
	}
}

func pbUpgradeSnapshot() PBUpgradeJob {
	pbUpgradeMu.Lock()
	defer pbUpgradeMu.Unlock()
	if pbUpgradeCur == nil {
		return PBUpgradeJob{}
	}
	j := *pbUpgradeCur
	j.Log = append([]string(nil), pbUpgradeCur.Log...)
	return j
}

func startPBUpgradeHandler(w http.ResponseWriter, r *http.Request) {
	if *demo {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "demo mode — sample data only; PocketBase upgrades are disabled"})
		return
	}
	var req struct {
		Version string `json:"version"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req) // empty body = latest
	target := strings.TrimPrefix(strings.TrimSpace(req.Version), "v")
	if target == "" {
		latest, err := latestPocketBaseCached()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "could not resolve the latest PocketBase release: " + err.Error()})
			return
		}
		target = latest
	}
	if !pbVersionRe.MatchString(target) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid version " + target + " — use X.Y.Z, e.g. 0.40.6"})
		return
	}
	installed := pocketBaseVersion()
	if installed == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no PocketBase binary found at " + filepath.Join(*pbHome, "pocketbase")})
		return
	}
	if installed == target {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "PocketBase is already on v" + target})
		return
	}

	pbUpgradeMu.Lock()
	if pbUpgradeCur != nil && pbUpgradeCur.Running {
		pbUpgradeMu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"error": "a PocketBase upgrade is already running"})
		return
	}
	job := &PBUpgradeJob{
		From:      installed,
		To:        target,
		Running:   true,
		Log:       []string{},
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	pbUpgradeCur = job
	pbUpgradeMu.Unlock()

	go runPBUpgrade(job)
	writeJSON(w, http.StatusAccepted, pbUpgradeSnapshot())
}

func (j *PBUpgradeJob) logf(format string, a ...any) {
	pbUpgradeMu.Lock()
	j.Log = append(j.Log, fmt.Sprintf(format, a...))
	pbUpgradeMu.Unlock()
}

func (j *PBUpgradeJob) fail(format string, a ...any) {
	pbUpgradeMu.Lock()
	j.Running = false
	j.Done = true
	j.OK = false
	j.Error = fmt.Sprintf(format, a...)
	j.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	pbUpgradeMu.Unlock()
}

func (j *PBUpgradeJob) succeed() {
	pbUpgradeMu.Lock()
	j.Running = false
	j.Done = true
	j.OK = true
	j.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	pbUpgradeMu.Unlock()
}

// runPBUpgrade is the upgrade orchestration (runs in its own goroutine).
func runPBUpgrade(job *PBUpgradeJob) {
	target := job.To
	pbDir := *pbHome
	bin := filepath.Join(pbDir, "pocketbase")
	prevBin := bin + ".prev"
	staging := filepath.Join(pbDir, ".pocketbase-upgrade")
	newBin := filepath.Join(staging, "pocketbase")

	projects, err := loadProjects(*configPath)
	if err != nil {
		job.fail("cannot read %s: %v", *configPath, err)
		return
	}
	names := make([]string, 0, len(projects))
	for _, p := range projects {
		names = append(names, p.Name)
	}
	pbUpgradeMu.Lock()
	job.Instances = names
	pbUpgradeMu.Unlock()

	// ---- 1. download the official release + verify it ---------------------
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		job.fail("cannot create staging dir: %v", err)
		return
	}
	defer os.RemoveAll(staging)
	job.logf("→ downloading the official PocketBase v%s release from GitHub…", target)
	if err := pbDownloadBinary(newBin, target); err != nil {
		job.fail("download of PocketBase v%s failed: %v", target, err)
		return
	}
	if got := pbVersionOfBinary(newBin); got != target {
		job.fail("downloaded binary reports version %q, expected %s — upgrade aborted, nothing was changed", got, target)
		return
	}
	job.logf("✓ official PocketBase v%s binary downloaded and verified (--version)", target)

	// ---- 2. pre-upgrade backup of every instance (best effort) -----------
	for _, p := range projects {
		if err := pbReachable(p); err != nil {
			job.logf("– %s: no pre-upgrade backup (not responding on :%s)", p.Name, p.Port)
			continue
		}
		tok, err := pbAuth(p)
		if err != nil {
			job.logf("– %s: no pre-upgrade backup (%v)", p.Name, err)
			continue
		}
		b, err := pbCreateBackup(p, tok)
		if err != nil {
			job.logf("– %s: no pre-upgrade backup (%v)", p.Name, err)
			continue
		}
		job.logf("✓ %s: pre-upgrade backup %s", p.Name, b.Key)
	}

	// ---- 3. stop every instance ------------------------------------------
	for _, p := range projects {
		svc := "pocketbase-" + p.Name
		if out, err := systemctlRun("stop", svc); err != nil {
			job.logf("✗ could not stop %s: %v: %s", svc, err, strings.TrimSpace(out))
			for _, q := range projects {
				_, _ = systemctlRun("start", "pocketbase-"+q.Name)
			}
			job.fail("could not stop %s — upgrade aborted, the PocketBase binary was not changed", svc)
			return
		}
	}
	for _, p := range projects {
		if err := waitStopped(p.Port, pbUpgradeStopWait); err != nil {
			job.logf("✗ %s did not stop: %v", p.Name, err)
			for _, q := range projects {
				_, _ = systemctlRun("start", "pocketbase-"+q.Name)
			}
			job.fail("%s did not stop — upgrade aborted, the PocketBase binary was not changed", p.Name)
			return
		}
	}
	job.logf("✓ stopped %d instance(s)", len(projects))

	// ---- 4. swap the binary (previous kept as pocketbase.prev) -----------
	if err := os.Rename(bin, prevBin); err != nil {
		for _, q := range projects {
			_, _ = systemctlRun("start", "pocketbase-"+q.Name)
		}
		job.fail("could not move the current binary aside: %v", err)
		return
	}
	if err := os.Rename(newBin, bin); err != nil {
		_ = os.Rename(prevBin, bin)
		for _, q := range projects {
			_, _ = systemctlRun("start", "pocketbase-"+q.Name)
		}
		job.fail("could not install the new binary: %v", err)
		return
	}
	_ = os.Chmod(bin, 0o755)
	_ = os.Chmod(prevBin, 0o755)
	if os.Geteuid() == 0 {
		// root-owned like the original install; instances run as the pocketbase
		// user which only needs execute permission
		_ = os.Chown(bin, 0, 0)
		_ = os.Chown(prevBin, 0, 0)
	}
	job.logf("✓ binary swapped — v%s is now %s (previous binary kept as pocketbase.prev)", target, bin)

	// rollback puts the previous binary back and starts everything again.
	rollback := func(reason string) {
		job.logf("→ rolling back to PocketBase v%s…", job.From)
		for _, p := range projects {
			_, _ = systemctlRun("stop", "pocketbase-"+p.Name)
			_ = waitStopped(p.Port, pbUpgradeStopWait)
		}
		_ = os.Remove(bin)
		if err := os.Rename(prevBin, bin); err != nil {
			job.fail("%s — ROLLBACK FAILED: %v (previous binary is still at %s)", reason, err, prevBin)
			return
		}
		_ = os.Chmod(bin, 0o755)
		allOK := true
		for _, p := range projects {
			if out, err := systemctlRun("start", "pocketbase-"+p.Name); err != nil {
				allOK = false
				job.logf("✗ could not start %s after rollback: %v: %s", p.Name, err, strings.TrimSpace(out))
				continue
			}
			if err := waitHealthy(p, pbUpgradeHealthWait); err != nil {
				allOK = false
				job.logf("✗ %s is still unhealthy after rollback: %v", p.Name, err)
				continue
			}
			job.logf("✓ %s healthy on v%s again", p.Name, job.From)
		}
		cachedVersion = ""
		if allOK {
			job.logf("✓ rollback complete — every instance is back on PocketBase v%s", job.From)
			job.fail("%s — rolled back to v%s; nothing lost", reason, job.From)
		} else {
			job.fail("%s — rolled back to v%s but some instances are still unhealthy: journalctl -u pocketbase-<name>", reason, job.From)
		}
	}

	// ---- 5. canary: start ONE instance first -----------------------------
	if len(projects) > 0 {
		canary := projects[0]
		job.logf("→ starting canary instance %s on v%s…", canary.Name, target)
		if out, err := systemctlRun("start", "pocketbase-"+canary.Name); err != nil {
			rollback(fmt.Sprintf("could not start the canary %s: %v: %s", canary.Name, err, strings.TrimSpace(out)))
			return
		}
		if err := waitHealthy(canary, pbUpgradeHealthWait); err != nil {
			rollback(fmt.Sprintf("canary %s did not become healthy on v%s: %v", canary.Name, target, err))
			return
		}
		job.logf("✓ canary %s is healthy on PocketBase v%s", canary.Name, target)

		// ---- 6. start the rest, then wait until every one is healthy ------
		for _, p := range projects[1:] {
			if out, err := systemctlRun("start", "pocketbase-"+p.Name); err != nil {
				rollback(fmt.Sprintf("could not start %s: %v: %s", p.Name, err, strings.TrimSpace(out)))
				return
			}
		}
		for _, p := range projects[1:] {
			if err := waitHealthy(p, pbUpgradeHealthWait); err != nil {
				rollback(fmt.Sprintf("%s did not become healthy on v%s: %v", p.Name, target, err))
				return
			}
		}
		job.logf("✓ all %d instance(s) healthy on PocketBase v%s", len(projects), target)
	} else {
		job.logf("✓ no instances configured — binary upgraded; new instances will use v%s", target)
	}

	cachedVersion = target
	job.logf("✓ PocketBase upgraded v%s → v%s", job.From, target)
	job.succeed()
}
