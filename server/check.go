package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runCheck implements `locket check` — a read-only diagnostic report for a
// server install: it validates the config, the tools Locket relies on, the
// access-key state and (optionally) pings each instance's health endpoint.
// It returns the process exit code: 0 when the config loads, 1 when it doesn't.
func runCheck(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("locket check", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		fmt.Fprintln(out, "Usage: locket check [--config path] [--pbhome dir] [--health=false]")
		fs.PrintDefaults()
	}
	cfgPath := fs.String("config", *configPath, "path to projects.conf")
	pbDir := fs.String("pbhome", *pbHome, "PocketBase home dir")
	doHealth := fs.Bool("health", true, "ping each instance's /api/health endpoint")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	// The shared helpers read the package-level flags; point them at check's values.
	*configPath = *cfgPath
	*pbHome = *pbDir

	ok := true
	bad := 0
	line := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
	status := func(good bool, label, format string, a ...any) {
		mark := "✗"
		if good {
			mark = "✓"
		} else {
			bad++
		}
		fmt.Fprintf(out, "  %s %-12s %s\n", mark, label, fmt.Sprintf(format, a...))
	}
	// note is for informational lines that are neither a pass nor a failure.
	note := func(label, format string, a ...any) {
		fmt.Fprintf(out, "  – %-12s %s\n", label, fmt.Sprintf(format, a...))
	}

	line("Locket %s — check", Version)
	line("")

	// ---- config ----
	projects, err := loadProjects(*configPath)
	if err != nil {
		ok = false
		status(false, "config", "%v", err)
		line("")
		line("  Fix: run `locket init` to create it, or create %s with one line per PocketBase instance:", *configPath)
		line("      <name> <port> <domain>     e.g.  myapp 8091 myapp.example.com")
		line("      (domain is optional:  myapp 8091)")
	} else {
		status(true, "config", "%s (%d project%s)", *configPath, len(projects), plural(len(projects)))
		if len(projects) == 0 {
			note("instances", "none yet — add one from the dashboard (＋ New Project) or edit this file")
		}
		for _, p := range projects {
			dom := p.Domain
			if dom == "" {
				dom = "(no domain — served on its port only)"
			}
			line("             %-20s :%-6s %s", p.Name, p.Port, dom)
		}
	}
	line("")

	// ---- things Locket shells out to ----
	if isDir(*pbHome) {
		status(true, "pbhome", "%s", *pbHome)
	} else {
		status(false, "pbhome", "%s not found — pass --pbhome or check the path", *pbHome)
	}

	pbBin := filepath.Join(*pbHome, "pocketbase")
	if v := pocketBaseVersion(); v != "" {
		status(true, "pocketbase", "%s (v%s)", pbBin, strings.TrimPrefix(v, "v"))
	} else {
		status(false, "pocketbase", "not found at %s — the version column stays empty", pbBin)
	}

	if p, err := exec.LookPath("systemctl"); err == nil {
		status(true, "systemctl", "%s", p)
	} else {
		status(false, "systemctl", "not found — restart/deploy and uptime need systemd (Locket runs on Linux)")
	}
	if p, err := exec.LookPath("journalctl"); err == nil {
		status(true, "journalctl", "%s", p)
	} else {
		status(false, "journalctl", "not found — the Logs button is server-only (systemd)")
	}
	if p, err := exec.LookPath("caddy"); err == nil {
		status(true, "caddy", "%s (optional)", p)
	} else {
		note("caddy", "not found (optional — only needed for domains / automatic HTTPS)")
	}
	if isDir(backupDir) {
		status(true, "backups", "%s", backupDir)
	} else {
		note("backups", "%s not found (optional — backup counts show as –)", backupDir)
	}

	// ---- access key ----
	switch {
	case strings.TrimSpace(os.Getenv("LOCKET_TOKEN")) != "":
		status(true, "access key", "set via the LOCKET_TOKEN environment variable")
	case keyIsSet():
		status(true, "access key", "set (stored hashed in %s)", *authFile)
	case unitHasLockToken():
		status(true, "access key", "set via LOCKET_TOKEN in the systemd unit (locket.service)")
	default:
		note("access key", "not set yet — the first visit asks you to create one")
	}
	line("")

	// ---- health ----
	if len(projects) > 0 && *doHealth {
		line("Health (http://127.0.0.1:<port>/api/health):")
		down := 0
		for _, p := range projects {
			h := checkHealth(context.Background(), p, 2*time.Second)
			if h.Healthy {
				fmt.Fprintf(out, "  ✓ %-20s :%-6s %s\n", p.Name, p.Port, h.Message)
			} else {
				down++
				fmt.Fprintf(out, "  ✗ %-20s :%-6s %s\n", p.Name, p.Port, h.Message)
			}
		}
		line("")
		if down > 0 {
			line("%d of %d instance(s) did not answer. Is PocketBase running?  systemctl status pocketbase-<name>", down, len(projects))
		}
	}

	if !ok {
		line("Problems found above — fix the ✗ items and re-run `locket check`.")
		return 1
	}
	if bad > 0 {
		line("Config is fine. %d environment item(s) marked ✗ above — Locket still runs, but those features stay disabled.", bad)
		return 0
	}
	line("Looks good.")
	return 0
}

// unitHasLockToken reports whether LOCKET_TOKEN is configured in the locket
// systemd unit (or a drop-in). `locket check` runs outside the service and so
// doesn't inherit its Environment= values.
func unitHasLockToken() bool {
	files, _ := filepath.Glob("/etc/systemd/system/locket.service.d/*.conf")
	files = append(files, "/etc/systemd/system/locket.service")
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && strings.Contains(string(b), "Environment=LOCKET_TOKEN=") {
			return true
		}
	}
	return false
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
