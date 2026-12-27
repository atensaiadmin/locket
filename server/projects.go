package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	projectNameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`)
	projectDomainRe = regexp.MustCompile(`^([a-z0-9-]+\.)+[a-z]{2,}$`)
	projectEmailRe  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// createProjectReq is the JSON body for POST /api/projects.
type createProjectReq struct {
	Name   string `json:"name"`
	Port   string `json:"port"`
	Domain string `json:"domain"`
	// Optional: create the PocketBase superuser for this instance via
	// `pocketbase superuser upsert`. A blank password means "generate one".
	SuperuserEmail    string `json:"superuser_email"`
	SuperuserPassword string `json:"superuser_password"`
	// Optional starter schema blueprint id (see schemas.go); "" or "blank" = none.
	Template string `json:"template"`
}

// validateProjectInput sanity-checks the fields before anything touches disk.
func validateProjectInput(name, port, domain string) error {
	if !projectNameRe.MatchString(name) {
		return fmt.Errorf("invalid name %q — 2-63 chars, lowercase letters/digits/hyphens, must start with a letter", name)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1024 || n > 65535 {
		return fmt.Errorf("invalid port %q — use a number between 1024 and 65535", port)
	}
	// The domain is optional — leave it blank to serve the instance on its port only.
	if domain != "" && !projectDomainRe.MatchString(domain) {
		return fmt.Errorf("invalid domain %q — use a hostname like app.example.com (or leave it blank for a port-only instance)", domain)
	}
	return nil
}

// portAvailable reports whether nothing is currently listening on the port on
// this host's loopback interface. Used to reject a busy port before add.sh runs.
func portAvailable(port string) bool {
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// handleSuggestPort returns the first free port at or above max(existing)+1.
// Route: GET /api/projects/suggest-port  (auth required)
func handleSuggestPort(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	maxPort := 8090
	if projects, err := loadProjects(*configPath); err == nil {
		for _, p := range projects {
			if n, err := strconv.Atoi(p.Port); err == nil && n > maxPort {
				maxPort = n
			}
		}
	}
	for p := maxPort + 1; p <= 65535; p++ {
		port := strconv.Itoa(p)
		if portAvailable(port) {
			writeJSON(w, http.StatusOK, map[string]any{"port": port})
			return
		}
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "no free port found"})
}

// handleCreateProject provisions a new PocketBase instance via add.sh.
// Route: POST /api/projects  (auth required)
func handleCreateProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if *demo {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "creating projects is disabled in demo mode"})
		return
	}

	var req createProjectReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body"})
		return
	}
	req.Name = strings.ToLower(strings.TrimSpace(req.Name))
	req.Port = strings.TrimSpace(req.Port)
	req.Domain = strings.ToLower(strings.TrimSpace(req.Domain))
	req.SuperuserEmail = strings.ToLower(strings.TrimSpace(req.SuperuserEmail))
	req.Template = strings.ToLower(strings.TrimSpace(req.Template))

	if err := validateProjectInput(req.Name, req.Port, req.Domain); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}

	if req.SuperuserEmail != "" || req.SuperuserPassword != "" {
		if req.SuperuserEmail == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "superuser email is required when setting a superuser password"})
			return
		}
		if !projectEmailRe.MatchString(req.SuperuserEmail) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid superuser email: " + req.SuperuserEmail})
			return
		}
		if req.SuperuserPassword != "" && len(req.SuperuserPassword) < 8 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "superuser password must be at least 8 characters (leave it blank to generate one)"})
			return
		}
	}

	// Starter schema blueprint: must be one we ship (or one an admin added to
	// <pbhome>/schema-templates), and it has to be on disk for add.sh to copy
	// into the new instance's pb_migrations/.
	var tpl SchemaTemplate
	hasTemplate := false
	if !isBlankTemplate(req.Template) {
		t, ok := findSchemaTemplate(req.Template)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "unknown starter template: " + req.Template + " — available: " + schemaTemplateIDs(),
			})
			return
		}
		if err := materializeSchemaTemplates(*pbHome); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not write schema templates: " + err.Error()})
			return
		}
		tpl, hasTemplate = t, true
		req.Template = t.ID
	}

	// Reject duplicates against the live projects.conf.
	projects, err := loadProjects(*configPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	for _, p := range projects {
		if p.Name == req.Name {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "project already exists: " + req.Name})
			return
		}
		if p.Port == req.Port {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "port already in use: " + req.Port})
			return
		}
	}
	if !portAvailable(req.Port) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "port " + req.Port + " is already in use on this server — pick a free one",
		})
		return
	}

	// Run the provisioning script (whitelisted path, validated args).
	// Pass PB_HOME explicitly so the script uses the same home as the server
	// (--pbhome) instead of its own compiled-in default.
	script := filepath.Join(*pbHome, "scripts", "add.sh")
	cmd := exec.Command("bash", script, req.Name, req.Port, req.Domain, req.Template)
	cmd.Env = append(os.Environ(), "PB_HOME="+*pbHome)
	out, err := cmd.CombinedOutput()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error":  "add.sh failed: " + err.Error(),
			"output": string(out),
		})
		return
	}
	resp := map[string]any{
		"ok":     true,
		"output": string(out),
		"instance": map[string]string{
			"name":   req.Name,
			"port":   req.Port,
			"domain": req.Domain,
		},
	}

	if hasTemplate {
		resp["schema"] = map[string]any{
			"id":          tpl.ID,
			"title":       tpl.Title,
			"collections": tpl.Collections,
		}
	}

	// Optional: create the PocketBase superuser with the official CLI so /_/
	// is ready to log in to. A blank password is generated and shown once in
	// the connect card — Locket never stores it.
	if req.SuperuserEmail != "" {
		// A brand-new instance runs its first-boot migrations as soon as it
		// starts. Wait until it is healthy before running the superuser CLI —
		// otherwise both processes initialise the fresh SQLite file at once
		// (SQLITE_BUSY, and the instance can crash on first start).
		if err := waitHealthy(Project{Name: req.Name, Port: req.Port}, 30*time.Second); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error": "the instance was created, but it did not become healthy within 30s: " + err.Error() +
					" — check: journalctl -u pocketbase-" + req.Name + " (then retry the superuser with: " + superuserRetryHint(req.Name, req.SuperuserEmail) + ")",
				"output": string(out),
			})
			return
		}
		pw := req.SuperuserPassword
		generated := false
		if pw == "" {
			pw = generatePassword(20)
			generated = true
		}
		suOut, suErr := upsertSuperuser(req.Name, req.SuperuserEmail, pw)
		resp["output"] = string(out) + "\n==> creating the superuser " + req.SuperuserEmail + " (pocketbase superuser upsert)\n" + suOut
		if suErr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error": "the instance was created and is running, but creating the superuser failed: " +
					suErr.Error() + " — retry with: " + superuserRetryHint(req.Name, req.SuperuserEmail),
				"output": string(out) + suOut,
			})
			return
		}
		su := map[string]any{"email": req.SuperuserEmail, "generated": generated}
		if generated {
			su["password"] = pw // shown once in the connect card
		}
		resp["superuser"] = su
	}
	writeJSON(w, http.StatusOK, resp)
}

// upsertSuperuser creates (or updates) a PocketBase superuser via the official
// CLI (`pocketbase superuser upsert`). It never touches PocketBase internals.
func upsertSuperuser(name, email, password string) (string, error) {
	pbBin := filepath.Join(*pbHome, "pocketbase")
	dataDir := filepath.Join(*pbHome, name, "data")
	args := []string{"superuser", "upsert", email, password, "--dir=" + dataDir}

	out, err := runPocketBaseCLI(pbBin, args...)
	return string(out), err
}

// superuserRetryHint is the manual command to retry a failed superuser upsert.
func superuserRetryHint(name, email string) string {
	return fmt.Sprintf("pocketbase superuser upsert %s '<password>' --dir=%s", email, filepath.Join(*pbHome, name, "data"))
}

// generatePassword returns n random characters from a URL/JS-safe alphabet.
func generatePassword(n int) string {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}
