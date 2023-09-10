package transfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"go.octolab.org/tact/reminders/internal/control"
	"go.octolab.org/tact/reminders/internal/core"
	"go.octolab.org/tact/reminders/internal/web"
)

func localClient(t *testing.T) *control.Client {
	t.Helper()
	store, err := core.Open(t.TempDir(), "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	server := httptest.NewServer(web.Handler(store))
	t.Cleanup(server.Close)
	client, err := control.New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func exchange(t *testing.T, client *control.Client, args ...string) (report, error) {
	t.Helper()
	var out bytes.Buffer
	err := Run(context.Background(), client, args, &out)
	var r report
	if out.Len() > 0 {
		if e := json.Unmarshal(out.Bytes(), &r); e != nil {
			t.Fatal(e)
		}
	}
	return r, err
}

func actions(r report) []string {
	var out []string
	for _, e := range r.Entries {
		out = append(out, e.Action)
	}
	return out
}

func writeSnapshot(t *testing.T, file string, doc snapshot) {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPortableRoundTripThroughService(t *testing.T) {
	client := localClient(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source.json")
	outfile := filepath.Join(dir, "target.json")
	rows := []record{
		{ID: "apple/native-1", Title: "Shared title", Due: "2027-03-14", Notes: "Bring [[notes]]", Completed: true, CompletedAt: "2027-03-15T09:14:00Z", Unsupported: []string{"flagged"}},
		{ID: "apple/native-2", Title: "Shared title", Due: "2027-03-14T00:00:00+03:00", Notes: "line one\nline two"},
		{ID: "apple/unscheduled", Title: "Unscheduled"},
	}
	writeSnapshot(t, source, snapshot{Version: 1, Reminders: rows})
	preview, err := exchange(t, client, "import", "--file", source)
	if err != nil || !reflect.DeepEqual(actions(preview), []string{"create", "create", "skip"}) || preview.Entries[2].Reason != "no due date" {
		t.Fatalf("preview %#v %v", preview, err)
	}
	if preview.Entries[0].ID == preview.Entries[1].ID || len(preview.Entries[0].Unsupported) != 1 {
		t.Fatal(preview.Entries)
	}
	list, err := client.List(context.Background(), "stack")
	if err != nil || len(list.Reminders) != 0 {
		t.Fatal("preview wrote to service", list, err)
	}
	applied, err := exchange(t, client, "import", "--file", source, "--apply")
	if err != nil || !reflect.DeepEqual(actions(applied), []string{"created", "created", "skip"}) {
		t.Fatalf("apply %#v %v", applied, err)
	}
	again, err := exchange(t, client, "import", "--file", source, "--apply")
	if err != nil || !reflect.DeepEqual(actions(again), []string{"same", "same", "skip"}) {
		t.Fatal(again, err)
	}
	_, err = exchange(t, client, "export", "--file", outfile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(outfile); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("export preview created a file")
	}
	export, err := exchange(t, client, "export", "--file", outfile, "--apply")
	if err != nil || !reflect.DeepEqual(actions(export), []string{"created", "created"}) {
		t.Fatal(export, err)
	}
	doc, err := (exchangeFile{path: outfile}).read(context.Background())
	if err != nil || len(doc.Reminders) != 2 {
		t.Fatal(doc, err)
	}
	restored := localClient(t)
	imported, err := exchange(t, restored, "import", "--file", outfile, "--apply")
	if err != nil || !reflect.DeepEqual(actions(imported), []string{"created", "created"}) {
		t.Fatal(imported, err)
	}
	for _, entry := range preview.Entries[:2] {
		x, err := client.Get(context.Background(), entry.ID)
		if err != nil {
			t.Fatal(err)
		}
		y, err := restored.Get(context.Background(), entry.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(tactRecord(x), tactRecord(y)) {
			t.Errorf("restore lost fields for %s: %#v, %#v", entry.ID, x, y)
		}
	}
	rows[0].Notes = "changed outside Tact"
	rows = append(rows, record{ID: "third", Title: "Third", Due: "2027-06-01"})
	writeSnapshot(t, source, snapshot{Version: 1, Reminders: rows})
	conflict, err := exchange(t, client, "import", "--file", source, "--apply")
	if err == nil || conflict.Entries[0].Action != "conflict" || conflict.Entries[3].Action != "create" {
		t.Fatal(conflict, err)
	}
	list, err = client.List(context.Background(), "stack")
	if err != nil || len(list.Reminders) != 2 {
		t.Fatal("conflicted batch wrote records", list, err)
	}
}

func TestFileChangeIsPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exchange.json")
	file := exchangeFile{path, true}
	ctx := context.Background()
	before, err := file.read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r := record{ID: "foreign", Title: "New", Due: "2027-01-20"}
	writeSnapshot(t, path, snapshot{Version: 1, Reminders: []record{r}})
	if err := file.add(ctx, before, []record{{ID: "other"}}); err == nil {
		t.Fatal("accepted a stale plan")
	}
	current, err := file.read(ctx)
	if err != nil || len(current.Reminders) != 1 || current.Reminders[0].ID != "foreign" {
		t.Fatal(current, err)
	}
	var wg sync.WaitGroup
	var failures [2]error
	for i := range failures {
		wg.Add(1)
		go func() { defer wg.Done(); failures[i] = file.add(ctx, current, []record{{ID: core.NewID()}}) }()
	}
	wg.Wait()
	if (failures[0] == nil) == (failures[1] == nil) {
		t.Fatal(failures)
	}
	latest, err := file.read(ctx)
	if err != nil || len(latest.Reminders) != 2 || latest.Reminders[0].ID != "foreign" {
		t.Fatal(latest, err)
	}
}

func TestIdentityAndUnsupportedData(t *testing.T) {
	const uid = "7e77d305-3661-4f65-b1a8-172bd7e506cb"
	marker := "[tact-reminders:" + uid + "]"
	for _, body := range []string{"", "hello\n", "literal\n\n" + marker} {
		native := record{ID: "native1", Notes: body + "\n\n" + marker}
		id, notes, issue := identity(native)
		if id != uid || notes != body || issue != "" {
			t.Fatal(id, notes, issue)
		}
	}
	id, text, issue := identity(record{ID: "tact:" + uid, Notes: marker})
	if id != uid || text != marker || issue != "" {
		t.Fatal(id, text, issue)
	}
	uncertain := record{ID: "native-ambiguous", Title: "Midnight?", ReadIssue: "ambiguous Apple date"}
	problem := plan("import", []record{uncertain}, nil, true)[0]
	if problem.Action != "skip" || problem.Reason != uncertain.ReadIssue {
		t.Fatal(problem)
	}
	source := []record{{ID: "a", Notes: marker, Title: "Identical", Due: "2027-03-01"}, {ID: "b", Notes: marker, Title: "Identical", Due: "2027-03-01"}}
	planRows := plan("import", source, nil, true)
	if planRows[0].Action != "conflict" || planRows[1].Action != "conflict" {
		t.Fatal(planRows)
	}
	if same(record{Title: "x", Due: "2027-03-01"}, record{Title: "x", Due: "2027-03-01T00:00:00Z"}) {
		t.Fatal("all day conflated with midnight")
	}
	if !same(record{Title: "x", Due: "2027-03-01T03:00:00+03:00"}, record{Title: "x", Due: "2027-03-01T00:00:00Z"}) {
		t.Fatal("equivalent instant")
	}
	entry := plan("export", nil, []core.Item{{ID: uid, Title: "Fine time", Due: "2027-03-01T12:15:00.345Z"}}, true)[0]
	if entry.Due != "2027-03-01T12:15:00Z" || !strings.Contains(strings.Join(entry.Unsupported, " "), "subsecond") {
		t.Fatal(entry)
	}
}

func TestEmptyExportAndUnrecognizedFile(t *testing.T) {
	client := localClient(t)
	path := filepath.Join(t.TempDir(), "exchange.json")
	if _, err := exchange(t, client, "export", "--file", path, "--apply"); err != nil {
		t.Fatal(err)
	}
	doc, err := (exchangeFile{path, false}).read(context.Background())
	if err != nil || doc.Reminders == nil || len(doc.Reminders) != 0 {
		t.Fatal(doc, err)
	}
	data := []byte(`{"version":1,"future":"important","reminders":[]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = exchange(t, client, "export", "--file", path, "--apply"); err == nil {
		t.Fatal("unrecognized data overwritten")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, data) {
		t.Fatal(after, err)
	}
}

type dropReply struct {
	service
	calls int
}

func (c *dropReply) Create(ctx context.Context, p core.Patch) (core.Item, error) {
	c.calls++
	item, err := c.service.Create(ctx, p)
	if c.calls == 2 && err == nil {
		return core.Item{}, errors.New("connection dropped after write")
	}
	return item, err
}

func TestInterruptedImportReplansAppliedRows(t *testing.T) {
	ctx := context.Background()
	client := localClient(t)
	f := exchangeFile{path: filepath.Join(t.TempDir(), "source.json")}
	writeSnapshot(t, f.path, snapshot{Version: 1, Reminders: []record{
		{ID: "one", Title: "First", Due: "2027-02-01"},
		{ID: "two", Title: "Second", Due: "2027-02-02"},
		{ID: "three", Title: "Third", Due: "2027-02-03"},
	}})
	first, err := transfer(ctx, &dropReply{service: client}, f, "import", f.path, false, true)
	if err == nil || !reflect.DeepEqual(actions(*first), []string{"created", "unverified", "create"}) {
		t.Fatal(first, err)
	}
	retry, err := transfer(ctx, client, f, "import", f.path, false, true)
	if err != nil || !reflect.DeepEqual(actions(*retry), []string{"same", "same", "created"}) {
		t.Fatal(retry, err)
	}
	list, err := client.List(ctx, "stack")
	if err != nil || len(list.Reminders) != 3 {
		t.Fatal(list, err)
	}
}
