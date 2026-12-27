package main

import (
	"net/http"
	"os"
	"strings"
)

// handleSettings returns read-only server details for the Settings panel.
// Route: GET /api/settings  (auth required)
func handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	source := "none"
	switch {
	case strings.TrimSpace(os.Getenv("LOCKET_TOKEN")) != "":
		source = "env"
	case keyIsSet():
		source = "file"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":     Version,
		"config":      *configPath,
		"pbhome":      *pbHome,
		"install_dir": *installDir,
		"auth_file":   *authFile,
		"auth_source": source,
		"demo":        *demo,
	})
}
