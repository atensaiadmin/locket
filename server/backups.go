package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Backups use PocketBase's own backup system — its documented superuser REST
// API (`/api/backups`, `/api/settings` backups.cron). PocketBase produces the
// zip archives itself (consistent SQLite snapshots — Locket never tars a live
// data.db). The only file-level work Locket does is the restore swap, and that
// happens with the instance stopped (see restoreInstanceBackup). ADR-008.

var backupKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.zip$`)

// Backup is one PocketBase backup archive.
type Backup struct {
	Key      string `json:"key"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"` // RFC3339 (UTC)
}

// BackupSchedule mirrors PocketBase's Settings → Backups cron + retention.
type BackupSchedule struct {
	Cron        string `json:"cron"`        // 5-field cron; "" = scheduled backups off
	CronMaxKeep int    `json:"cronMaxKeep"` // how many cron backups to keep (0 = keep all)
}

// BackupsInfo is the payload of GET /api/instances/<name>/backups.
type BackupsInfo struct {
	Available bool           `json:"available"`
	Message   string         `json:"message,omitempty"`
	Backups   []Backup       `json:"backups"`
	Schedule  BackupSchedule `json:"schedule"`
	Dir       string         `json:"dir,omitempty"`
}

func instanceDataDir(p Project) string    { return filepath.Join(*pbHome, p.Name, "data") }
func instanceBackupsDir(p Project) string { return filepath.Join(instanceDataDir(p), "backups") }
func backupCredsPath(p Project) string    { return filepath.Join(*pbHome, p.Name, ".locket-backup.json") }

// backupAccount is the per-instance PocketBase superuser Locket uses for the
// official backup API. Created with `pocketbase superuser upsert` on first use;
// the random password lives in a root-only (0600) file and is never logged.
type backupAccount struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func ensureBackupAccount(p Project) (backupAccount, error) {
	path := backupCredsPath(p)
	if b, err := os.ReadFile(path); err == nil {
		var acct backupAccount
		if json.Unmarshal(b, &acct) == nil && acct.Email != "" && acct.Password != "" {
			return acct, nil
		}
	}
	acct := backupAccount{
		Email:    "locket-backup@" + p.Name + ".local",
		Password: generatePassword(32),
	}
	if err := upsertBackupAccount(p, acct); err != nil {
		return backupAccount{}, err
	}
	b, _ := json.MarshalIndent(acct, "", "  ")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return backupAccount{}, err
	}
	_ = os.Chmod(path, 0o600)
	return acct, nil
}

