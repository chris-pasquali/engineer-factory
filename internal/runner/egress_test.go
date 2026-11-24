package runner

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowlistDefaultDeny(t *testing.T) {
	a := NewAllowlist("http://litellm:4000")
	if !a.Allows("github.com") || !a.Allows("proxy.golang.org") || !a.Allows("litellm") {
		t.Fatal("expected allow")
	}
	if a.Allows("evil.example") || a.Allows("169.254.169.254") {
		t.Fatal("expected deny")
	}
}

func TestProxyDeniesThenAllows(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer up.Close()

	host, err := HostFromURL(up.URL)
	if err != nil {
		t.Fatal(err)
	}
	p := &Proxy{Allow: NewAllowlist(host)}

	denied := httptest.NewRequest(http.MethodGet, "http://evil.example/secret", nil)
	rr := httptest.NewRecorder()
	p.ServeHTTP(rr, denied)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("deny got %d", rr.Code)
	}

	allowed := httptest.NewRequest(http.MethodGet, up.URL+"/health", nil)
	rr = httptest.NewRecorder()
	p.ServeHTTP(rr, allowed)
	if rr.Code != http.StatusOK {
		b, _ := io.ReadAll(rr.Body)
		t.Fatalf("allow got %d %s", rr.Code, b)
	}
}
