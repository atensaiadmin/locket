package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const pocketBaseRepo = "pocketbase/pocketbase"

const projectsConfStarter = `# Locket / PocketBase fleet — one line per instance:
#   <name>  <port>  [domain]        (domain is optional)
#
# Example:
#   myapp   8091   myapp.example.com
#   notes   8092
`

// runInit implements `locket init` — bootstraps a PocketBase home on a server:
// the official PocketBase release binary, a starter projects.conf, the
// project-template scaffold, the pocketbase system user and the backup dir.
// It only uses official PocketBase release artifacts (never PocketBase
// internals) — see ADR-008.
func runInit(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("locket init", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		fmt.Fprintln(out, "Usage: locket init [--pbhome dir] [--config path] [--pocketbase-version latest|keep|X.Y.Z] [--dry-run]")
		fs.PrintDefaults()
	}
	pbDir := fs.String("pbhome", *pbHome, "PocketBase home directory to create")
	cfgPath := fs.String("config", "", "path to projects.conf (default: <pbhome>/projects.conf)")
	pbVer := fs.String("pocketbase-version", "latest", "PocketBase version to install: latest, keep, or X.Y.Z")
	dryRun := fs.Bool("dry-run", false, "show what would be done without changing anything")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *cfgPath == "" {
		*cfgPath = filepath.Join(*pbDir, "projects.conf")
	}

	failed := 0
	ok := func(format string, a ...any) { fmt.Fprintf(out, "  ✓ "+format+"\n", a...) }
	note := func(format string, a ...any) { fmt.Fprintf(out, "  – "+format+"\n", a...) }
	fail := func(format string, a ...any) {
		failed++
		fmt.Fprintf(out, "  ✗ "+format+"\n", a...)
	}

	if _, err := pocketBaseReleaseURL("0", runtime.GOOS, runtime.GOARCH); err != nil {
		fail("platform     %v", err)
		return 1
	}

	want := strings.TrimPrefix(strings.TrimSpace(*pbVer), "v")
	fmt.Fprintf(out, "Locket %s — init → %s\n\n", Version, *pbDir)

	// ---- PocketBase home ----
	if isDir(*pbDir) {
		ok("pbhome       %s (exists)", *pbDir)
	} else if *dryRun {
		ok("pbhome       %s (would be created)", *pbDir)
	} else if err := os.MkdirAll(*pbDir, 0o755); err != nil {
		fail("pbhome       cannot create %s: %v", *pbDir, err)
	} else {
		ok("pbhome       %s (created)", *pbDir)
	}

	// ---- PocketBase binary (official release only) ----
	pbBin := filepath.Join(*pbDir, "pocketbase")
	current := ""
	if _, err := os.Stat(pbBin); err == nil {
		current = pocketBaseVersionAt(pbBin)
	}
	installBin := false
	target := ""
	switch {
	case want == "keep":
		if current == "" {
			fail("pocketbase   --pocketbase-version keep, but there is no binary at %s", pbBin)
		} else {
			ok("pocketbase   %s (v%s, kept)", pbBin, current)
		}
	case want == "" || want == "latest":
		latest, err := latestPocketBaseRelease()
		if err != nil {
			if current != "" {
				ok("pocketbase   %s (v%s; could not check latest: %v)", pbBin, current, err)
			} else {
				fail("pocketbase   could not resolve the latest PocketBase release: %v", err)
			}
		} else if current == latest {
			ok("pocketbase   %s (v%s, latest)", pbBin, current)
		} else {
			target = latest
			installBin = true
		}
	default:
		if current == want {
			ok("pocketbase   %s (v%s, already installed)", pbBin, current)
		} else {
			target = want
			installBin = true
		}
	}
	if installBin {
		if *dryRun {
			ok("pocketbase   would download the official v%s release → %s", target, pbBin)
		} else if err := downloadPocketBase(pbBin, target); err != nil {
			fail("pocketbase   download of v%s failed: %v", target, err)
		} else {
			ok("pocketbase   %s (v%s, downloaded from the official GitHub release)", pbBin, pocketBaseVersionAt(pbBin))
		}
	}

	// ---- projects.conf ----
	if _, err := os.Stat(*cfgPath); err == nil {
		ok("config       %s (exists)", *cfgPath)
	} else if *dryRun {
		ok("config       would create %s", *cfgPath)
	} else if err := os.WriteFile(*cfgPath, []byte(projectsConfStarter), 0o644); err != nil {
		fail("config       cannot write %s: %v", *cfgPath, err)
	} else {
		ok("config       %s (created — add instances from the dashboard)", *cfgPath)
	}

	// ---- project-template scaffold (add.sh copies this into each new instance) ----
	tplRoot := filepath.Join(*pbDir, "project-template")
	if *dryRun {
		ok("template     would create %s/{pb_hooks,pb_migrations,pb_public}", tplRoot)
	} else {
		var err error
		for _, sub := range []string{"pb_hooks", "pb_migrations", "pb_public"} {
			if e := os.MkdirAll(filepath.Join(tplRoot, sub), 0o755); e != nil {
				err = e
			}
		}
		if err != nil {
			fail("template     could not create %s: %v", tplRoot, err)
		} else {
			ok("template     %s/{pb_hooks,pb_migrations,pb_public}", tplRoot)
		}
	}

	// ---- starter schema blueprints (copied into new instances by add.sh) ----
	schemaRoot := filepath.Join(*pbDir, "schema-templates")
	if *dryRun {
		ok("schemas      would create %s/<starter>/*.js (%s)", schemaRoot, schemaTemplateIDs())
	} else if err := materializeSchemaTemplates(*pbDir); err != nil {
		fail("schemas      could not create %s: %v", schemaRoot, err)
	} else {
		ok("schemas      %s/{%s}", schemaRoot, strings.ReplaceAll(schemaTemplateIDs(), ", ", ","))
	}

	// ---- pocketbase system user (Linux, root only) ----
	if runtime.GOOS == "linux" {
		if _, err := userLookup("pocketbase"); err == nil {
			ok("user         pocketbase (exists)")
		} else if *dryRun {
			ok("user         would create the `pocketbase` system user")
		} else if os.Geteuid() != 0 {
			note("user         not root — skipping the `pocketbase` system user (services run as User=pocketbase)")
		} else if err := createPocketBaseUser(); err != nil {
			fail("user         could not create `pocketbase`: %v", err)
		} else {
			ok("user         pocketbase (created system user)")
		}
	}

	// ---- backup dir ----
	if isDir(backupDir) {
		ok("backups      %s (exists)", backupDir)
	} else if *dryRun {
		ok("backups      would create %s", backupDir)
	} else if err := os.MkdirAll(backupDir, 0o755); err != nil {
		note("backups      could not create %s (optional — needs root): %v", backupDir, err)
	} else {
		ok("backups      %s (created)", backupDir)
	}

	// ---- optional tools ----
	if p, err := exec.LookPath("caddy"); err == nil {
		ok("caddy        %s (optional — for domains / HTTPS)", p)
	} else {
		note("caddy        not found (optional — install Caddy to give instances HTTPS)")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		note("systemd      systemctl not found — instance services need systemd (Linux servers)")
	}
	if !fileExists(filepath.Join(*pbDir, "scripts", "add.sh")) {
		note("scripts      %s/scripts/add.sh not found — run the Locket installer to add the provisioning scripts", *pbDir)
	}

	fmt.Fprintln(out)
	if failed > 0 {
		fmt.Fprintf(out, "Init finished with %d problem(s) — fix the ✗ items and re-run `locket init`.\n", failed)
		return 1
	}
	if *dryRun {
		fmt.Fprintln(out, "Dry run — nothing was changed.")
		return 0
	}
	fmt.Fprintln(out, "PocketBase home is ready.")
	fmt.Fprintln(out, "Next:")
	fmt.Fprintln(out, "  • restart Locket if it is running:  systemctl restart locket")
	fmt.Fprintf(out, "  • open the dashboard → ＋ New Project (or edit %s)\n", *cfgPath)
	fmt.Fprintln(out, "  • diagnose anything:  locket check")
	return 0
}

