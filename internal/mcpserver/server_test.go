package mcpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.octolab.org/tact/reminders/internal/assistant"
	"go.octolab.org/tact/reminders/internal/core"
	"go.octolab.org/tact/reminders/internal/web"
)

func call(t *testing.T, session *mcp.ClientSession, name string, input any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: input})
	if err != nil {
		t.Fatalf("%s returned a protocol error: %v", name, err)
	}
	return result
}

func success[T any](t *testing.T, session *mcp.ClientSession, name string, input any) T {
	t.Helper()
	res := call(t, session, name, input)
	if res.IsError || len(res.Content) == 0 || res.StructuredContent == nil {
		t.Fatalf("%s failed: %+v", name, res.Content)
	}
	data, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode %s result %s: %v", name, data, err)
	}
	return out
}

type toolError struct {
	Error  string `json:"error"`
	Status int    `json:"status"`
	Hint   string `json:"hint"`
}

func failure(t *testing.T, session *mcp.ClientSession, name string, input any) toolError {
	t.Helper()
	res := call(t, session, name, input)
	if !res.IsError || len(res.Content) == 0 {
		t.Fatalf("%s unexpectedly succeeded: %+v", name, res)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	var out toolError
	if !ok || json.Unmarshal([]byte(text.Text), &out) != nil || out.Error == "" {
		t.Fatalf("%s did not return a JSON error: %+v", name, res.Content)
	}
	return out
}

// Start the actual CLI as an MCP subprocess. Both clients go through the HTTP
// service and touch real Markdown in an isolated vault.
func TestStdioReminderWorkflow(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "remindersctl")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../../cmd/remindersctl").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %s, %v", out, err)
	}
	store, err := core.Open(t.TempDir(), "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	httpServer := httptest.NewServer(web.Handler(store))
	t.Cleanup(httpServer.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, bin, "--url", httpServer.URL, "mcp")
	command.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	}()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.InputSchema == nil || tool.OutputSchema == nil || tool.Annotations == nil ||
			tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Fatalf("%s lacks local tool metadata: %+v", tool.Name, tool)
		}
	}
	slices.Sort(names)
	want := []string{"complete_reminder", "create_reminder", "delete_reminder", "get_reminder", "get_screen", "list_notifications", "list_reminders", "reopen_reminder", "snooze_reminder", "update_reminder"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}

	const title = "Inspect the proof"
	const corrected = "Approve the proof"
	past := time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly)
	item := success[core.Item](t, session, "create_reminder", map[string]string{"due": past, "title": title, "description": "See [[Proofs]]."})
	if !core.ValidID(item.ID) || item.Revision == "" || !item.Notification || item.Signal != "red" {
		t.Fatalf("create returned %+v", item)
	}
	id := map[string]string{"id": item.ID}
	tab := core.NewID()
	screen, err := http.NewRequestWithContext(ctx, http.MethodPut, httpServer.URL+"/api/agent/screens/"+tab, strings.NewReader(`{"view":"today","range":"all","selected_id":"`+item.ID+`","visible_ids":["`+item.ID+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	screen.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(screen)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("share screen: %s", response.Status)
	}
	snap := success[assistant.Snapshot](t, session, "get_screen", map[string]string{"tab": tab})
	if snap.Selected == nil || snap.Selected.ID != item.ID || snap.View != "today" {
		t.Fatalf("wrong screen: %+v", snap)
	}

	for _, view := range []string{"stack", "today", "timeline", "gantt"} {
		list := success[core.List](t, session, "list_reminders", map[string]string{"view": view})
		if len(list.Reminders) != 1 || list.Reminders[0].ID != item.ID {
			t.Fatalf("%s = %+v", view, list)
		}
	}
	if notifications := success[core.List](t, session, "list_notifications", nil); len(notifications.Reminders) != 1 {
		t.Fatalf("missing ready notice: %+v", notifications)
	}
	// An omitted (SDK schema) or empty (handler) revision never fetches a fresh one.
	for _, tool := range []string{"update_reminder", "complete_reminder", "reopen_reminder", "snooze_reminder", "delete_reminder"} {
		input := map[string]string{"id": item.ID}
		if tool == "snooze_reminder" {
			input["until"] = time.Now().Add(time.Hour).Format(time.RFC3339)
		}
		if out := failure(t, session, tool, input); !strings.Contains(out.Error, "revision") {
			t.Fatalf("%s missing revision: %+v", tool, out)
		}
		input["revision"] = ""
		if out := failure(t, session, tool, input); out.Status != 428 {
			t.Fatalf("%s empty revision: %+v", tool, out)
		}
	}
	original := success[core.Item](t, session, "get_reminder", id)
	current := success[core.Item](t, session, "update_reminder", map[string]string{"id": item.ID, "revision": original.Revision, "title": corrected})
	if current.Revision == original.Revision || current.Title != corrected || current.Description != item.Description {
		t.Fatalf("incomplete edit: %+v", current)
	}
	stale := map[string]string{"id": item.ID, "revision": original.Revision}
	if out := failure(t, session, "delete_reminder", stale); out.Status != 409 || !strings.Contains(out.Hint, "get_reminder") {
		t.Fatalf("stale deletion: %+v", out)
	}
	cliJSON, err := exec.CommandContext(ctx, bin, "--url", httpServer.URL, "--json", "get", item.ID).Output()
	var fromCLI core.Item
	if err != nil || json.Unmarshal(cliJSON, &fromCLI) != nil || fromCLI.Revision != current.Revision || fromCLI.Title != corrected {
		t.Fatalf("CLI did not read the MCP edit: %s, %v", cliJSON, err)
	}
	until := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	current = success[core.Item](t, session, "snooze_reminder", map[string]string{"id": item.ID, "revision": current.Revision, "until": until})
	if current.SnoozedUntil != until || current.Notification || !current.Active {
		t.Fatalf("snooze changed the wrong state: %+v", current)
	}
	if list := success[core.List](t, session, "list_notifications", nil); len(list.Reminders) != 0 {
		t.Fatalf("snoozed notification still present: %+v", list)
	}
	current = success[core.Item](t, session, "complete_reminder", map[string]string{"id": item.ID, "revision": current.Revision})
	if !current.Done {
		t.Fatal("complete returned an open reminder")
	}
	current = success[core.Item](t, session, "reopen_reminder", map[string]string{"id": item.ID, "revision": current.Revision})
	if current.Done || !current.Notification {
		t.Fatalf("reopen did not re-enable the notice: %+v", current)
	}
	deleted := success[struct {
		ID      string
		Deleted bool
	}](t, session, "delete_reminder", map[string]string{"id": item.ID, "revision": current.Revision})
	if deleted.ID != item.ID || !deleted.Deleted {
		t.Fatalf("unexpected deletion receipt: %+v", deleted)
	}
	if out := failure(t, session, "get_reminder", id); out.Status != 404 {
		t.Fatalf("get after deletion: %+v", out)
	}
}
