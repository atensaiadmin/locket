package main

import (
	"fmt"
	"net/http"
	"time"
)

// Demo mode (`locket --demo`): a seeded, read-only sample fleet so the
// dashboard can be explored without PocketBase or systemd. Nothing here
// touches the host — health, ops, history, logs and actions are simulated.

var demoProjects = []Project{
	{Name: "notes", Port: "8091", Domain: "notes.example.com"},
	{Name: "journal", Port: "8092", Domain: "journal.example.com"},
	{Name: "atlas-api", Port: "8093"}, // no domain — served on its port only
}

// demoDown marks the instance that simulates an outage, to show the health reason.
var demoDown = map[string]bool{"atlas-api": true}

// demoInstance is the /api/instances row shape in demo mode.
type demoInstance struct {
	Project
	Health HealthStatus `json:"health"`
	Ops    OpsInfo      `json:"ops"`
}

func demoFindProject(name string) (Project, bool) {
	for _, p := range demoProjects {
		if p.Name == name {
			return p, true
		}
	}
	return Project{}, false
}

func demoInstanceRows() []demoInstance {
	now := time.Now().UTC()
	ops := []OpsInfo{
		{Version: "0.40.6", UptimeSeconds: 3*24*3600 + 4*3600, DiskBytes: 19296256, DiskAvailable: true, BackupCount: 3, LastBackup: now.Add(-2 * time.Hour).Format(time.RFC3339)},
		{Version: "0.40.6", UptimeSeconds: 12*3600 + 20*60, DiskBytes: 6504448, DiskAvailable: true, BackupCount: 1, LastBackup: now.Add(-26 * time.Hour).Format(time.RFC3339)},
		{Version: "0.40.6", UptimeSeconds: 0, DiskBytes: 44986368, DiskAvailable: true, BackupCount: 2, LastBackup: now.Add(-5 * time.Hour).Format(time.RFC3339)},
	}
	rows := make([]demoInstance, 0, len(demoProjects))
	for i, p := range demoProjects {
		h := HealthStatus{Healthy: true, Message: "ok", CheckedAt: now.Format(time.RFC3339)}
		if demoDown[p.Name] {
			h = HealthStatus{
				Healthy:   false,
				Message:   fmt.Sprintf(`Get "http://127.0.0.1:%s/api/health": dial tcp 127.0.0.1:%s: connect: connection refused`, p.Port, p.Port),
				CheckedAt: now.Format(time.RFC3339),
			}
		}
		rows = append(rows, demoInstance{Project: p, Health: h, Ops: ops[i]})
	}
	return rows
}

// demoHistory returns a seeded status-history series (rolling 60 observations).
func demoHistory(name string) []healthPoint {
	const n = 60
	now := time.Now()
	pts := make([]healthPoint, n)
	for i := range pts {
		pts[i] = healthPoint{Time: now.Add(-time.Duration(n-i) * 10 * time.Minute), Healthy: true}
	}
	switch name {
	case "journal": // a short blip in the middle
		for i := 30; i < 34; i++ {
			pts[i].Healthy = false
		}
	case "atlas-api": // went down recently
		for i := 52; i < n; i++ {
			pts[i].Healthy = false
		}
	}
	return pts
}

// demoLogs returns seeded journal-style lines, honouring the level filter and
// line limit like the real logs endpoint.
func demoLogs(name string, lines int, level string) LogResult {
	p, _ := demoFindProject(name)
	type entry struct {
		sev int // 0 error, 1 warn, 2 info
		msg string
	}
	entries := []entry{
		{2, fmt.Sprintf("Server started on http://127.0.0.1:%s", p.Port)},
		{2, "PocketBase v0.40.6 (demo data — nothing here is real)"},
		{2, "Realtime: listening on /api/realtime"},
		{1, "Rate limiter: 10 requests/min applied to /api/collections/notes/records"},
		{2, "GET /api/health 200"},
		{2, "GET /api/collections/notes/records 200"},
		{0, "GET /api/collections/missing/records 404 (simulated error — try the level filter)"},
		{2, "GET /api/health 200"},
	}
	threshold := 2
	switch level {
	case "error":
		threshold = 0
	case "warn":
		threshold = 1
	}
	tags := [...]string{"ERROR", "WARN", "INFO"}
	now := time.Now()
	var out []string
	for i, e := range entries {
		if e.sev > threshold {
			continue
		}
		ts := now.Add(-time.Duration(len(entries)-i) * 2 * time.Minute).Format("2006-01-02T15:04:05Z07:00")
		out = append(out, fmt.Sprintf("%s %s pocketbase[4821]: %s %s", ts, name, tags[e.sev], e.msg))
	}
	if lines > 0 && len(out) > lines {
		out = out[len(out)-lines:]
	}
	return LogResult{Available: true, Lines: out}
}

// demoActionOutput simulates a deploy / restart instead of touching the host.
func demoActionOutput(action, name string) string {
	switch action {
	case "deploy":
		return fmt.Sprintf("==> [demo] deploy %s\n    simulated: git pull --ff-only\n    simulated: migrate up\n    simulated: systemctl restart pocketbase-%s\nDone (demo — nothing was changed).\n", name, name)
	case "restart":
		return fmt.Sprintf("==> [demo] systemctl restart pocketbase-%s: simulated ok\n", name)
	default:
		return ""
	}
}

// demoBackupsInfo returns a seeded backup list + schedule for demo mode.
func demoBackupsInfo(name string) BackupsInfo {
	now := time.Now().UTC()
	type seed struct {
		age  time.Duration
		size int64
	}
	seeds := map[string][]seed{
		"notes":     {{2 * time.Hour, 225839}, {26 * time.Hour, 221402}, {50 * time.Hour, 218904}},
		"journal":   {{26 * time.Hour, 118004}},
		"atlas-api": {{5 * time.Hour, 4498634}, {29 * time.Hour, 4401211}},
	}
	schedules := map[string]BackupSchedule{
		"notes":     {Cron: "0 3 * * *", CronMaxKeep: 7},
		"journal":   {Cron: "", CronMaxKeep: 3},
		"atlas-api": {Cron: "0 3 * * *", CronMaxKeep: 3},
	}
	info := BackupsInfo{
		Available: true,
		Backups:   []Backup{},
		Schedule:  schedules[name],
		Dir:       "/opt/pocketbase/" + name + "/data/backups",
	}
	for _, s := range seeds[name] {
		t := now.Add(-s.age)
		info.Backups = append(info.Backups, Backup{
			Key:      fmt.Sprintf("pb_backup_%s_%s.zip", name, t.Format("20060102150405")),
			Size:     s.size,
			Modified: t.Format(time.RFC3339),
		})
	}
	return info
}

// handleDemoBackups serves the backups endpoints in demo mode: the list is
// sample data, every write action is politely refused.
func handleDemoBackups(w http.ResponseWriter, r *http.Request, p Project, rest []string) {
	if len(rest) == 0 && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, demoBackupsInfo(p.Name))
		return
	}
	if len(rest) == 1 && rest[0] == "schedule" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, demoBackupsInfo(p.Name).Schedule)
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"error": "demo mode — sample data only. Backups, schedules and restores are disabled; install Locket on your server to use them for real.",
	})
}
