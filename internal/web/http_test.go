package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.octolab.org/tact/reminders/internal/core"
)

func TestServiceContract(t *testing.T) {
	s, err := core.Open(t.TempDir(), "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ts := httptest.NewServer(Handler(s))
	defer ts.Close()
	call := func(method, path, body, rev, origin, host string, want int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, ts.URL+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if host != "" {
			req.Host = host
		}
		if rev != "" {
			req.Header.Set("If-Match", rev)
		}
		res, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s: %d %s, wanted %d", method, path, res.StatusCode, b, want)
		}
		if res.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("private data must not be cached")
		}
		return b
	}
	const p = "/api/reminders"
	call("GET", p, "", "", "", "example.test:1234", 403)
	call("GET", p, "", "", "", "localhost:1", 403)
	call("POST", p, `{"title":"another origin","due":"2030-12-31"}`, "", "https://example.test", "", 403)
	call("POST", p, `{"title":"missing due"}`, "", ts.URL, "", 400)
	call("POST", p, `{"title":"wrong field","due":"2030-12-31","typo":true}`, "", "", "", 400)
	call("POST", p, `{}[]`, "", "", "", 400)
	call("GET", p+"?view=typo", "", "", "", "", 400)
	data := call("POST", p, `{"title":"Reading","due":"2030-12-31"}`, "", ts.URL, "", 201)
	var r core.Item
	if err := json.Unmarshal(data, &r); err != nil || r.ID == "" || r.Revision == "" {
		t.Fatal(string(data), err)
	}
	path := p + "/" + r.ID
	call("PATCH", path, `{"title":"typo"}`, "", "", "", 428)
	call("DELETE", path, "", "", "", "", 428)
	call("PATCH", path, `{"title":"Edit"}`, "stale", "", "", 409)
	call("PATCH", path, `{"title":"Edit"}`, `"`+r.Revision+`"`, "", "", 200)
	call("DELETE", path, "", r.Revision, "", "", 409)
	if err := json.Unmarshal(call("GET", path, "", "", "", "", 200), &r); err != nil || r.Title != "Edit" {
		t.Fatal(r, err)
	}
	call("DELETE", path, "", r.Revision, "", "", 204)
	call("GET", path, "", "", "", "", 404)
	call("GET", "/", "", "", "", "", 200)
}
