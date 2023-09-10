// Package transfer migrates the fields that Apple Reminders and Tact share.
package transfer

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
	"unicode"

	"go.octolab.org/tact/reminders/internal/core"
)

// record is the portable view of an Apple reminder. Native IDs stay in the
// exchange, including those of records which cannot be imported.
type record struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Notes       string   `json:"notes,omitempty"`
	Due         string   `json:"due,omitempty"`
	Completed   bool     `json:"completed"`
	CompletedAt string   `json:"completed_at,omitempty"`
	Unsupported []string `json:"unsupported,omitempty"`
	ReadIssue   string   `json:"read_issue,omitempty"`
}

type snapshot struct {
	Version   int      `json:"version"`
	Reminders []record `json:"reminders"`
	// Native list identity guards against selecting a replacement with the same name.
	ListID string `json:"list_id,omitempty"`
	// revision is the digest of a portable file at read time. Empty means absent.
	revision string
}

// A tagged ID in Apple notes travels through Apple's own generated ID on export.
// Records lacking a Tact ID receive a stable, namespaced UUIDv8 based on the
// Apple ID alone. Two identically named reminders still have distinct identities.
func identity(r record) (uid, notes, issue string) {
	const marker = "[tact-reminders:"
	notes = r.Notes
	// Portable exports carry a typed ID, so their notes stay entirely literal.
	if id, ok := strings.CutPrefix(r.ID, "tact:"); ok {
		if !core.ValidID(id) {
			return "", notes, "invalid Tact identity"
		}
		return strings.ToLower(id), notes, ""
	}
	last := strings.LastIndexByte(notes, '\n') + 1
	line := strings.TrimSuffix(notes[last:], "\r")
	if strings.HasPrefix(line, marker) && strings.HasSuffix(line, "]") {
		uid = strings.ToLower(line[len(marker) : len(line)-1])
		if !core.ValidID(uid) {
			return "", notes, "invalid Tact identity marker in Apple notes"
		}
		notes = strings.TrimSuffix(strings.TrimSuffix(notes[:last], "\n"), "\n")
	}
	if uid != "" {
		return uid, notes, ""
	}
	if strings.TrimSpace(r.ID) == "" {
		return "", notes, "source has no stable identifier"
	}
	digest := sha256.Sum256([]byte("tact-reminders:apple:v1\x00" + r.ID))
	digest[6] = (digest[6] & 0x0f) | 0x80
	digest[8] = (digest[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", digest[:4], digest[4:6], digest[6:8], digest[8:10], digest[10:16]), notes, ""
}

// Empty, invalid and unrepresentable source records are visible in the plan.
func (r record) problem() string {
	if r.ReadIssue != "" {
		return r.ReadIssue
	}
	if strings.TrimSpace(r.Title) == "" || len(r.Title) > 512 || strings.IndexFunc(r.Title, unicode.IsControl) >= 0 {
		return "title must be one line of 1–512 bytes"
	}
	if strings.ContainsRune(r.Notes, 0) {
		return "description contains NUL"
	}
	if r.Due == "" {
		return "no due date"
	}
	if _, err := time.Parse(time.DateOnly, r.Due); err != nil {
		if _, err := time.Parse(time.RFC3339Nano, r.Due); err != nil {
			return "invalid due date"
		}
	}
	if r.CompletedAt != "" {
		if _, err := time.Parse(time.RFC3339Nano, r.CompletedAt); err != nil || !r.Completed {
			return "inconsistent completion date"
		}
	}
	return ""
}

func sameTime(left, right string) bool {
	if left == right {
		return true
	}
	a, err := time.Parse(time.RFC3339Nano, left)
	b, err2 := time.Parse(time.RFC3339Nano, right)
	return err == nil && err2 == nil && a.Equal(b)
}

func differences(source, dest record) []string {
	var changed []string
	if source.Title != dest.Title {
		changed = append(changed, "title")
	}
	if source.Notes != dest.Notes {
		changed = append(changed, "notes")
	}
	if !sameTime(source.Due, dest.Due) {
		changed = append(changed, "due")
	}
	if source.Completed != dest.Completed {
		changed = append(changed, "completed")
	}
	if source.CompletedAt != "" && dest.CompletedAt != "" && !sameTime(source.CompletedAt, dest.CompletedAt) {
		changed = append(changed, "completed_at")
	}
	return changed
}

func same(source, dest record) bool {
	return len(differences(source, dest)) == 0
}

func tactRecord(item core.Item) record {
	return record{ID: "tact:" + strings.ToLower(item.ID), Title: item.Title, Notes: item.Description,
		Due: item.Due, Completed: item.Done, CompletedAt: item.CompletedAt}
}

type decision struct {
	ID          string   `json:"id,omitempty"`
	SourceID    string   `json:"source_id"`
	Title       string   `json:"title"`
	Due         string   `json:"due,omitempty"`
	Action      string   `json:"action"`
	Reason      string   `json:"reason,omitempty"`
	Unsupported []string `json:"unsupported,omitempty"`
	payload     record
}

type report struct {
	Direction string     `json:"direction"`
	Mode      string     `json:"mode"`
	Endpoint  string     `json:"endpoint"`
	Entries   []decision `json:"entries"`
	Notes     []string   `json:"notes,omitempty"`
}

func plan(direction string, external []record, items []core.Item, native bool) []decision {
	tact := make([]record, 0, len(items))
	for _, item := range items {
		r := tactRecord(item)
		if direction == "export" {
			r.Unsupported = append(r.Unsupported, "start", "deadline")
			if item.Warn != "" {
				r.Unsupported = append(r.Unsupported, "warn")
			}
			if item.SnoozedUntil != "" {
				r.Unsupported = append(r.Unsupported, "snoozed_until")
			}
			if native {
				// The Apple event date type has second precision.
				for _, field := range []*string{&r.Due, &r.CompletedAt} {
					if t, err := time.Parse(time.RFC3339Nano, *field); err == nil && t.Nanosecond() != 0 {
						*field = t.Truncate(time.Second).Format(time.RFC3339)
						r.Unsupported = append(r.Unsupported, "subsecond precision")
					}
				}
			}
		}
		tact = append(tact, r)
	}
	source, destination := external, tact
	if direction == "export" {
		source, destination = tact, external
	}
	targets := make(map[string][]record)
	for _, r := range destination {
		uid, notes, issue := fields(r, direction == "export")
		if issue == "" {
			r.Notes = notes
			targets[uid] = append(targets[uid], r)
		}
	}
	count := make(map[string]int)
	for _, r := range source {
		uid, _, _ := fields(r, direction == "import")
		count[uid]++
	}
	entries := make([]decision, 0, len(source))
	for _, r := range source {
		uid, notes, issue := fields(r, direction == "import")
		r.Notes = notes
		if direction == "import" {
			if cleaned := strings.TrimSpace(r.Title); cleaned != r.Title {
				r.Title = cleaned
				r.Unsupported = append(r.Unsupported, "surrounding title whitespace")
			}
			r.Notes = strings.ReplaceAll(r.Notes, "\r\n", "\n")
			if r.Completed && r.CompletedAt == "" {
				r.Unsupported = append(r.Unsupported, "original completion time unavailable")
			}
		}
		d := decision{ID: uid, SourceID: r.ID, Title: r.Title, Due: r.Due, Unsupported: r.Unsupported, payload: r}
		switch {
		case issue != "":
			d.Action, d.Reason = "skip", issue
		case count[uid] > 1 || len(targets[uid]) > 1:
			d.Action, d.Reason = "conflict", "duplicate identity"
		case r.problem() != "":
			d.Action, d.Reason = "skip", r.problem()
		case len(targets[uid]) == 0:
			d.Action = "create"
		case targets[uid][0].ReadIssue != "":
			d.Action, d.Reason = "conflict", targets[uid][0].ReadIssue
		default:
			d.Action = "same"
			if changed := differences(r, targets[uid][0]); len(changed) != 0 {
				d.Action, d.Reason = "conflict", "different fields: "+strings.Join(changed, ", ")
			}
		}
		entries = append(entries, d)
	}
	return entries
}

// Tact notes contain the user's literal Markdown. Only the external side
// interprets the transport marker.
func fields(r record, external bool) (string, string, string) {
	if external {
		return identity(r)
	}
	return strings.TrimPrefix(r.ID, "tact:"), r.Notes, ""
}