// upsertBackupAccount creates (or resets the password of) the Locket backup
// superuser with the official CLI — `pocketbase superuser upsert`.
func upsertBackupAccount(p Project, acct backupAccount) error {
	pbBin := filepath.Join(*pbHome, "pocketbase")
	out, err := runPocketBaseCLI(pbBin, "superuser", "upsert", acct.Email, acct.Password, "--dir="+instanceDataDir(p))
	if err != nil {
		return fmt.Errorf("could not create the Locket backup account (%s) with `pocketbase superuser upsert`: %v: %s", acct.Email, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// runPocketBaseCLI runs the official PocketBase binary — as the `pocketbase`
// system user when Locket runs as root on Linux, so data files keep the right
// owner (same as deploy.sh's migrate step).
func runPocketBaseCLI(bin string, args ...string) ([]byte, error) {
	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		if _, err := userLookup("pocketbase"); err == nil {
			if sudo, err := exec.LookPath("sudo"); err == nil {
				cmd = exec.Command(sudo, append([]string{"-u", "pocketbase", "--", bin}, args...)...)
			} else if runuser, err := exec.LookPath("runuser"); err == nil {
				cmd = exec.Command(runuser, append([]string{"-u", "pocketbase", "--", bin}, args...)...)
			}
		}
	}
	if cmd == nil {
		cmd = exec.Command(bin, args...)
	}
	return cmd.CombinedOutput()
}

// ---- PocketBase superuser REST client (loopback only) ----------------------

func pbURL(p Project, path string) string { return "http://127.0.0.1:" + p.Port + path }

func pbCall(method, u, token string, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, u, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, b, nil
}

func pbErrMessage(body []byte) string {
	var e struct {
		Message string                     `json:"message"`
		Data    map[string]json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &e) == nil {
		if e.Message != "" {
			if len(e.Data) > 0 {
				return e.Message + " " + string(body)
			}
			return e.Message
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func pbReachable(p Project) error {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(pbURL(p, "/api/health"))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health endpoint returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func pbAuth(p Project) (string, error) {
	acct, err := ensureBackupAccount(p)
	if err != nil {
		return "", err
	}
	tok, err := pbAuthWith(p, acct)
	if err == nil {
		return tok, nil
	}
	// The account can be missing from the instance's database — e.g. right
	// after restoring a backup that predates it. Re-create it with the
	// official CLI and try once more.
	if reErr := upsertBackupAccount(p, acct); reErr != nil {
		return "", err
	}
	return pbAuthWith(p, acct)
}

func pbAuthWith(p Project, acct backupAccount) (string, error) {
	code, body, err := pbCall(http.MethodPost, pbURL(p, "/api/collections/_superusers/auth-with-password"), "",
		map[string]string{"identity": acct.Email, "password": acct.Password})
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("PocketBase rejected the Locket backup account (%s): HTTP %d %s", acct.Email, code, pbErrMessage(body))
	}
	var r struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(body, &r)
	if r.Token == "" {
		return "", fmt.Errorf("PocketBase returned no auth token")
	}
	return r.Token, nil
}

// normalizePBTime turns PocketBase's "2006-01-02 15:04:05.000Z" timestamps into
// RFC3339 so the browser can parse them with `new Date()`.
func normalizePBTime(s string) string {
	for _, layout := range []string{"2006-01-02 15:04:05.000Z", "2006-01-02 15:04:05.999Z", "2006-01-02 15:04:05Z", time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return s
}

func pbBackupsList(p Project, tok string) ([]Backup, error) {
	code, body, err := pbCall(http.MethodGet, pbURL(p, "/api/backups"), tok, nil)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("PocketBase /api/backups returned HTTP %d: %s", code, pbErrMessage(body))
	}
	var raw []Backup
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("unexpected /api/backups response: %v", err)
	}
	for i := range raw {
		raw[i].Modified = normalizePBTime(raw[i].Modified)
	}
	sort.Slice(raw, func(i, j int) bool {
		if raw[i].Modified != raw[j].Modified {
			return raw[i].Modified > raw[j].Modified
		}
		return raw[i].Key > raw[j].Key
	})
	return raw, nil
}

// pbCreateBackup asks PocketBase to create a backup right now and returns the
// new archive (the newest list entry that wasn't there before).
func pbCreateBackup(p Project, tok string) (Backup, error) {
	before, _ := pbBackupsList(p, tok)
	beforeKey, beforeMod := "", ""
	if len(before) > 0 {
		beforeKey, beforeMod = before[0].Key, before[0].Modified
	}
	code, body, err := pbCall(http.MethodPost, pbURL(p, "/api/backups"), tok, map[string]any{})
	if err != nil {
		return Backup{}, err
	}
	if code != http.StatusNoContent && code != http.StatusOK {
		return Backup{}, fmt.Errorf("PocketBase refused the backup (HTTP %d): %s", code, pbErrMessage(body))
	}
	// The create call returns 204 and the archive appears a moment later. A
	// backup taken in the same second can reuse the previous file name — its
	// modification time is refreshed, so compare both.
	for i := 0; i < 100; i++ {
		list, err := pbBackupsList(p, tok)
		if err == nil && len(list) > 0 && (list[0].Key != beforeKey || list[0].Modified != beforeMod) {
			return list[0], nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return Backup{}, fmt.Errorf("PocketBase accepted the backup but no new archive appeared")
}

func pbBackupSchedule(p Project, tok string) (BackupSchedule, error) {
	code, body, err := pbCall(http.MethodGet, pbURL(p, "/api/settings"), tok, nil)
	if err != nil {
		return BackupSchedule{}, err
	}
	if code != http.StatusOK {
		return BackupSchedule{}, fmt.Errorf("PocketBase /api/settings returned HTTP %d", code)
	}
	var s struct {
		Backups BackupSchedule `json:"backups"`
	}
	if err := json.Unmarshal(body, &s); err != nil {
		return BackupSchedule{}, err
	}
	return s.Backups, nil
}

func pbSetBackupSchedule(p Project, tok string, s BackupSchedule) (BackupSchedule, error) {
	// Partial PATCH: PocketBase merges the backups block and leaves every
	// other setting untouched.
	code, body, err := pbCall(http.MethodPatch, pbURL(p, "/api/settings"), tok,
		map[string]any{"backups": map[string]any{"cron": s.Cron, "cronMaxKeep": s.CronMaxKeep}})
	if err != nil {
		return BackupSchedule{}, err
	}
	if code != http.StatusOK {
		return BackupSchedule{}, fmt.Errorf("PocketBase rejected the schedule (HTTP %d): %s", code, pbErrMessage(body))
	}
	return pbBackupSchedule(p, tok)
}

func listBackupsInfo(p Project) BackupsInfo {
	info := BackupsInfo{Backups: []Backup{}, Dir: instanceBackupsDir(p)}
	if err := pbReachable(p); err != nil {
		info.Message = fmt.Sprintf("PocketBase isn't responding on port %s (%v) — backups need the instance running.", p.Port, err)
		return info
	}
	tok, err := pbAuth(p)
	if err != nil {
		info.Message = err.Error()
		return info
	}
	items, err := pbBackupsList(p, tok)
	if err != nil {
		info.Message = err.Error()
		return info
	}
	info.Backups = items
	if sch, err := pbBackupSchedule(p, tok); err == nil {
		info.Schedule = sch
	}
	info.Available = true
	return info
}

// handleInstanceBackups serves everything under /api/instances/<name>/backups:
//
//	GET  …/backups                     → BackupsInfo (list + schedule)
//	POST …/backups                     → create a backup now
//	PUT  …/backups/schedule            → {"cron","cronMaxKeep"} → save schedule
//	GET  …/backups/<key>/download      → stream the zip through Locket auth
//	POST …/backups/<key>/restore       → stop, swap files, start, health-check
func handleInstanceBackups(w http.ResponseWriter, r *http.Request, p Project, rest []string) {
	if *demo {
		handleDemoBackups(w, r, p, rest)
		return
	}

	// …/backups  (no sub-path)
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, listBackupsInfo(p))
		case http.MethodPost:
			createBackupNow(w, p)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		}
		return
	}

	if len(rest) == 1 && rest[0] == "schedule" {
		if r.Method != http.MethodPut && r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		setBackupSchedule(w, r, p)
		return
	}

	key := rest[0]
	if len(rest) == 2 && rest[1] == "download" && r.Method == http.MethodGet {
		downloadBackup(w, r, p, key)
		return
	}
	if len(rest) == 2 && rest[1] == "restore" && r.Method == http.MethodPost {
		restoreBackup(w, p, key)
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
}

func createBackupNow(w http.ResponseWriter, p Project) {
	if err := pbReachable(p); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "PocketBase isn't responding on port " + p.Port + " — is the instance running?"})
		return
	}
	tok, err := pbAuth(p)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	b, err := pbCreateBackup(p, tok)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"backup":  b,
		"output":  fmt.Sprintf("PocketBase created %s (%s) in %s", b.Key, humanBytes(b.Size), instanceBackupsDir(p)),
		"message": "backup created",
	})
}

