package web

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.octolab.org/tact/reminders/internal/core"
)

// The substitute CLI forks a child which would leave a marker after a cancelled
// HTTP request. Checking only the parent's exit misses process-tree leaks.
func TestAgentHTTPDisconnectStopsNativeChildren(t *testing.T) {
	dir := t.TempDir()
	started, escaped := filepath.Join(dir, "started"), filepath.Join(dir, "escaped")
	script := "#!/bin/sh\n(/bin/sleep 0.8; echo late > " + strconv.Quote(escaped) + ") &\necho ready > " + strconv.Quote(started) + "\nwait\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	store, err := core.Open(t.TempDir(), "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	ts := httptest.NewServer(Handler(store))
	t.Cleanup(ts.Close)
	path := ts.URL + "/api/agent/screens/" + core.NewID()
	request := func(ctx context.Context, method, url, data string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewBufferString(data))
		if err != nil {
			return 0, nil, err
		}
		if data != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := ts.Client().Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		return resp.StatusCode, raw, err
	}
	if code, _, err := request(t.Context(), "GET", ts.URL+"/api/agent/providers", ""); err != nil || code != 200 {
		t.Fatal(code, err)
	}
	if code, body, err := request(t.Context(), "PUT", path, `{"view":"stack","range":"all","visible_ids":[],"unknown":1}`); err != nil || code != 400 || !json.Valid(body) {
		t.Fatal(code, string(body), err)
	}
	if code, body, err := request(t.Context(), "PUT", path, `{"view":"stack","range":"all","visible_ids":[]}`); err != nil || code != 200 {
		t.Fatal(code, string(body), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		_, _, err := request(ctx, "POST", path+"/ask", `{"provider":"claude","prompt":"Synthetic cancellation"}`)
		finished <- err
	}()
	until := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("provider failed to start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-finished; err == nil {
		t.Fatal("HTTP request did not cancel")
	}
	time.Sleep(time.Second)
	if _, err := os.Stat(escaped); !os.IsNotExist(err) {
		t.Fatal("provider child survived the HTTP request", err)
	}
}
