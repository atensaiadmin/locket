package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// handleUpdate starts the self-updater (scripts/update.sh) in the background.
// Route: POST /api/update  (auth required)
//
// update.sh re-runs install.sh, which restarts locket.service. Running the
// script as a plain child of this process would get it killed when systemd
// stops the service's cgroup, so on Linux we launch it in a transient
// systemd-run unit (outside our cgroup); elsewhere we fall back to nohup.
func handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if *demo {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "updates are disabled in demo mode"})
		return
	}

	script := filepath.Join(*installDir, "scripts", "update.sh")
	if _, err := os.Stat(script); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "update script not found at " + script + " — run `bash " + script + "` on the server (or re-run install.sh)",
		})
		return
	}

	logPath := filepath.Join(*installDir, "update.log")
	how, err := startUpdate(script, logPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not start update: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"started": true,
		"how":     how,
		"log":     logPath,
		"message": "Update started — Locket will restart itself. This page reloads when the new version is up.",
	})
}

// startUpdate launches the updater detached from this process and returns the
// mechanism used ("systemd-run" or "nohup").
func startUpdate(script, logPath string) (string, error) {
	if _, err := exec.LookPath("systemd-run"); err == nil {
		unit := "locket-update-" + strconv.FormatInt(time.Now().Unix(), 10)
		cmd := exec.Command("systemd-run",
			"--unit="+unit,
			"--collect",
			"--no-block",
			"--property=StandardOutput=append:"+logPath,
			"--property=StandardError=append:"+logPath,
			"bash", script,
		)
		if err := cmd.Run(); err == nil {
			return "systemd-run", nil
		}
		// systemd-run unavailable/failed (e.g. not PID 1) — fall through to nohup.
	}
	// nohup + background keeps the script alive if this process exits; note the
	// updater re-runs install.sh which restarts the service itself, so the
	// remaining steps finish from the new unit's install run.
	cmd := exec.Command("bash", "-c", `nohup bash "$1" >"$2" 2>&1 < /dev/null &`, "locket-update", script, logPath)
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return "nohup", nil
}