func setBackupSchedule(w http.ResponseWriter, r *http.Request, p Project) {
	var req struct {
		Cron        string `json:"cron"`
		CronMaxKeep *int   `json:"cronMaxKeep"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body"})
		return
	}
	cron := strings.Join(strings.Fields(req.Cron), " ")
	if cron != "" && len(strings.Fields(cron)) != 5 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cron must have 5 fields — minute hour day-of-month month day-of-week, e.g. \"0 3 * * *\" for daily at 03:00 (or leave empty to turn the schedule off)"})
		return
	}
	keep := 3
	if req.CronMaxKeep != nil {
		keep = *req.CronMaxKeep
	}
	if keep < 0 || keep > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cronMaxKeep must be between 0 and 1000 (0 = keep all)"})
		return
	}
	if err := pbReachable(p); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "PocketBase isn't responding on port " + p.Port + " — is the instance running?"})
		return
	}
	tok, err := pbAuth(p)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	sch, err := pbSetBackupSchedule(p, tok, BackupSchedule{Cron: cron, CronMaxKeep: keep})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	msg := "scheduled backups off"
	if sch.Cron != "" {
		msg = fmt.Sprintf("PocketBase will back up on cron \"%s\" and keep %d", sch.Cron, sch.CronMaxKeep)
		if sch.CronMaxKeep == 0 {
			msg = fmt.Sprintf("PocketBase will back up on cron \"%s\" and keep every backup", sch.Cron)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "schedule": sch, "message": msg})
}

func downloadBackup(w http.ResponseWriter, r *http.Request, p Project, key string) {
	if !backupKeyRe.MatchString(key) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid backup key"})
		return
	}
	tok, err := pbAuth(p)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	// PocketBase gates backup downloads behind a short-lived superuser *file*
	// token: POST /api/files/token → GET /api/backups/<key>?token=…
	code, body, err := pbCall(http.MethodPost, pbURL(p, "/api/files/token"), tok, nil)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	var ft struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(body, &ft)
	if code != http.StatusOK || ft.Token == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not get a PocketBase file token: " + pbErrMessage(body)})
		return
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(pbURL(p, "/api/backups/"+url.PathEscape(key)+"?token="+url.QueryEscape(ft.Token)))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": fmt.Sprintf("PocketBase backup download failed (HTTP %d): %s", resp.StatusCode, pbErrMessage(b))})
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+key+`"`)
	if resp.ContentLength > 0 {
		w.Header().Set("Content-Length", fmt.Sprint(resp.ContentLength))
	}
	_, _ = io.Copy(w, resp.Body)
}

func restoreBackup(w http.ResponseWriter, p Project, key string) {
	out, err := restoreInstanceBackup(p, key)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "output": out})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out, "message": "restored " + key})
}

