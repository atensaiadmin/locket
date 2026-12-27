package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSchemaTemplatesEmbedded(t *testing.T) {
	tpls := schemaTemplates()
	got := map[string]SchemaTemplate{}
	for _, tp := range tpls {
		got[tp.ID] = tp
	}
	for _, id := range []string{"notes", "saas", "waitlist"} {
		tp, ok := got[id]
		if !ok {
			t.Fatalf("missing embedded template %q (have %v)", id, schemaTemplateIDs())
		}
		if tp.Title == "" || tp.Description == "" || len(tp.Collections) == 0 {
			t.Errorf("%s: incomplete metadata: %+v", id, tp)
		}
		if len(tp.Files) == 0 {
			t.Errorf("%s: no migration files", id)
		}
		for _, f := range tp.Files {
			if !strings.HasSuffix(f, ".js") {
				t.Errorf("%s: unexpected file %q", id, f)
			}
		}
	}
	// Dependency order inside a template matters: collections are created in
	// file-name order, so referenced ones (organizations → projects) must sort first.
	files := got["saas"].Files
	if len(files) != 2 || !strings.Contains(files[0], "organizations") || !strings.Contains(files[1], "projects") {
		t.Errorf("saas files out of order: %v", files)
	}
	if tp, ok := findSchemaTemplate("WAITLIST"); !ok || tp.ID != "waitlist" {
		t.Error("findSchemaTemplate should be case-insensitive")
	}
	if _, ok := findSchemaTemplate("nope"); ok {
		t.Error("unknown id should not resolve")
	}
	if !isBlankTemplate("") || !isBlankTemplate("blank") || isBlankTemplate("notes") {
		t.Error("isBlankTemplate wrong")
	}
}

func TestMaterializeSchemaTemplates(t *testing.T) {
	dir := t.TempDir()
	if err := materializeSchemaTemplates(dir); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	for _, tp := range schemaTemplates() {
		for _, f := range tp.Files {
			b, err := os.ReadFile(filepath.Join(dir, "schema-templates", tp.ID, f))
			if err != nil {
				t.Fatalf("%s/%s not written: %v", tp.ID, f, err)
			}
			if !strings.Contains(string(b), "migrate((app)") || !strings.Contains(string(b), "new Collection(") {
				t.Errorf("%s/%s does not look like a PocketBase migration", tp.ID, f)
			}
		}
	}
	// An admin's own template folder is listed but never overwritten.
	custom := filepath.Join(dir, "schema-templates", "custom")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(custom, "1767225600_created_things.js"), []byte("// mine"), 0o644)
	if err := materializeSchemaTemplates(dir); err != nil {
		t.Fatalf("second materialize: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(custom, "1767225600_created_things.js")); string(b) != "// mine" {
		t.Error("materialize touched a custom template")
	}
	listed := listSchemaTemplates(dir)
	found := false
	for _, tp := range listed {
		if tp.ID == "custom" && len(tp.Files) == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("custom template not listed: %+v", listed)
	}
}

func TestHandleSchemas(t *testing.T) {
	old := *pbHome
	*pbHome = t.TempDir()
	defer func() { *pbHome = old }()

	rec := httptest.NewRecorder()
	handleSchemas(rec, httptest.NewRequest(http.MethodGet, "/api/schemas", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body.String())
	}
	var list []SchemaTemplate
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	ids := map[string]bool{}
	for _, tp := range list {
		ids[tp.ID] = true
	}
	for _, id := range []string{"notes", "saas", "waitlist"} {
		if !ids[id] {
			t.Errorf("GET /api/schemas missing %q", id)
		}
	}
	if _, err := os.Stat(filepath.Join(*pbHome, "schema-templates", "waitlist")); err != nil {
		t.Errorf("GET /api/schemas should materialize templates on disk: %v", err)
	}

	rec = httptest.NewRecorder()
	handleSchemas(rec, httptest.NewRequest(http.MethodPost, "/api/schemas", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d, want 405", rec.Code)
	}
}

func TestCreateProjectUnknownTemplate(t *testing.T) {
	old := *pbHome
	*pbHome = t.TempDir()
	defer func() { *pbHome = old }()
	req := httptest.NewRequest(http.MethodPost, "/api/projects",
		strings.NewReader(`{"name":"demo","port":"8099","domain":"","template":"nope"}`))
	rec := httptest.NewRecorder()
	handleCreateProject(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unknown starter template") {
		t.Errorf("unknown template = %d %s", rec.Code, rec.Body.String())
	}
}
