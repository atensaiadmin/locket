package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleDNSCheckValidation(t *testing.T) {
	rec := httptest.NewRecorder()
	handleDNSCheck(rec, httptest.NewRequest(http.MethodGet, "/api/dns-check", nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "missing domain") {
		t.Errorf("missing domain = %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handleDNSCheck(rec, httptest.NewRequest(http.MethodGet, "/api/dns-check?domain=not%20a%20domain", nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid domain") {
		t.Errorf("invalid domain = %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handleDNSCheck(rec, httptest.NewRequest(http.MethodPost, "/api/dns-check", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d, want 405", rec.Code)
	}
}
