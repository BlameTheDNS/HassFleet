package ha

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCoreURL(t *testing.T) {
	answer, status := "", http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/core/info" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("asked %s with %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()

	app := New("http://supervisor/core", "tok")
	app.SupervisorURL = srv.URL
	for in, want := range map[string]string{
		`{"result":"ok","data":{"port":8123,"ssl":false}}`: "http://homeassistant:8123",
		`{"result":"ok","data":{"port":443,"ssl":true}}`:   "https://homeassistant:443",
		`{"result":"ok","data":{}}`:                        "http://homeassistant:8123",
	} {
		answer = in
		if u, err := app.CoreURL(context.Background()); err != nil || u.String() != want {
			t.Errorf("%s: %v %v, want %s", in, u, err, want)
		}
	}
	status = http.StatusForbidden
	if u, err := app.CoreURL(context.Background()); err == nil {
		t.Errorf("refused by the Supervisor: %v", u)
	}

	if u, err := New("https://ha.example.com:8443/", "tok").CoreURL(context.Background()); err != nil || u.String() != "https://ha.example.com:8443" {
		t.Errorf("docker: %v %v", u, err)
	}
}
