package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPocketBaseReleaseURL(t *testing.T) {
	got, err := pocketBaseReleaseURL("0.40.6", "linux", "amd64")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "https://github.com/pocketbase/pocketbase/releases/download/v0.40.6/pocketbase_0.40.6_linux_amd64.zip"
	if got != want {
		t.Errorf("url = %q, want %q", got, want)
	}
	if _, err := pocketBaseReleaseURL("0.40.6", "darwin", "arm64"); err != nil {
		t.Errorf("darwin/arm64 should be supported: %v", err)
	}
	if _, err := pocketBaseReleaseURL("0.40.6", "plan9", "amd64"); err == nil {
		t.Error("unsupported OS should error")
	}
	if _, err := pocketBaseReleaseURL("0.40.6", "linux", "mips"); err == nil {
		t.Error("unsupported arch should error")
	}
}

func TestProjectsConfStarterParses(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "projects.conf")
	if err := os.WriteFile(p, []byte(projectsConfStarter), 0o644); err != nil {
		t.Fatal(err)
	}
	projects, err := loadProjects(p)
	if err != nil {
		t.Fatalf("starter config should parse: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("starter config has %d projects, want 0", len(projects))
	}
}

func TestInitDryRunCreatesNothing(t *testing.T) {
	dir := t.TempDir()
	pbHome := filepath.Join(dir, "pb")
	var out bytes.Buffer
	code := runInit([]string{"--pbhome", pbHome, "--pocketbase-version", "0.40.6", "--dry-run"}, &out)
	if code != 0 {
		t.Fatalf("dry-run exit = %d, output:\n%s", code, out.String())
	}
	if _, err := os.Stat(pbHome); !os.IsNotExist(err) {
		t.Error("dry-run must not create the PocketBase home")
	}
	for _, want := range []string{"would be created", "would download the official v0.40.6 release", "would create", "Dry run — nothing was changed."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry-run output should contain %q:\n%s", want, out.String())
		}
	}
}

func TestInitKeepWithoutBinaryFails(t *testing.T) {
	pbHome := filepath.Join(t.TempDir(), "pb")
	var out bytes.Buffer
	code := runInit([]string{"--pbhome", pbHome, "--pocketbase-version", "keep"}, &out)
	if code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "no binary at") {
		t.Errorf("output should explain the missing binary:\n%s", out.String())
	}
}
