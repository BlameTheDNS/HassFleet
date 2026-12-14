package manager

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidAddress(t *testing.T) {
	ok := map[string]string{
		"hassfleet.example.com":        "hassfleet.example.com:7443",
		" hassfleet.example.com:9000 ": "hassfleet.example.com:9000",
		"https://hf.example.com/setup": "hf.example.com:7443",
		"192.168.1.20":                 "192.168.1.20:7443",
		"fd00::5":                      "[fd00::5]:7443",
		"[fd00::5]:7000":               "[fd00::5]:7000",
	}
	for in, want := range ok {
		got, err := validAddress(in, "7443")
		if err != nil || got != want {
			t.Errorf("validAddress(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", "http://", "bad host:7443"} {
		if got, err := validAddress(in, "7443"); err == nil {
			t.Errorf("validAddress(%q) = %q, want an error", in, got)
		}
	}
}

// Static files are checked again on each use, so an upgrade shows at once.
func TestStaticNoCache(t *testing.T) {
	m := newTestManager(t)
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/app.js")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	tag := resp.Header.Get("ETag")
	if resp.Header.Get("Cache-Control") != "no-cache" || tag == "" {
		t.Fatalf("headers: %v", resp.Header)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/app.js", nil)
	req.Header.Set("If-None-Match", tag)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("revalidation: %d", resp.StatusCode)
	}
}
