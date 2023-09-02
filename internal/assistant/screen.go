// Package assistant connects a bounded screen snapshot to an optional local AI CLI.
// The service remains the only writer of reminder notes.
package assistant

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"go.octolab.org/tact/reminders/internal/core"
)

const (
	maxVisible     = 24
	maxScreenIDs   = 256
	maxDescription = 1200
)

type Screen struct {
	Query        string   `json:"query,omitempty"`
	Status       string   `json:"status,omitempty"`
	View         string   `json:"view"`
	Range        string   `json:"range"`
	SelectedID   string   `json:"selected_id"`
	VisibleIDs   []string `json:"visible_ids"`
	VisibleCount int      `json:"visible_count,omitempty"`
	OverviewIDs  []string `json:"overview_ids,omitempty"`
}

type Row struct {
	WarnAt       time.Time `json:"warn_at"`
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Start        string    `json:"start"`
	Due          string    `json:"due"`
	Signal       string    `json:"signal"`
	Done         bool      `json:"done"`
	Deadline     string    `json:"deadline"`
	Warn         string    `json:"warn"`
	SnoozedUntil string    `json:"snoozed_until"`
	Notification bool      `json:"notification"`
}

type Selection struct {
	Row
	Description          string `json:"description"`
	DescriptionTruncated bool   `json:"description_truncated"`
	Revision             string `json:"revision"`
}

type Attention struct {
	Counts      map[string]int `json:"counts"`
	NearestHard *Row           `json:"nearest_hard,omitempty"`
	Urgent      []Row          `json:"urgent"`
	Truncated   bool           `json:"truncated"`
}

type Snapshot struct {
	Query      string     `json:"query,omitempty"`
	Status     string     `json:"status,omitempty"`
	Attention  Attention  `json:"attention"`
	View       string     `json:"view"`
	Range      string     `json:"range"`
	SelectedID string     `json:"selected_id"`
	Now        time.Time  `json:"now"`
	Timezone   string     `json:"timezone"`
	Visible    []Row      `json:"visible"`
	Overview   []Row      `json:"overview,omitempty"`
	Selected   *Selection `json:"selected"`
	Total      int        `json:"total"`
	Truncated  bool       `json:"truncated"`
}

func validView(v string) bool {
	return slices.Contains([]string{"today", "stack", "timeline", "gantt"}, v)
}
func invalid(msg string) error { return fmt.Errorf("%w: %s", core.ErrInvalid, msg) }
func changed(msg string) error { return fmt.Errorf("%w: %s", core.ErrConflict, msg) }
func clip(s string, n int) (string, bool) {
	for i := range s {
		if n == 0 {
			return s[:i], true
		}
		n--
	}
	return s, false
}

func (s *Screen) validate() error {
	if len([]rune(s.Query)) > 200 || !slices.Contains([]string{"", "all", "active", "done"}, s.Status) {
		return invalid("invalid query or status filter")
	}
	if s.View != "stack" && (s.Query != "" || (s.Status != "" && s.Status != "all")) {
		return invalid("search and status filters require Stack")
	}
	if !validView(s.View) || !slices.Contains([]string{"all", "14", "30"}, s.Range) || len(s.VisibleIDs) > maxScreenIDs {
		return invalid("invalid screen view, range or visible_ids (maximum 256)")
	}
	if s.VisibleCount != 0 && (s.VisibleCount < len(s.VisibleIDs) || (s.VisibleCount > len(s.VisibleIDs) && len(s.VisibleIDs) != maxScreenIDs)) {
		return invalid("visible_count must describe the supplied IDs or a capped 256-ID window")
	}
	s.SelectedID = strings.ToLower(s.SelectedID)
	if s.SelectedID != "" && !core.ValidID(s.SelectedID) {
		return invalid("invalid selected_id")
	}
	if len(s.OverviewIDs) > 3 || (len(s.OverviewIDs) > 0 && s.View != "today") {
		return invalid("only Today accepts up to three overview_ids")
	}
	for _, ids := range [][]string{s.VisibleIDs, s.OverviewIDs} {
		seen := map[string]bool{}
		for i, id := range ids {
			id = strings.ToLower(id)
			if !core.ValidID(id) || seen[id] {
				return invalid("invalid or repeated visible_id")
			}
			ids[i], seen[id] = id, true
		}
	}
	return nil
}

func sameScreen(a, b Screen) bool {
	return a.Query == b.Query && a.Status == b.Status && a.View == b.View && a.Range == b.Range && a.SelectedID == b.SelectedID && a.VisibleCount == b.VisibleCount && slices.Equal(a.VisibleIDs, b.VisibleIDs) && slices.Equal(a.OverviewIDs, b.OverviewIDs)
}

