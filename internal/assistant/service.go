package assistant

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.octolab.org/tact/reminders/internal/core"
)

var (
	ErrUnavailable = errors.New("provider unavailable")
	ErrProvider    = errors.New("provider failed")
	ErrBusy        = errors.New("agent is busy")
)

const (
	screenTTL   = 30 * time.Minute
	proposalTTL = 5 * time.Minute
	maxScreens  = 128
	TurnTimeout = 110 * time.Second
)

type Provider struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Installed bool   `json:"installed"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Question struct {
	Provider string    `json:"provider"`
	Prompt   string    `json:"prompt"`
	History  []Message `json:"history,omitempty"`
}
type turn struct {
	Screen  Snapshot  `json:"screen"`
	History []Message `json:"history,omitempty"`
	Prompt  string    `json:"prompt"`
}
type engine interface {
	providers() []Provider
	generate(context.Context, string, turn) (modelReply, error)
}

type Navigation struct {
	View       string `json:"view"`
	SelectedID string `json:"selected_id"`
}
type Reply struct {
	Answer   string      `json:"answer"`
	Proposal *Proposal   `json:"proposal,omitempty"`
	Navigate *Navigation `json:"navigate,omitempty"`
}
type Decision struct {
	ID    string `json:"id"`
	Apply *bool  `json:"apply"`
}
type Result struct {
	Readback string     `json:"readback,omitempty"`
	Warning  string     `json:"warning,omitempty"`
	Status   string     `json:"status"`
	Item     *core.Item `json:"item,omitempty"`
}

type session struct {
	screen     Screen
	seen       time.Time
	generation uint64
	cancel     context.CancelFunc
	pending    *pending
}

type Service struct {
	mu     sync.Mutex
	store  *core.Store
	engine engine
	clock  func() time.Time
	tabs   map[string]*session
	slots  chan struct{}
}

func New(store *core.Store) *Service {
	return &Service{store: store, engine: native{locate: localCLI}, clock: time.Now, tabs: map[string]*session{}, slots: make(chan struct{}, 3)}
}
func (s *Service) Providers() []Provider { return s.engine.providers() }

func (s *Service) prune() {
	now := s.clock()
	for key, t := range s.tabs {
		if now.Sub(t.seen) >= screenTTL {
			if t.cancel != nil {
				t.cancel()
			}
			delete(s.tabs, key)
		}
	}
}
func (s *Service) readTab(id string) (*session, error) {
	if !core.ValidID(id) {
		return nil, invalid("tab must be a UUID")
	}
	s.prune()
	t := s.tabs[id]
	if t == nil {
		return nil, fmt.Errorf("%w: screen expired or not connected", core.ErrMissing)
	}
	t.seen = s.clock()
	return t, nil
}
func (s *Service) SetScreen(id string, screen Screen) (Snapshot, error) {
	id = strings.ToLower(id)
	if !core.ValidID(id) {
		return Snapshot{}, invalid("tab must be a UUID")
	}
	screen.VisibleIDs = slices.Clone(screen.VisibleIDs)
	screen.OverviewIDs = slices.Clone(screen.OverviewIDs)
	if err := screen.validate(); err != nil {
		return Snapshot{}, err
	}
	current, _, err := snapshot(s.store, screen)
	if err != nil {
		return Snapshot{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	t := s.tabs[id]
	if t == nil {
		if len(s.tabs) >= maxScreens {
			return Snapshot{}, fmt.Errorf("%w: screen limit reached", ErrBusy)
		}
		t = &session{}
		s.tabs[id] = t
	}
	if !sameScreen(t.screen, screen) {
		t.generation++
		if t.cancel != nil {
			t.cancel()
			t.cancel = nil
		}
		t.pending = nil
	}
	t.screen, t.seen = screen, s.clock()
	return current, nil
}
func (s *Service) Screen(id string) (Snapshot, error) {
	id = strings.ToLower(id)
	s.mu.Lock()
	t, err := s.readTab(id)
	if err != nil {
		s.mu.Unlock()
		return Snapshot{}, err
	}
	input := t.screen
	s.mu.Unlock()
	snap, _, err := snapshot(s.store, input)
	return snap, err
}

func validateQuestion(q Question) error {
	if q.Provider != "claude" && q.Provider != "codex" {
		return invalid("choose claude or codex")
	}
	if strings.TrimSpace(q.Prompt) == "" || utf8.RuneCountInString(q.Prompt) > 3000 || len(q.History) > 6 {
		return invalid("prompt needs 1–3000 characters and history at most six messages")
	}
	for _, m := range q.History {
		if (m.Role != "user" && m.Role != "assistant") || utf8.RuneCountInString(m.Content) > 1200 {
			return invalid("invalid history role or message length")
		}
	}
	return nil
}

func (s *Service) Ask(ctx context.Context, id string, q Question) (Reply, error) {
	id = strings.ToLower(id)
	if err := validateQuestion(q); err != nil {
		return Reply{}, err
	}
	s.mu.Lock()
	t, err := s.readTab(id)
	if err != nil {
		s.mu.Unlock()
		return Reply{}, err
	}
	if t.cancel != nil {
		s.mu.Unlock()
		return Reply{}, ErrBusy
	}
	select {
	case s.slots <- struct{}{}:
	default:
		s.mu.Unlock()
		return Reply{}, ErrBusy
	}
	defer func() { <-s.slots }()
	t.generation++
	gen := t.generation
	input := t.screen
	child, cancel := context.WithTimeout(ctx, TurnTimeout)
	t.cancel, t.pending = cancel, nil
	s.mu.Unlock()
	defer cancel()
	defer func() {
		s.mu.Lock()
		if t.generation == gen {
			t.cancel = nil
		}
		s.mu.Unlock()
	}()
	snap, selected, err := snapshot(s.store, input)
	if err != nil {
		return Reply{}, err
	}
	model, err := s.engine.generate(child, q.Provider, turn{Screen: snap, History: q.History, Prompt: q.Prompt})
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tabs[id] != t || t.generation != gen {
		return Reply{}, changed("screen changed during this turn")
	}
	if err != nil {
		return Reply{}, err
	}
	if err = child.Err(); err != nil {
		return Reply{}, err
	}
	if snap.Selected != nil {
		fresh, err := s.store.Get(selected.ID)
		if err != nil {
			return Reply{}, err
		}
		if fresh.Revision != selected.Revision {
			return Reply{}, changed("selected reminder changed during this turn")
		}
	}
	reply, p, err := s.interpret(model, snap, selected)
	if err == nil {
		t.pending = p
		t.seen = s.clock()
	}
	return reply, err
}

func (s *Service) Decide(tab string, d Decision) (Result, error) {
	tab = strings.ToLower(tab)
	if !core.ValidID(d.ID) || d.Apply == nil {
		return Result{}, invalid("supply proposal id and apply")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.readTab(tab)
	if err != nil {
		return Result{}, err
	}
	p := t.pending
	if p == nil || p.ID != d.ID {
		return Result{}, changed("proposal is absent, superseded or already decided")
	}
	t.pending = nil // claim before writing, including simultaneous Apply or Dismiss
	if !s.clock().Before(p.ExpiresAt) {
		return Result{}, changed("proposal expired; ask again")
	}
	if !*d.Apply {
		return Result{Status: "declined"}, nil
	}
	if p.Action == "create" && p.sourceID != "" {
		source, err := s.store.Get(p.sourceID)
		if err != nil {
			return Result{}, err
		}
		if source.Revision != p.sourceRevision {
			return Result{}, changed("selected reminder changed; request a fresh proposal")
		}
	}
	var item core.Item
	switch p.Action {
	case "create":
		item, err = s.store.Create(p.patch)
	case "delete":
		err = s.store.Delete(p.TargetID, p.revision)
	default:
		item, err = s.store.Update(p.TargetID, p.revision, p.patch)
	}
	if err != nil {
		return Result{}, err
	}
	current, readErr := s.store.Get(p.TargetID)
	return readback(p.Action, item, current, readErr), nil
}

// A successful write stays applied if a separate read races another editor or
// fails. Expose the current record when available and never advise replay.
func readback(action string, saved, current core.Item, err error) Result {
	out := Result{Status: "applied", Readback: "verified"}
	if action == "delete" && errors.Is(err, core.ErrMissing) {
		return out
	}
	if err != nil {
		out.Readback = "unverified"
		out.Warning = "The change was saved. Its current state could not be read; refresh before making another change."
		return out
	}
	if action != "delete" {
		out.Item = &current
	}
	if action == "delete" || saved.ID != current.ID || saved.Revision != current.Revision {
		out.Readback = "changed"
		out.Warning = "The change was saved, then the record changed again. Refresh to review its latest state."
	}
	return out
}
