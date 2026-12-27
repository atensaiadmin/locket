package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	publicIPMu    sync.Mutex
	publicIPCache struct {
		ip string
		at time.Time
	}
)

// publicIP returns this server's public IP address (best effort, cached 10m).
// It asks api.ipify.org first and falls back to the local outbound interface.
// It is only used to tell the admin whether their domain's A record matches.
func publicIP() string {
	publicIPMu.Lock()
	defer publicIPMu.Unlock()
	if publicIPCache.ip != "" && time.Since(publicIPCache.at) < 10*time.Minute {
		return publicIPCache.ip
	}
	ip := ""
	client := &http.Client{Timeout: 3 * time.Second}
	if resp, err := client.Get("https://api.ipify.org"); err == nil {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			if v := strings.TrimSpace(string(b)); net.ParseIP(v) != nil {
				ip = v
			}
		}
	}
	if ip == "" {
		// A UDP "dial" sends nothing — it only selects the outbound interface.
		if conn, err := net.DialTimeout("udp", "1.1.1.1:80", 2*time.Second); err == nil {
			if a, ok := conn.LocalAddr().(*net.UDPAddr); ok {
				ip = a.IP.String()
			}
			conn.Close()
		}
	}
	if ip != "" {
		publicIPCache.ip = ip
		publicIPCache.at = time.Now()
	}
	return ip
}

// handleDNSCheck resolves a domain and reports whether it points at this
// server — so the admin finds out about DNS mistakes before Caddy does (525).
// Route: GET /api/dns-check?domain=app.example.com  (auth required)
func handleDNSCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if domain == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing domain"})
		return
	}
	if !projectDomainRe.MatchString(domain) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid domain: " + domain})
		return
	}

	serverIP := publicIP()
	resp := map[string]any{
		"domain":         domain,
		"resolves":       false,
		"matches_server": false,
		"addresses":      []string{},
		"server_ip":      serverIP,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, domain)
	if err != nil {
		resp["error"] = err.Error()
	} else if len(addrs) > 0 {
		resp["resolves"] = true
		resp["addresses"] = addrs
		if serverIP != "" {
			for _, a := range addrs {
				if a == serverIP {
					resp["matches_server"] = true
					break
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
