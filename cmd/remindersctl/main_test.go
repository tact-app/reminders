package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go.octolab.org/tact/reminders/internal/core"
	"go.octolab.org/tact/reminders/internal/web"
)

func TestUserCommands(t *testing.T) {
	vault := filepath.Join(t.TempDir(), "vault")
	s, err := core.Open(vault, "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(web.Handler(s))
	// Restart the HTTP server and vault midway through the scenario.
	t.Cleanup(func() { ts.Close(); s.Close() })
	call := func(expect bool, args ...string) []byte {
		t.Helper()
		var out, stderr bytes.Buffer
		err := run(context.Background(), append([]string{"--json", "--url", ts.URL}, args...), &out, &stderr)
		if expect != (err == nil) {
			t.Fatalf("%v: %v %s %s", args, err, out.Bytes(), stderr.Bytes())
		}
		return out.Bytes()
	}
	var r core.Item
	item := func(args ...string) core.Item {
		t.Helper()
		var out core.Item
		if err := json.Unmarshal(call(true, args...), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	id := core.NewID()
	r = item("create", "--id", id, "--title", "A note", "--due", "2020-01-01", "--description", "[[Meeting]]")
	call(false, "create", "--id", id, "--title", "A note", "--due", "2020-01-01")
	if r.ID != id || r.Signal != "red" {
		t.Fatal(r)
	}
	for _, view := range []string{"today", "timeline", "gantt", "stack"} {
		var list core.List
		if err := json.Unmarshal(call(true, "list", "--view", view), &list); err != nil || len(list.Reminders) != 1 {
			t.Fatal(err, list)
		}
	}
	r = item("update", id, "--revision", r.Revision, "--deadline", "soft", "--title", "Current")
	if r.Signal != "amber" || r.Title != "Current" {
		t.Fatal(r)
	}
	call(false, "update", id, "--revision", "stale", "--description", "stale")
	call(false, "snooze", id)
	r = item("snooze", id, "--until", time.Now().Add(time.Hour).Format(time.RFC3339))
	if r.Notification {
		t.Fatal(r)
	}
	ts.Close()
	s.Close()
	s, err = core.Open(vault, "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	ts = httptest.NewServer(web.Handler(s))
	if got := item("get", id); got.Revision != r.Revision || got.Description != "[[Meeting]]" {
		t.Fatal(got)
	}
	var n core.List
	if err := json.Unmarshal(call(true, "notifications"), &n); err != nil || len(n.Reminders) != 0 {
		t.Fatal(n, err)
	}
	r = item("snooze", id, "--until", "")
	if !r.Notification {
		t.Fatal(r)
	}
	if !item("complete", id).Done || item("reopen", id).Done {
		t.Fatal("completion round trip")
	}
	call(true, "delete", id)
	call(false, "get", id)
}
