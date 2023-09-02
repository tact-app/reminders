package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }
func instant(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}
func testStore(t *testing.T, zone string) (*Store, string) {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, err := Open(dir, "Notes/Reminders", loc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.clock = func() time.Time { return instant("2026-03-08T14:00:00Z") }
	return s, dir
}

func TestWindowAndDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at, deadline, wake, done, signal string
		active, notify                   bool
	}{
		{"2026-03-07T10:00:00Z", "hard", "", "", "upcoming", false, false},
		{"2026-03-07T14:00:00Z", "hard", "", "", "green", true, false},
		{"2026-03-08T05:00:00Z", "hard", "", "", "amber", true, true},
		{"2026-03-09T03:59:59Z", "hard", "", "", "amber", true, true},
		{"2026-03-09T04:00:00Z", "hard", "", "", "red", true, true},
		{"2026-03-09T04:00:00Z", "soft", "", "", "amber", true, true},
		{"2026-03-09T04:00:00Z", "hard", "2026-03-09T05:00:00Z", "", "red", true, false},
		{"2026-03-09T05:00:00Z", "hard", "2026-03-09T05:00:00Z", "", "red", true, true},
		{"2026-03-09T05:00:00Z", "hard", "", "2026-03-08T14:00:00Z", "done", false, false},
	} {
		r := Item{ID: NewID(), Title: "Spring", Start: "2026-03-07T09:00:00-05:00", Due: "2026-03-08", Deadline: tc.deadline, SnoozedUntil: tc.wake, CompletedAt: tc.done}
		if err := r.evaluate(instant(tc.at), loc); err != nil {
			t.Fatal(err)
		}
		if r.Signal != tc.signal || r.Active != tc.active || r.Notification != tc.notify || !r.DueAt.Equal(instant("2026-03-09T04:00:00Z")) {
			t.Errorf("%+v: %+v", tc, r)
		}
	}
}

