package assistant

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.octolab.org/tact/reminders/internal/core"
)

type modelField struct {
	Field string `json:"field"`
	Value string `json:"value"`
}
type modelReply struct {
	Answer   string       `json:"answer"`
	Action   string       `json:"action"`
	TargetID string       `json:"target_id"`
	View     string       `json:"view"`
	Fields   []modelField `json:"fields"`
}
type Change struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type Preview struct {
	Start   string    `json:"start"`
	Due     string    `json:"due"`
	StartAt time.Time `json:"start_at"`
	DueAt   time.Time `json:"due_at"`
	Signal  string    `json:"signal"`
	Warn    string    `json:"warn"`
	WarnAt  time.Time `json:"warn_at"`
}

type Proposal struct {
	ExpiresAt time.Time `json:"expires_at"`
	Preview   *Preview  `json:"preview,omitempty"`
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Title     string    `json:"title"`
	TargetID  string    `json:"target_id"`
	Changes   []Change  `json:"changes"`
}
type pending struct {
	Proposal
	revision       string
	sourceID       string
	sourceRevision string
	patch          core.Patch
}

func badModel(message string) error { return fmt.Errorf("%w: %s", ErrProvider, message) }

func patchFor(m modelReply, selected core.Item) (core.Patch, error) {
	var p core.Patch
	targets := map[string]**string{
		"title": &p.Title, "description": &p.Description, "due": &p.Due, "start": &p.Start, "deadline": &p.Deadline, "warn": &p.Warn,
	}
	if m.Action == "snooze" {
		targets = map[string]**string{"snoozed_until": &p.SnoozedUntil}
	}
	for _, f := range m.Fields {
		dest, ok := targets[f.Field]
		if !ok || *dest != nil {
			return p, badModel("unrecognized or repeated field")
		}
		if utf8.RuneCountInString(f.Value) > maxDescription {
			return p, badModel("proposed value exceeds the shared context limit")
		}
		if f.Field == "description" && utf8.RuneCountInString(selected.Description) > maxDescription {
			return p, badModel("open the full description in the editor before replacing it")
		}
		v := f.Value
		*dest = &v
	}
	switch m.Action {
	case "create":
		if p.Title == nil || p.Due == nil {
			return p, badModel("creating a reminder requires title and due")
		}
		id := core.NewID()
		p.ID = &id
	case "update":
		if len(m.Fields) == 0 {
			return p, badModel("empty update")
		}
	case "snooze":
		if p.SnoozedUntil == nil {
			return p, badModel("a snooze needs snoozed_until")
		}
	case "complete", "reopen", "delete":
		if len(m.Fields) > 0 {
			return p, badModel("unexpected fields on a single-purpose action")
		}
		if m.Action != "delete" {
			done := m.Action == "complete"
			p.Done = &done
		}
	default:
		return p, badModel("unrecognized action")
	}
	return p, nil
}

func changes(before, after core.Item, create bool) []Change {
	var out []Change
	fields := []Change{
		{"title", before.Title, after.Title}, {"description", before.Description, after.Description}, {"start", before.Start, after.Start},
		{"due", before.Due, after.Due}, {"warn", before.Warn, after.Warn}, {"deadline", before.Deadline, after.Deadline}, {"snoozed_until", before.SnoozedUntil, after.SnoozedUntil},
	}
	for _, f := range fields {
		if f.Before != f.After {
			out = append(out, f)
		}
	}
	if !create && before.Done != after.Done {
		out = append(out, Change{"done", strconv.FormatBool(before.Done), strconv.FormatBool(after.Done)})
		completed := after.CompletedAt
		if after.Done {
			completed = "at approval"
		}
		out = append(out, Change{"completed_at", before.CompletedAt, completed})
	}
	return out
}

func (s *Service) interpret(m modelReply, snap Snapshot, selected core.Item) (Reply, *pending, error) {
	fail := func(msg string) (Reply, *pending, error) { return Reply{}, nil, badModel(msg) }
	if strings.TrimSpace(m.Answer) == "" || utf8.RuneCountInString(m.Answer) > 6000 {
		return fail("empty or oversized answer")
	}
	reply := Reply{Answer: m.Answer}
	if m.Action == "answer" {
		if m.TargetID != "" || m.View != "" || len(m.Fields) != 0 {
			return fail("unexpected operation on a read-only answer")
		}
		return reply, nil, nil
	}
	if m.Action == "navigate" {
		if !validView(m.View) || len(m.Fields) != 0 {
			return fail("invalid navigation")
		}
		if m.TargetID != "" && m.TargetID != snap.SelectedID && !slices.ContainsFunc(snap.Visible, func(r Row) bool { return r.ID == m.TargetID }) && !slices.ContainsFunc(snap.Overview, func(r Row) bool { return r.ID == m.TargetID }) {
			return fail("navigation target is outside the shared screen")
		}
		reply.Navigate = &Navigation{View: m.View, SelectedID: m.TargetID}
		return reply, nil, nil
	}
	create := m.Action == "create"
	if m.View != "" || (create && m.TargetID != "") || (!create && (selected.ID == "" || m.TargetID != selected.ID)) {
		return fail("this proposal must address the selected reminder")
	}
	patch, err := patchFor(m, selected)
	if err != nil {
		return Reply{}, nil, err
	}
	base := selected
	if create {
		base = core.Item{}
	}
	p := &pending{Proposal: Proposal{ID: core.NewID(), Action: m.Action, Title: base.Title, TargetID: base.ID, ExpiresAt: s.clock().Add(proposalTTL)}, patch: patch, revision: base.Revision, sourceID: selected.ID, sourceRevision: selected.Revision}
	if m.Action == "delete" {
		p.Changes = []Change{{Field: "reminder", Before: base.Title, After: "deleted"}}
	} else {
		after, err := s.store.Preview(base, patch, snap.Now, create)
		if err != nil {
			return Reply{}, nil, badModel("invalid proposed reminder: " + err.Error())
		}
		if create {
			// Pin defaults to the preview even if approval crosses local midnight.
			p.patch.Start = &after.Start
			p.Title, p.TargetID = after.Title, after.ID
		}
		p.Preview = &Preview{Start: after.Start, Due: after.Due, StartAt: after.StartAt, DueAt: after.DueAt, Signal: after.Signal, Warn: after.Warn, WarnAt: after.WarnAt}
		p.Changes = changes(base, after, create)
		if len(p.Changes) == 0 {
			return fail("the proposal would change no fields")
		}
	}
	display := p.Proposal
	display.Changes = slices.Clone(p.Changes)
	reply.Proposal = &display
	return reply, p, nil
}
