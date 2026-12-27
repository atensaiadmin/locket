package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestValidateProjectInput(t *testing.T) {
	valid := []struct{ name, port, domain string }{
		{"myapp", "8091", "myapp.example.com"},
		{"my-app-2", "1024", "a.b.co"},
		{"myapp", "65535", ""}, // domain is optional
	}
	for _, c := range valid {
		if err := validateProjectInput(c.name, c.port, c.domain); err != nil {
			t.Errorf("validateProjectInput(%+v) unexpected error: %v", c, err)
		}
	}

	invalid := []struct{ name, port, domain, want string }{
		{"MyApp", "8091", "", "invalid name"},
		{"a", "8091", "", "invalid name"},
		{"myapp", "80", "", "invalid port"},
		{"myapp", "abc", "", "invalid port"},
		{"myapp", "70000", "", "invalid port"},
		{"myapp", "8091", "not a domain", "invalid domain"},
		{"myapp", "8091", "localhost", "invalid domain"},
	}
	for _, c := range invalid {
		err := validateProjectInput(c.name, c.port, c.domain)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("validateProjectInput(%+v) = %v, want error containing %q", c, err, c.want)
		}
	}
}

func TestPortAvailableDetectsBusyPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot open a test listener: %v", err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	if portAvailable(port) {
		t.Errorf("portAvailable(%s) = true, but the test listener holds it", port)
	}
}

func TestGeneratePassword(t *testing.T) {
	p := generatePassword(20)
	if len(p) != 20 {
		t.Errorf("len = %d, want 20", len(p))
	}
	for _, r := range p {
		if !strings.ContainsRune("abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789", r) {
			t.Errorf("character %q not in the safe alphabet", r)
		}
	}
	if generatePassword(20) == p {
		t.Error("two generated passwords should differ")
	}
}

func TestCreateProjectSuperuserValidation(t *testing.T) {
	cases := []struct{ body, want string }{
		{`{"name":"demo","port":"8099","domain":"","superuser_email":"not-an-email"}`, "invalid superuser email"},
		{`{"name":"demo","port":"8099","domain":"","superuser_password":"longenough123"}`, "superuser email is required"},
		{`{"name":"demo","port":"8099","domain":"","superuser_email":"a@b.co","superuser_password":"short"}`, "at least 8 characters"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/projects", strings.NewReader(c.body))
		rec := httptest.NewRecorder()
		handleCreateProject(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("body %s → %d %s, want 400 containing %q", c.body, rec.Code, rec.Body.String(), c.want)
		}
	}
}
