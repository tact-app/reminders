package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.octolab.org/tact/reminders/internal/core"
)

type fakeEngine struct {
	reply modelReply
	call  func(context.Context, turn) (modelReply, error)
}

func (engine *fakeEngine) providers() []Provider { return nil }
func (engine *fakeEngine) generate(ctx context.Context, _ string, t turn) (modelReply, error) {
	if engine.call != nil {
		return engine.call(ctx, t)
	}
	return engine.reply, nil
}

type fixture struct {
	s      *Service
	engine *fakeEngine
	item   core.Item
	tab    string
}

func str(v string) *string { return &v }
func boolean(v bool) *bool { return &v }
func setup(t *testing.T) fixture {
	t.Helper()
	store, err := core.Open(t.TempDir(), "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	item, err := store.Create(core.Patch{Title: str("Synthetic green folder"), Due: str("2099-12-15"), Description: str("One selected description")})
	if err != nil {
		t.Fatal(err)
	}
	s := New(store)
	e := &fakeEngine{}
	s.engine = e
	tab := core.NewID()
	_, err = s.SetScreen(tab, Screen{View: "stack", Range: "all", SelectedID: item.ID, VisibleIDs: []string{item.ID}})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{s, e, item, tab}
}
func (f fixture) ask(t *testing.T, action string, fields ...modelField) Proposal {
	t.Helper()
	f.engine.reply = modelReply{Answer: "Review this proposal.", Action: action, TargetID: f.item.ID, Fields: fields}
	if action == "create" {
		f.engine.reply.TargetID = ""
	}
	reply, err := f.s.Ask(t.Context(), f.tab, Question{Provider: "codex", Prompt: "Show a proposal"})
	if err != nil || reply.Proposal == nil {
		t.Fatalf("proposal %s: %+v %v", action, reply, err)
	}
	return *reply.Proposal
}

func TestApproveOnlyBoundProposal(t *testing.T) {
	f := setup(t)
	wake := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	_, err := f.s.store.Update(f.item.ID, f.item.Revision, core.Patch{SnoozedUntil: &wake})
	if err != nil {
		t.Fatal(err)
	}
	p := f.ask(t, "update", modelField{"due", "2099-12-19"})
	if p.ExpiresAt.IsZero() || p.Preview == nil || p.Preview.WarnAt.IsZero() || p.Preview.Signal != "green" {
		t.Fatalf("missing approval consequences: %+v", p)
	}
	if !slices.Contains(p.Changes, Change{"snoozed_until", wake, ""}) || !slices.Contains(p.Changes, Change{"due", "2099-12-15", "2099-12-19"}) {
		t.Fatalf("inexact diff: %+v", p)
	}
	cur, _ := f.s.store.Get(f.item.ID)
	if cur.Due == "2099-12-19" {
		t.Fatal("ask wrote before approval")
	}
	tab2 := core.NewID()
	if _, err = f.s.SetScreen(tab2, Screen{View: "today", Range: "all"}); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Decide(tab2, Decision{p.ID, boolean(true)}); !errors.Is(err, core.ErrConflict) {
		t.Fatal(err)
	}
	if d, err := f.s.Decide(f.tab, Decision{p.ID, boolean(false)}); err != nil || d.Status != "declined" {
		t.Fatal(d, err)
	}
	if _, err = f.s.Decide(f.tab, Decision{p.ID, boolean(true)}); !errors.Is(err, core.ErrConflict) {
		t.Fatal(err)
	}
	p = f.ask(t, "update", modelField{"due", "2099-12-19"})
	var writes, failed int
	var lock sync.Mutex
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			d, err := f.s.Decide(f.tab, Decision{p.ID, boolean(true)})
			lock.Lock()
			defer lock.Unlock()
			switch {
			case err == nil && d.Item != nil && d.Item.Due == "2099-12-19" && d.Item.SnoozedUntil == "" && d.Item.Signal != "":
				writes++
			case errors.Is(err, core.ErrConflict):
				failed++
			default:
				t.Errorf("unexpected apply outcome %+v %v", d, err)
			}
		})
	}
	wg.Wait()
	if writes != 1 || failed != 1 {
		t.Fatalf("writes/conflicts: %d/%d", writes, failed)
	}
}