func TestVaultHandoff(t *testing.T) {
	s, dir := testStore(t, "America/New_York")
	if err := s.InstallTemplates(); err != nil {
		t.Fatal(err)
	}
	paths := []string{"4. Resources/Assets/Templates/Tact/Executing/Reminder.md", "4. Resources/Assets/System/Templates/Tact/Executing/Reminder v1.md"}
	for _, p := range paths {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil || !bytes.Equal(b, template) {
			t.Fatalf("template %s: %v", p, err)
		}
	}
	if other, err := Open(dir, "Other", time.UTC); err == nil {
		other.Close()
		t.Fatal("second writer acquired vault")
	}
	var created []Item
	for range 2 {
		r, err := s.Create(Patch{Title: ptr("A / promise?"), Description: ptr("Notes\n\n## Log\n\n[[Winter]]\n"), Due: ptr("2026-03-08")})
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, r)
	}
	a, b := created[0], created[1]
	if a.ID == b.ID || a.Start != "2026-03-08" || !a.Notification {
		t.Fatal(a, b)
	}
	p := filepath.Join(dir, s.folder, noteName(a))
	renamed := filepath.Join(dir, s.folder, "my name.md")
	if err := os.Rename(p, renamed); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(renamed)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("---\n"), []byte("---\nrelated-person: '[[Ada]]' # hand edited\n"), 1)
	data = bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	if err = os.WriteFile(renamed, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(a.ID, a.Revision, Patch{Title: ptr("stale")}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	read, err := s.Get(a.ID)
	if err != nil || read.Description != a.Description {
		t.Fatal(read, err)
	}
	if _, err = s.Update(a.ID, "", Patch{}); !errors.Is(err, ErrRevision) {
		t.Fatal(err)
	}
	snoozed, err := s.Update(a.ID, read.Revision, Patch{SnoozedUntil: ptr("2026-03-09T20:00:00Z")})
	if err != nil || !snoozed.Active || snoozed.Notification {
		t.Fatal(snoozed, err)
	}
	sleeping, err := s.List("today")
	if err != nil || len(sleeping.Reminders) != 2 {
		t.Fatal(sleeping, err)
	}
	updated, err := s.Update(a.ID, snoozed.Revision, Patch{Due: ptr("2026-03-10"), Title: ptr("Title edit")})
	if err != nil || updated.SnoozedUntil != "" {
		t.Fatal(updated, err)
	}
	after, err := os.ReadFile(renamed)
	if err != nil || !bytes.Contains(after, []byte("related-person: '[[Ada]]' # hand edited\r\n")) || !bytes.Contains(after, []byte("## Log\r\n\r\n[[Winter]]")) {
		t.Fatalf("%s: %v", after, err)
	}
	done, err := s.Update(a.ID, updated.Revision, Patch{Done: ptr(true)})
	if err != nil || !done.Done {
		t.Fatal(done, err)
	}
	for _, view := range []string{"today", "notifications", "timeline", "gantt", "stack"} {
		l, err := s.List(view)
		if err != nil || len(l.Problems) > 0 {
			t.Fatal(l, err)
		}
		want := 1
		if view == "stack" {
			want = 2
		}
		if len(l.Reminders) != want {
			t.Errorf("%s got %d", view, len(l.Reminders))
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, title := range []string{"One", "Two"} {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.Update(b.ID, b.Revision, Patch{Title: &title}); errs <- err }()
	}
	wg.Wait()
	close(errs)
	conflicts := 0
	for e := range errs {
		if errors.Is(e, ErrConflict) {
			conflicts++
		} else if e != nil {
			t.Fatal(e)
		}
	}
	if conflicts != 1 {
		t.Fatal("concurrent stale writers", conflicts)
	}
	copyName := filepath.Join(dir, s.folder, "duplicate.md")
	data, _ = os.ReadFile(renamed)
	if err := os.WriteFile(copyName, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Get(a.ID); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if err = os.WriteFile(copyName, []byte("---\ntags: [type/reminder]\n---\n# Bad\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, s.folder, "personal.md"), []byte("Ordinary note"), 0600); err != nil {
		t.Fatal(err)
	}
	l, err := s.List("stack")
	if err != nil || len(l.Problems) != 1 || !strings.Contains(l.Problems[0], "duplicate.md") {
		t.Fatal(l, err)
	}
	if err = s.Delete(a.ID, done.Revision); err != nil {
		t.Fatal(err)
	}
	trash, err := os.ReadDir(filepath.Join(dir, ".trash"))
	if err != nil || len(trash) != 1 {
		t.Fatal(trash, err)
	}
	if _, err = s.Get(a.ID); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
}

func TestDefaultStartAndExactWarning(t *testing.T) {
	s, _ := testStore(t, "America/New_York")
	if _, err := s.Create(Patch{Title: ptr("outside the last day"), Due: ptr("2026-03-08"), Warn: ptr("2026-03-09")}); !errors.Is(err, ErrInvalid) {
		t.Fatal("exclusive midnight cannot be a warning on the previous day", err)
	}
	r, err := s.Create(Patch{Title: ptr("past"), Due: ptr("2026-02-01")})
	if err != nil || r.Start != "2026-02-01" || r.Signal != "red" {
		t.Fatal(r, err)
	}
	r, err = s.Create(Patch{Title: ptr("available"), Start: ptr("2026-03-08"), Warn: ptr("2026-03-08T16:00:00+02:00"), Due: ptr("2026-03-08T18:00:00+02:00")})
	if err != nil || r.Signal != "amber" {
		t.Fatal(r, err)
	}
	if _, err = s.Update(r.ID, r.Revision, Patch{Warn: ptr("2026-03-10")}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	r, err = s.Update(r.ID, r.Revision, Patch{Done: ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	r, err = s.Update(r.ID, r.Revision, Patch{Done: ptr(false)})
	if err != nil || r.Done || !r.Notification {
		t.Fatal(r, err)
	}
}
