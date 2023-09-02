package core

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

var (
	ErrInvalid  = errors.New("invalid reminder")
	ErrConflict = errors.New("conflict")
	ErrMissing  = errors.New("reminder not found")
	ErrRevision = errors.New("read the reminder and supply its revision")
	uuidPattern = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")
)

func ValidID(s string) bool { return uuidPattern.MatchString(s) }

func NewID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

type Item struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Start        string    `json:"start"`
	Due          string    `json:"due"`
	Deadline     string    `json:"deadline"`
	Warn         string    `json:"warn,omitempty"`
	CompletedAt  string    `json:"completed_at,omitempty"`
	SnoozedUntil string    `json:"snoozed_until,omitempty"`
	Done         bool      `json:"done"`
	Revision     string    `json:"revision"`
	StartAt      time.Time `json:"start_at"`
	DueAt        time.Time `json:"due_at"`
	WarnAt       time.Time `json:"warn_at"`
	Active       bool      `json:"active"`
	Signal       string    `json:"signal"`
	Notification bool      `json:"notification"`
}

type Patch struct {
	ID           *string `json:"id,omitempty"`
	Title        *string `json:"title,omitempty"`
	Description  *string `json:"description,omitempty"`
	Start        *string `json:"start,omitempty"`
	Due          *string `json:"due,omitempty"`
	Deadline     *string `json:"deadline,omitempty"`
	Warn         *string `json:"warn,omitempty"`
	Done         *bool   `json:"done,omitempty"`
	CompletedAt  *string `json:"completed_at,omitempty"`
	SnoozedUntil *string `json:"snoozed_until,omitempty"`
}