func row(r core.Item) Row {
	return Row{ID: r.ID, Title: r.Title, Due: r.Due, Start: r.Start, Signal: r.Signal, Done: r.Done, Deadline: r.Deadline, Warn: r.Warn, WarnAt: r.WarnAt, SnoozedUntil: r.SnoozedUntil, Notification: r.Notification}
}

// snapshot reads the current domain clock and filters the browser's IDs through
// the requested view. Only the selected record includes editable Markdown text.
func snapshot(store *core.Store, s Screen) (Snapshot, core.Item, error) {
	list, err := store.List(s.View)
	if err != nil {
		return Snapshot{}, core.Item{}, err
	}
	full, err := store.List("stack")
	if err != nil {
		return Snapshot{}, core.Item{}, err
	}
	out := Snapshot{Query: s.Query, Status: s.Status, Attention: attention(full.Reminders, list.Now), View: s.View, Range: s.Range, SelectedID: s.SelectedID, Now: list.Now, Timezone: list.Timezone, Visible: []Row{}}
	present := make(map[string]core.Item, len(list.Reminders))
	for _, r := range list.Reminders {
		present[r.ID] = r
	}
	if s.View == "today" {
		// The UI also shows upcoming windows starting inside its seven-day canvas.
		loc, err := time.LoadLocation(list.Timezone)
		if err != nil {
			return Snapshot{}, core.Item{}, err
		}
		t := list.Now.In(loc)
		end := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 6)
		for _, r := range full.Reminders {
			if !r.Done && r.Signal == "upcoming" && r.StartAt.Before(end) {
				present[r.ID] = r
			}
		}
	}
	for _, id := range s.VisibleIDs {
		if r, ok := present[id]; ok && (s.Status != "done" || r.Done) && (s.Status != "active" || !r.Done) && strings.Contains(strings.ToLower(r.Title), strings.ToLower(s.Query)) {
			out.Total++
			if len(out.Visible) < maxVisible {
				out.Visible = append(out.Visible, row(r))
			}
		}
	}
	if len(s.OverviewIDs) > 0 {
		full, err := store.List("gantt")
		if err != nil {
			return Snapshot{}, core.Item{}, err
		}
		overview := make(map[string]Row, len(s.OverviewIDs))
		for _, r := range full.Reminders {
			if slices.Contains(s.OverviewIDs, r.ID) {
				overview[r.ID] = row(r)
			}
		}
		for _, id := range s.OverviewIDs {
			if r, ok := overview[id]; ok {
				out.Overview = append(out.Overview, r)
			}
		}
	}
	// Above the browser input cap avoid manufacturing authoritative records from
	// a count. The screen can report more rows than this process can identify.
	if s.VisibleCount > len(s.VisibleIDs) {
		out.Truncated = true
	}
	out.Truncated = out.Truncated || out.Total > len(out.Visible)
	var selected core.Item
	if s.SelectedID != "" {
		// The inspector can remain open after a range change removed its row.
		selected, err = store.Get(s.SelectedID)
		if err != nil {
			return Snapshot{}, core.Item{}, err
		}
		desc, truncated := clip(selected.Description, maxDescription)
		out.Selected = &Selection{Row: row(selected), Description: desc, DescriptionTruncated: truncated, Revision: selected.Revision}
	}
	return out, selected, nil
}

// attention is independent of the current screen filter. No descriptions leave
// the vault in this global digest, and urgent rows have a separate explicit cap.
func attention(items []core.Item, now time.Time) Attention {
	out := Attention{Counts: map[string]int{"red": 0, "amber": 0, "green": 0, "upcoming": 0}, Urgent: []Row{}}
	urgent := []core.Item{}
	var nearest *core.Item
	for _, item := range items {
		if item.Done {
			continue
		}
		out.Counts[item.Signal]++
		if item.Signal == "red" || item.Signal == "amber" {
			urgent = append(urgent, item)
		}
		if item.Deadline == "hard" && !item.DueAt.Before(now) && (nearest == nil || item.DueAt.Before(nearest.DueAt)) {
			copy := item
			nearest = &copy
		}
	}
	slices.SortFunc(urgent, func(a, b core.Item) int {
		if a.Signal != b.Signal {
			if a.Signal == "red" {
				return -1
			}
			return 1
		}
		if n := a.DueAt.Compare(b.DueAt); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	out.Truncated = len(urgent) > 8
	for i, item := range urgent {
		if i == 8 {
			break
		}
		out.Urgent = append(out.Urgent, row(item))
	}
	if nearest != nil {
		r := row(*nearest)
		out.NearestHard = &r
	}
	return out
}