// ---- restore ---------------------------------------------------------------

// Package vars so tests can stub service control and shorten the waits.
var (
	systemctlRun = func(args ...string) (string, error) {
		out, err := exec.Command("systemctl", args...).CombinedOutput()
		return string(out), err
	}
	waitStopped          = waitPortClosed // returns nil once the instance's port is closed
	restoreStopTimeout   = 20 * time.Second
	restoreHealthTimeout = 30 * time.Second
)

// inspectBackupZip lists the top-level files of a PocketBase backup archive and
// refuses anything that isn't a plain, flat archive with a data.db in it.
func inspectBackupZip(zipPath string) ([]string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("not a valid backup archive: %v", err)
	}
	defer zr.Close()
	var names []string
	hasDB := false
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		if name != filepath.Base(name) || strings.Contains(name, "\\") || strings.HasPrefix(name, ".") {
			return nil, fmt.Errorf("refusing backup archive: unexpected entry %q", name)
		}
		names = append(names, name)
		if name == "data.db" {
			hasDB = true
		}
	}
	if !hasDB {
		return nil, fmt.Errorf("not a PocketBase backup archive: data.db is missing")
	}
	return names, nil
}

func extractBackupZip(zipPath, dir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.Base(f.Name)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, name)
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func chownPocketBase(path string) {
	if os.Geteuid() != 0 {
		return
	}
	if _, err := userLookup("pocketbase"); err != nil {
		return
	}
	_ = exec.Command("chown", "pocketbase:pocketbase", path).Run()
}

