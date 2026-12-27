package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Starter schema blueprints: plain PocketBase migration files (pb_migrations)
// plus a schema.json describing them. They are copied into a new instance's
// pb_migrations/ and PocketBase applies them itself on first start — Locket
// never writes to PocketBase's database or reimplements its admin (ADR-008).
//
//go:embed all:schematemplates
var schemaTemplatesFS embed.FS

const schemaTemplatesDir = "schematemplates"

// SchemaTemplate is one starter blueprint offered by the New Project wizard.
type SchemaTemplate struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Collections []string `json:"collections"`
	Files       []string `json:"-"` // migration file names, sorted (applied in this order)
}

type schemaMeta struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Collections []string `json:"collections"`
}

// schemaTemplates returns the blueprints embedded in this binary, sorted by id.
func schemaTemplates() []SchemaTemplate {
	entries, err := fs.ReadDir(schemaTemplatesFS, schemaTemplatesDir)
	if err != nil {
		return nil
	}
	var out []SchemaTemplate
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		t := SchemaTemplate{ID: id, Title: id}
		base := path.Join(schemaTemplatesDir, id)
		if b, err := fs.ReadFile(schemaTemplatesFS, path.Join(base, "schema.json")); err == nil {
			var m schemaMeta
			if json.Unmarshal(b, &m) == nil {
				if m.Title != "" {
					t.Title = m.Title
				}
				t.Description = m.Description
				t.Collections = m.Collections
			}
		}
		files, _ := fs.ReadDir(schemaTemplatesFS, base)
		for _, f := range files {
			if strings.HasSuffix(f.Name(), ".js") {
				t.Files = append(t.Files, f.Name())
			}
		}
		sort.Strings(t.Files)
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// findSchemaTemplate looks a blueprint up by id ("blank"/"" means none).
func findSchemaTemplate(id string) (SchemaTemplate, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, t := range schemaTemplates() {
		if t.ID == id {
			return t, true
		}
	}
	return SchemaTemplate{}, false
}

func isBlankTemplate(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	return id == "" || id == "blank"
}

func schemaTemplateIDs() string {
	var ids []string
	for _, t := range schemaTemplates() {
		ids = append(ids, t.ID)
	}
	return strings.Join(ids, ", ")
}

// materializeSchemaTemplates writes the embedded blueprints to
// <pbhome>/schema-templates/<id>/<file> so add.sh (and anyone reading the
// server) has them as plain files. Locket-managed files are refreshed on every
// call; directories that don't belong to Locket are left alone.
func materializeSchemaTemplates(pbDir string) error {
	for _, t := range schemaTemplates() {
		dir := filepath.Join(pbDir, "schema-templates", t.ID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		for _, f := range t.Files {
			b, err := fs.ReadFile(schemaTemplatesFS, path.Join(schemaTemplatesDir, t.ID, f))
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
				return err
			}
		}
		meta, err := json.MarshalIndent(schemaMeta{Title: t.Title, Description: t.Description, Collections: t.Collections}, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "schema.json"), append(meta, '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// listSchemaTemplates is the embedded list plus any custom template folders an
// admin dropped into <pbhome>/schema-templates/ themselves.
func listSchemaTemplates(pbHome string) []SchemaTemplate {
	out := schemaTemplates()
	known := map[string]bool{}
	for _, t := range out {
		known[t.ID] = true
	}
	entries, err := os.ReadDir(filepath.Join(pbHome, "schema-templates"))
	if err != nil {
		return out
	}
	for _, e := range entries {
		id := e.Name()
		if !e.IsDir() || known[id] || strings.HasPrefix(id, ".") {
			continue
		}
		t := SchemaTemplate{ID: id, Title: id, Description: "Custom template from " + filepath.Join(pbHome, "schema-templates", id)}
		if b, err := os.ReadFile(filepath.Join(pbHome, "schema-templates", id, "schema.json")); err == nil {
			var m schemaMeta
			if json.Unmarshal(b, &m) == nil {
				if m.Title != "" {
					t.Title = m.Title
				}
				if m.Description != "" {
					t.Description = m.Description
				}
				t.Collections = m.Collections
			}
		}
		if files, err := filepath.Glob(filepath.Join(pbHome, "schema-templates", id, "*.js")); err == nil && len(files) > 0 {
			for _, f := range files {
				t.Files = append(t.Files, filepath.Base(f))
			}
			sort.Strings(t.Files)
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// handleSchemas serves the starter list for the New Project wizard.
// Route: GET /api/schemas  (auth required)
func handleSchemas(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if err := materializeSchemaTemplates(*pbHome); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "could not write schema templates: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, listSchemaTemplates(*pbHome))
}
