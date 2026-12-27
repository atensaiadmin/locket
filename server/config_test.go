package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConf(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "projects.conf")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadProjectsCommentsAndOptionalDomain(t *testing.T) {
	p := writeConf(t, `# <name>  <port>  [domain]
prodlogonline   8091    prodlogonline.atensai.com
journal 8092

atlas 8093 Atlas.Example.com
`)
	projects, err := loadProjects(p)
	if err != nil {
		t.Fatalf("loadProjects: %v", err)
	}
	if len(projects) != 3 {
		t.Fatalf("got %d projects, want 3", len(projects))
	}
	if got := projects[0]; got.Name != "prodlogonline" || got.Port != "8091" || got.Domain != "prodlogonline.atensai.com" {
		t.Errorf("projects[0] = %+v", got)
	}
	if got := projects[1]; got.Name != "journal" || got.Port != "8092" || got.Domain != "" {
		t.Errorf("projects[1] = %+v (domain should be optional)", got)
	}
	if got := projects[2]; got.Domain != "atlas.example.com" {
		t.Errorf("projects[2].Domain = %q, want lowercased host", got.Domain)
	}
}

func TestLoadProjectsRejectsMalformedLine(t *testing.T) {
	p := writeConf(t, "good 8091 good.example.com\nbroken\n")
	_, err := loadProjects(p)
	if err == nil {
		t.Fatal("expected an error for a malformed line, got nil")
	}
	for _, want := range []string{"projects.conf:2", `expected "<name> <port> [domain]"`, "broken"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should contain %q", err.Error(), want)
		}
	}

	p = writeConf(t, "too many fields here 8091 example.com\n")
	if _, err := loadProjects(p); err == nil || !strings.Contains(err.Error(), ":1:") {
		t.Errorf("expected line-1 error for too many fields, got %v", err)
	}
}

func TestLoadProjectsErrorsAndEmpty(t *testing.T) {
	if _, err := loadProjects(filepath.Join(t.TempDir(), "missing.conf")); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Errorf("missing file error = %v", err)
	}
	// Zero entries is a valid state (a fresh `locket init` config).
	p := writeConf(t, "# only comments\n\n")
	projects, err := loadProjects(p)
	if err != nil || len(projects) != 0 {
		t.Errorf("comment-only config: projects=%v err=%v, want 0 projects and no error", projects, err)
	}
}