func waitPortClosed(port string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 300*time.Millisecond)
		if err != nil {
			return nil
		}
		conn.Close()
		if time.Now().After(deadline) {
			return fmt.Errorf("port %s still accepting connections after %s", port, timeout)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// waitHealthy polls /api/health until the instance is up (a package var so
// tests can stub it).
var waitHealthy = func(p Project, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last string
	for {
		h := checkHealth(context.Background(), p, 2*time.Second)
		if h.Healthy {
			return nil
		}
		last = h.Message
		if time.Now().After(deadline) {
			return fmt.Errorf("instance not healthy after %s: %s", timeout, last)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// sqliteSideFiles are the transient SQLite files that belong to the *current*
// database state. Left in place after a restore they would be replayed onto
// the restored data.db — so they are removed while the service is stopped.
var sqliteSideFiles = []string{
	"data.db-wal", "data.db-shm", "data.db-journal",
	"auxiliary.db-wal", "auxiliary.db-shm", "auxiliary.db-journal",
}

func removeSQLiteSideFiles(dataDir string) {
	for _, f := range sqliteSideFiles {
		_ = os.Remove(filepath.Join(dataDir, f))
	}
}

// restoreInstanceBackup replaces the instance's data with the contents of a
// PocketBase backup archive:
//
//  1. take a safety backup of the current state through PocketBase's API
//  2. stop the systemd unit and wait until the port is closed
//  3. swap the archive's files into the (stopped) data dir and drop stale WAL
//  4. start the unit and wait until it is healthy
//  5. if it does not come up, put the previous files back and start again
//
// Everything happens with the instance stopped — never behind a running
// PocketBase (ADR-008).
func restoreInstanceBackup(p Project, key string) (string, error) {
	if !backupKeyRe.MatchString(key) {
		return "", fmt.Errorf("invalid backup key %q", key)
	}
	var log strings.Builder
	say := func(format string, a ...any) { fmt.Fprintf(&log, format+"\n", a...) }

	dataDir := instanceDataDir(p)
	zipPath := filepath.Join(instanceBackupsDir(p), key)
	if !fileExists(zipPath) {
		return "", fmt.Errorf("backup file not found on this server: %s", zipPath)
	}
	files, err := inspectBackupZip(zipPath)
	if err != nil {
		return "", err
	}
	if err := pbReachable(p); err != nil {
		return "", fmt.Errorf("PocketBase isn't responding on port %s — restore needs the instance running (to take a safety backup first)", p.Port)
	}

	// 1. safety backup of the current state (undo button)
	tok, err := pbAuth(p)
	if err != nil {
		return "", err
	}
	safety, err := pbCreateBackup(p, tok)
	if err != nil {
		return "", fmt.Errorf("could not take a safety backup before restoring: %w", err)
	}
	say("✓ safety backup of the current data: %s", safety.Key)

	svc := "pocketbase-" + p.Name

	// 2. stop
	say("→ stopping %s", svc)
	if out, err := systemctlRun("stop", svc); err != nil {
		return log.String(), fmt.Errorf("could not stop %s: %v: %s", svc, err, strings.TrimSpace(out))
	}
	if err := waitStopped(p.Port, restoreStopTimeout); err != nil {
		_, _ = systemctlRun("start", svc)
		return log.String(), fmt.Errorf("%s did not stop (%v) — restore aborted, nothing was changed", svc, err)
	}
	say("  stopped")

	// 3. stage + swap
	ts := time.Now().UTC().Format("20060102-150405")
	stageDir := filepath.Join(*pbHome, p.Name, ".restore-"+ts)
	prevDir := filepath.Join(*pbHome, p.Name, ".pre-restore-"+ts)
	undo := func() {
		for _, f := range files {
			if src := filepath.Join(prevDir, f); fileExists(src) {
				_ = os.Rename(src, filepath.Join(dataDir, f))
				chownPocketBase(filepath.Join(dataDir, f))
			}
		}
		removeSQLiteSideFiles(dataDir)
		_, _ = systemctlRun("start", svc)
	}
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		undo()
		return log.String(), err
	}
	defer os.RemoveAll(stageDir)
	if err := os.MkdirAll(prevDir, 0o700); err != nil {
		undo()
		return log.String(), err
	}
	if err := extractBackupZip(zipPath, stageDir); err != nil {
		undo()
		return log.String(), fmt.Errorf("could not unpack %s: %v — restoring previous files", key, err)
	}
	for _, f := range files {
		dst := filepath.Join(dataDir, f)
		if fileExists(dst) {
			if err := copyFile(dst, filepath.Join(prevDir, f)); err != nil {
				undo()
				return log.String(), fmt.Errorf("could not keep a copy of %s: %v — restoring previous files", f, err)
			}
		}
		if err := os.Rename(filepath.Join(stageDir, f), dst); err != nil {
			undo()
			return log.String(), fmt.Errorf("could not replace %s: %v — restoring previous files", f, err)
		}
		chownPocketBase(dst)
	}
	removeSQLiteSideFiles(dataDir)
	say("✓ %s unpacked into %s (%d file(s)); previous files kept in %s", key, dataDir, len(files), prevDir)

	// 4. start + health check
	say("→ starting %s", svc)
	if out, err := systemctlRun("start", svc); err != nil {
		say("✗ start failed: %v: %s", err, strings.TrimSpace(out))
		undo()
		return log.String(), fmt.Errorf("could not start %s after restoring: %v — previous files restored", svc, err)
	}
	if err := waitHealthy(p, restoreHealthTimeout); err != nil {
		say("✗ %s did not come up healthy — rolling back to the previous data", svc)
		_, _ = systemctlRun("stop", svc)
		_ = waitStopped(p.Port, 10*time.Second)
		undo()
		if waitHealthy(p, restoreHealthTimeout) == nil {
			say("✓ rolled back — the previous data is back and healthy")
		} else {
			say("✗ rollback did not come up healthy either — check: journalctl -u %s -n 50", svc)
		}
		return log.String(), fmt.Errorf("restore of %s failed: %v (rolled back; the pre-restore safety backup is %s)", key, err, safety.Key)
	}
	say("✓ %s is healthy — restored %s", svc, key)
	say("  previous state is saved as backup %s — restore it to undo", safety.Key)
	return log.String(), nil
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