// pocketBaseVersionAt runs `<bin> --version` for a specific binary (no cache).
func pocketBaseVersionAt(bin string) string {
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return ""
	}
	return normalizePBVersion(string(out))
}

// latestPocketBaseRelease returns the latest PocketBase version (no leading
// "v") from the official GitHub releases API.
func latestPocketBaseRelease() (string, error) {
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+pocketBaseRepo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "locket/"+Version)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", err
	}
	v := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if v == "" {
		return "", fmt.Errorf("empty release tag")
	}
	return v, nil
}

// pocketBaseReleaseURL builds the official release zip URL for a platform.
func pocketBaseReleaseURL(version, goos, goarch string) (string, error) {
	switch goos {
	case "linux", "darwin":
	default:
		return "", fmt.Errorf("unsupported OS %q — `locket init` targets Linux servers (macOS works for local use)", goos)
	}
	switch goarch {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("unsupported architecture %q — PocketBase releases cover amd64 and arm64", goarch)
	}
	return fmt.Sprintf("https://github.com/%s/releases/download/v%s/pocketbase_%s_%s_%s.zip",
		pocketBaseRepo, version, version, goos, goarch), nil
}

// downloadPocketBase fetches the official PocketBase release zip and installs
// its binary to dest (atomically, mode 0755).
func downloadPocketBase(dest, version string) error {
	url, err := pocketBaseReleaseURL(version, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "locket/"+Version)
	client := &http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return fmt.Errorf("release zip: %w", err)
	}
	var file *zip.File
	for _, f := range zr.File {
		if f.Name == "pocketbase" {
			file = f
			break
		}
	}
	if file == nil {
		return fmt.Errorf("binary \"pocketbase\" not found in %s", url)
	}
	rc, err := file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tmp := dest + ".download"
	w, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, rc); err != nil {
		w.Close()
		os.Remove(tmp)
		return err
	}
	if err := w.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func userLookup(name string) (string, error) {
	out, err := exec.Command("id", "-u", name).Output()
	return strings.TrimSpace(string(out)), err
}

func createPocketBaseUser() error {
	useradd, err := exec.LookPath("useradd")
	if err != nil {
		return fmt.Errorf("useradd not found")
	}
	out, err := exec.Command(useradd, "--system", "--no-create-home", "--shell", "/usr/sbin/nologin", "pocketbase").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}
