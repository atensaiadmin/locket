package main

import (
	"net"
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
