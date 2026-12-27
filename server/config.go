package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Project is one PocketBase instance, as declared in projects.conf.
type Project struct {
	Name   string `json:"name"`
	Port   string `json:"port"`
	Domain string `json:"domain"`
}

// loadProjects parses a projects.conf file.
// Format per line:  <name>  <port>  [domain]   (blank lines + # comments ignored)
// The domain is optional — an instance without one is simply served on its port.
// A malformed line is an error (with its line number) rather than silently
// skipped, so a typo can't make an instance quietly disappear from the fleet.
func loadProjects(path string) ([]Project, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	defer f.Close()

	var projects []Project
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || len(fields) > 3 {
			return nil, fmt.Errorf("%s:%d: expected \"<name> <port> [domain]\", got: %q", path, lineNo, line)
		}
		p := Project{Name: fields[0], Port: fields[1]}
		if len(fields) == 3 {
			p.Domain = strings.ToLower(fields[2])
		}
		projects = append(projects, p)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	// Zero entries is a valid state (e.g. right after `locket init`) — the
	// dashboard shows its guided empty state instead of an error.
	if projects == nil {
		projects = []Project{}
	}
	return projects, nil
}

func findProject(projects []Project, name string) (Project, bool) {
	for _, p := range projects {
		if p.Name == name {
			return p, true
		}
	}
	return Project{}, false
}