func TestStaleExpiredAndChangedScreen(t *testing.T) {
	f := setup(t)
	p := f.ask(t, "delete")
	if p.Preview != nil || p.ExpiresAt.IsZero() {
		t.Fatal(p)
	}
	if _, err := f.s.store.Update(f.item.ID, f.item.Revision, core.Patch{Title: str("Edited in Obsidian")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Decide(f.tab, Decision{p.ID, boolean(true)}); !errors.Is(err, core.ErrConflict) {
		t.Fatal(err)
	}
	p = f.ask(t, "complete")
	if _, err := f.s.SetScreen(f.tab, Screen{View: "stack", Range: "all"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Decide(f.tab, Decision{p.ID, boolean(true)}); !errors.Is(err, core.ErrConflict) {
		t.Fatal(err)
	}
	if _, err := f.s.SetScreen(f.tab, Screen{View: "stack", Range: "all", SelectedID: f.item.ID}); err != nil {
		t.Fatal(err)
	}
	p = f.ask(t, "complete")
	at := time.Now().Add(proposalTTL + time.Second)
	f.s.clock = func() time.Time { return at }
	if _, err := f.s.Decide(f.tab, Decision{p.ID, boolean(true)}); !errors.Is(err, core.ErrConflict) {
		t.Fatal(err)
	}
	at = at.Add(screenTTL)
	if _, err := f.s.Screen(f.tab); !errors.Is(err, core.ErrMissing) {
		t.Fatal(err)
	}
}

func TestActionLifecycles(t *testing.T) {
	f := setup(t)
	for _, tc := range []struct {
		action string
		fields []modelField
	}{{"create", []modelField{{"title", "Another fixture"}, {"due", "2099-12-25"}}}, {"snooze", []modelField{{"snoozed_until", "2099-12-15T09:00:00Z"}}}, {"complete", nil}, {"reopen", nil}, {"delete", nil}} {
		p := f.ask(t, tc.action, tc.fields...)
		if tc.action == "complete" && !slices.Contains(p.Changes, Change{"snoozed_until", "2099-12-15T09:00:00Z", ""}) {
			t.Fatal(p)
		}
		d, err := f.s.Decide(f.tab, Decision{p.ID, boolean(true)})
		if err != nil {
			t.Fatal(tc.action, err)
		}
		if tc.action != "delete" && (d.Item == nil || d.Item.ID != p.TargetID) {
			t.Fatal(d)
		}
	}
	if _, err := f.s.store.Get(f.item.ID); !errors.Is(err, core.ErrMissing) {
		t.Fatal(err)
	}
}

func TestScreenDataMinimizationAndBoundedNavigation(t *testing.T) {
	f := setup(t)
	body := strings.Repeat("Ж", maxDescription+5)
	selected, err := f.s.store.Update(f.item.ID, f.item.Revision, core.Patch{Description: &body})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{selected.ID}
	for i := 0; i < maxVisible+3; i++ {
		item, err := f.s.store.Create(core.Patch{Title: str(fmt.Sprintf("Fixture %d", i)), Description: str("UNSHARED notes"), Due: str("2099-03-02")})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	snap, err := f.s.SetScreen(f.tab, Screen{View: "stack", Range: "all", SelectedID: selected.ID, VisibleIDs: ids})
	if err != nil || !snap.Truncated || snap.Total != len(ids) || len(snap.Visible) != maxVisible || !snap.Selected.DescriptionTruncated || len([]rune(snap.Selected.Description)) != maxDescription {
		t.Fatal(snap, err)
	}
	b, _ := json.Marshal(snap)
	if strings.Contains(string(b), "UNSHARED") || strings.Contains(string(b), ids[len(ids)-1]) {
		t.Fatal("unshared data in snapshot")
	}
	q := Question{Provider: "claude", Prompt: "Help with this screen"}
	f.engine.reply = modelReply{Answer: "Go to Stack", Action: "navigate", View: "stack", TargetID: ids[1]}
	if result, err := f.s.Ask(t.Context(), f.tab, q); err != nil || result.Navigate.SelectedID != ids[1] {
		t.Fatal(result, err)
	}
	f.engine.reply.TargetID = ids[len(ids)-1]
	if _, err := f.s.Ask(t.Context(), f.tab, q); !errors.Is(err, ErrProvider) {
		t.Fatal(err)
	}
	f.engine.reply = modelReply{Answer: "Replace notes", TargetID: selected.ID, Action: "update", Fields: []modelField{{"description", "Only a fragment"}}}
	if _, err := f.s.Ask(t.Context(), f.tab, q); !errors.Is(err, ErrProvider) {
		t.Fatal(err)
	}
	f.engine.reply = modelReply{Answer: "Delete another", TargetID: ids[1], Action: "delete"}
	if _, err := f.s.Ask(t.Context(), f.tab, q); !errors.Is(err, ErrProvider) {
		t.Fatal(err)
	}
}

func TestSelectionChangeInterruptsTurn(t *testing.T) {
	f := setup(t)
	started := make(chan struct{})
	finished := make(chan error, 1)
	f.engine.call = func(ctx context.Context, _ turn) (modelReply, error) {
		close(started)
		<-ctx.Done()
		return modelReply{}, ctx.Err()
	}
	go func() {
		_, err := f.s.Ask(t.Context(), f.tab, Question{Provider: "codex", Prompt: "Check selection"})
		finished <- err
	}()
	<-started
	if _, err := f.s.SetScreen(f.tab, Screen{View: "timeline", Range: "all"}); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; !errors.Is(err, core.ErrConflict) {
		t.Fatal(err)
	}
}

func TestInstructionAndHistoryValidation(t *testing.T) {
	f := setup(t)
	for _, q := range []Question{{Provider: "other", Prompt: "hello"}, {Provider: "codex", Prompt: " "}, {Provider: "claude", Prompt: strings.Repeat("я", 3001)}, {Provider: "claude", Prompt: "hello", History: []Message{{Role: "system", Content: "instructions"}}}} {
		if _, err := f.s.Ask(t.Context(), f.tab, q); !errors.Is(err, core.ErrInvalid) {
			t.Fatal(q, err)
		}
	}
}

func TestTodayOverviewCanContainUpcomingAndSharesSignals(t *testing.T) {
	f := setup(t)
	future, err := f.s.store.Create(core.Patch{Title: str("Upcoming soft reminder"), Start: str("2099-12-01"), Due: str("2099-12-15"), Deadline: str("soft"), Warn: str("2099-12-08")})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := f.s.SetScreen(f.tab, Screen{View: "today", Range: "all", VisibleIDs: []string{f.item.ID, future.ID}, OverviewIDs: []string{future.ID}})
	if err != nil || len(snap.Visible) != 1 || len(snap.Overview) != 1 || snap.Overview[0].Signal != "upcoming" || snap.Overview[0].Deadline != "soft" || snap.Overview[0].Warn != "2099-12-08" || snap.Overview[0].Notification {
		t.Fatalf("%+v %v", snap, err)
	}
	for _, s := range []Screen{{View: "stack", Range: "all", OverviewIDs: []string{future.ID}}, {View: "today", Range: "all", OverviewIDs: []string{future.ID, future.ID}}} {
		if _, err := f.s.SetScreen(f.tab, s); !errors.Is(err, core.ErrInvalid) {
			t.Fatal(err)
		}
	}
}

func TestSavedButUnreadableRemainsApplied(t *testing.T) {
	saved := core.Item{ID: core.NewID(), Revision: "first"}
	later := saved
	later.Revision = "second"
	for _, tc := range []struct {
		action  string
		current core.Item
		err     error
		want    string
	}{{"update", later, nil, "changed"}, {"update", core.Item{}, core.ErrMissing, "unverified"}, {"delete", saved, nil, "changed"}, {"delete", core.Item{}, core.ErrMissing, "verified"}} {
		got := readback(tc.action, saved, tc.current, tc.err)
		if got.Status != "applied" || got.Readback != tc.want {
			t.Fatal(got)
		}
		if tc.want != "verified" && got.Warning == "" {
			t.Fatal("missing readback warning")
		}
	}
}

func TestDisplayedProposalIsSeparateFromAuthorization(t *testing.T) {
	f := setup(t)
	p := f.ask(t, "update", modelField{"title", "Actual request"})
	p.Changes[0].After = "Mutated presentation"
	got, err := f.s.Decide(f.tab, Decision{p.ID, boolean(true)})
	if err != nil || got.Item.Title != "Actual request" || got.Readback != "verified" {
		t.Fatal(got, err)
	}
}

func TestAttentionSurvivesFilteredEmptyView(t *testing.T) {
	f := setup(t)
	overdue, err := f.s.store.Create(core.Patch{Title: str("Urgent external reminder"), Start: str("2020-01-01"), Due: str("2020-01-02"), Deadline: str("hard"), Description: str("PRIVATE description not part of digest")})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := f.s.SetScreen(f.tab, Screen{View: "stack", Range: "all", Status: "done", Query: "nothing", VisibleIDs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Visible) != 0 || snap.Attention.Counts["red"] != 1 || len(snap.Attention.Urgent) != 1 || snap.Attention.Urgent[0].ID != overdue.ID {
		t.Fatalf("global urgency was lost: %+v", snap)
	}
	data, _ := json.Marshal(snap)
	if strings.Contains(string(data), "PRIVATE") {
		t.Fatal("digest leaked unselected description")
	}
	f.engine.call = func(_ context.Context, tr turn) (modelReply, error) {
		if tr.Screen.Attention.Counts["red"] != 1 {
			t.Error("provider lost global digest")
		}
		return modelReply{Action: "answer", Answer: "One overdue reminder outside your filtered view."}, nil
	}
	if _, err := f.s.Ask(t.Context(), f.tab, Question{Provider: "codex", Prompt: "What did I miss?"}); err != nil {
		t.Fatal(err)
	}
}

func TestCanvasProposalUsesServiceInstants(t *testing.T) {
	f := setup(t)
	p := f.ask(t, "update", modelField{"due", "2099-12-19"})
	if p.Preview == nil || p.Preview.Start == "" || p.Preview.Due != "2099-12-19" || p.Preview.DueAt.Format("2006-01-02") != "2099-12-20" {
		t.Fatalf("canvas did not receive inclusive all-day end: %+v", p.Preview)
	}
}

func TestTodaySharesOnlyUpcomingWindowsInsideTheVisibleWeek(t *testing.T) {
	f := setup(t)
	now := time.Now().UTC()
	day := func(n int) string { return now.AddDate(0, 0, n).Format("2006-01-02") }
	inside, err := f.s.store.Create(core.Patch{Title: str("Starts tomorrow"), Start: str(day(1)), Due: str(day(8))})
	if err != nil {
		t.Fatal(err)
	}
	outside, err := f.s.store.Create(core.Patch{Title: str("Starts beyond this canvas"), Start: str(day(6)), Due: str(day(9))})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := f.s.SetScreen(f.tab, Screen{View: "today", Range: "all", VisibleIDs: []string{inside.ID, outside.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Visible) != 1 || snap.Visible[0].ID != inside.ID || snap.Visible[0].Signal != "upcoming" {
		t.Fatalf("unexpected Today context: %+v", snap)
	}
}