type List struct {
	Now       time.Time `json:"now"`
	Timezone  string    `json:"timezone"`
	Reminders []Item    `json:"reminders"`
	Problems  []string  `json:"problems,omitempty"`
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func moment(s string, loc *time.Location) (time.Time, error) {
	if len(s) == len(time.DateOnly) {
		return time.ParseInLocation(time.DateOnly, s, loc)
	}
	return time.Parse(time.RFC3339, s)
}

func midnight(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// evaluate is shared by reads and writes, so crossing a time boundary never needs a file update.
func (r *Item) evaluate(now time.Time, loc *time.Location) error {
	if !ValidID(r.ID) {
		return invalid("uid must be a UUID")
	}
	if strings.TrimSpace(r.Title) == "" || strings.ContainsAny(r.Title, "\r\n") || strings.IndexFunc(r.Title, unicode.IsControl) >= 0 || len(r.Title) > 512 {
		return invalid("title must be one line of 1–512 bytes")
	}
	if r.Deadline == "" {
		r.Deadline = "hard"
	}
	if r.Deadline != "hard" && r.Deadline != "soft" {
		return invalid("deadline must be hard or soft")
	}
	due, err := moment(r.Due, loc)
	if err != nil {
		return invalid("due must be YYYY-MM-DD or RFC3339 with offset")
	}
	r.DueAt = due
	if len(r.Due) == len(time.DateOnly) {
		r.DueAt = due.AddDate(0, 0, 1)
	}
	if r.Start == "" {
		r.Start = due.In(loc).Format(time.DateOnly)
	}
	outsideWindow := func(t time.Time) bool {
		return t.After(r.DueAt) || (len(r.Due) == len(time.DateOnly) && t.Equal(r.DueAt))
	}
	if r.StartAt, err = moment(r.Start, loc); err != nil || outsideWindow(r.StartAt) {
		return invalid("start must be a date or instant within or before the deadline")
	}
	warn := midnight(due, loc)
	if r.Warn != "" {
		if warn, err = moment(r.Warn, loc); err != nil || warn.Before(r.StartAt) || outsideWindow(warn) {
			return invalid("warn must be a date or instant between start and due")
		}
	}
	r.WarnAt = warn
	if r.WarnAt.Before(r.StartAt) {
		r.WarnAt = r.StartAt
	}
	r.Done = r.CompletedAt != ""
	if r.Done {
		if _, err = time.Parse(time.RFC3339, r.CompletedAt); err != nil {
			return invalid("completed at must be RFC3339")
		}
	}
	var wake time.Time
	if r.SnoozedUntil != "" {
		if wake, err = time.Parse(time.RFC3339, r.SnoozedUntil); err != nil {
			return invalid("snoozed until must be RFC3339")
		}
	}
	r.Active = !r.Done && !now.Before(r.StartAt)
	switch {
	case r.Done:
		r.Signal = "done"
	case !r.Active:
		r.Signal = "upcoming"
	case !now.Before(r.DueAt) && r.Deadline == "hard":
		r.Signal = "red"
	case !now.Before(warn):
		r.Signal = "amber"
	default:
		r.Signal = "green"
	}
	r.Notification = (r.Signal == "amber" || r.Signal == "red") && !now.Before(wake)
	return nil
}

func (r *Item) change(p Patch, now time.Time, loc *time.Location, create bool) error {
	if p.ID != nil {
		if !create || !ValidID(*p.ID) {
			return invalid("a valid optional id is accepted only at creation")
		}
		r.ID = strings.ToLower(*p.ID)
	}
	if p.Title != nil {
		r.Title = strings.TrimSpace(*p.Title)
	}
	if p.Description != nil {
		// A note has one template footer. Keep its delimiter outside the editable body.
		if strings.Contains(*p.Description, "\x00") {
			return invalid("description contains a NUL character")
		}
		r.Description = strings.ReplaceAll(*p.Description, "\r\n", "\n")
	}
	if p.Due != nil {
		if *p.Due != r.Due {
			r.SnoozedUntil = ""
		}
		r.Due = *p.Due
	}
	if p.Start != nil {
		r.Start = *p.Start
	}
	if create && r.Start == "" {
		r.Start = now.In(loc).Format(time.DateOnly)
		if due, err := moment(r.Due, loc); err == nil && due.Before(midnight(now, loc)) {
			r.Start = due.In(loc).Format(time.DateOnly)
		}
	}
	if p.Deadline != nil {
		r.Deadline = *p.Deadline
	}
	if p.Warn != nil {
		r.Warn = *p.Warn
	}
	if p.Done != nil {
		if *p.Done != (r.CompletedAt != "") {
			r.SnoozedUntil = ""
		}
		if !*p.Done {
			r.CompletedAt = ""
		} else if r.CompletedAt == "" {
			r.CompletedAt = now.Format(time.RFC3339Nano)
		}
	}
	if p.CompletedAt != nil {
		if !create || (p.Done != nil && *p.Done != (*p.CompletedAt != "")) {
			return invalid("completed_at is for importing consistent completion times at creation")
		}
		r.CompletedAt = *p.CompletedAt
	}
	if p.SnoozedUntil != nil {
		if *p.SnoozedUntil != "" {
			t, err := time.Parse(time.RFC3339, *p.SnoozedUntil)
			if err != nil || !t.After(now) || r.CompletedAt != "" {
				return invalid("snooze needs an open reminder and a future RFC3339 instant")
			}
		}
		r.SnoozedUntil = *p.SnoozedUntil
	}
	return r.evaluate(now, loc)
}

func (l *List) selectView(view string) error {
	switch view {
	case "today":
		l.Reminders = slices.DeleteFunc(l.Reminders, func(r Item) bool { return !r.Active })
	case "notifications":
		l.Reminders = slices.DeleteFunc(l.Reminders, func(r Item) bool { return !r.Notification })
	case "timeline", "gantt":
		l.Reminders = slices.DeleteFunc(l.Reminders, func(r Item) bool { return r.Done })
	case "stack", "":
	default:
		return invalid("unknown view %q", view)
	}
	slices.SortFunc(l.Reminders, func(a, b Item) int {
		if view == "gantt" {
			if n := a.StartAt.Compare(b.StartAt); n != 0 {
				return n
			}
		}
		if n := a.DueAt.Compare(b.DueAt); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	return nil
}
