package runner

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// DefaultAllowHosts is the default-deny egress allowlist (plus the gateway host).
var DefaultAllowHosts = []string{
	"github.com",
	"api.github.com",
	"codeload.github.com",
	"objects.githubusercontent.com",
	"proxy.golang.org",
	"sum.golang.org",
	"registry.npmjs.org",
	"pypi.org",
	"files.pythonhosted.org",
	"crates.io",
	"index.crates.io",
	"static.crates.io",
}

// Allowlist decides whether a host may be contacted from a sandbox.
type Allowlist struct {
	Hosts map[string]struct{}
}

func NewAllowlist(extra ...string) Allowlist {
	a := Allowlist{Hosts: map[string]struct{}{}}
	for _, h := range DefaultAllowHosts {
		a.Hosts[strings.ToLower(h)] = struct{}{}
	}
	for _, h := range extra {
		if h = normalizeHost(h); h != "" {
			a.Hosts[h] = struct{}{}
		}
	}
	return a
}

func normalizeHost(h string) string {
	h = strings.TrimSpace(strings.ToLower(h))
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimPrefix(h, "http://")
	if i := strings.Index(h, "/"); i >= 0 {
		h = h[:i]
	}
	if host, _, err := splitHostPort(h); err == nil {
		h = host
	}
	return h
}

func splitHostPort(h string) (string, string, error) {
	if !strings.Contains(h, ":") {
		return h, "", nil
	}
	// IPv6 not expected in allowlist entries.
	i := strings.LastIndex(h, ":")
	return h[:i], h[i+1:], nil
}

func (a Allowlist) Allows(host string) bool {
	host = normalizeHost(host)
	if host == "" {
		return false
	}
	if _, ok := a.Hosts[host]; ok {
		return true
	}
	return false
}

// Proxy is an HTTP forward proxy that denies hosts outside the allowlist.
type Proxy struct {
	Allow Allowlist
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Hostname()
	if r.Method == http.MethodConnect {
		host = r.Host
	}
	if !p.Allow.Allows(host) {
		http.Error(w, "egress denied", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodConnect {
		// Dial is left to a real deployment. Tests assert the allow decision
		// before any upstream connection.
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.URL.Host == "" {
		http.Error(w, "missing host", http.StatusBadRequest)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, r.URL.String(), r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func HostFromURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("no host in %q", raw)
	}
	return u.Hostname(), nil
}
