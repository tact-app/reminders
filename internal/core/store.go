package core

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Store struct {
	mu     sync.Mutex
	vault  *os.Root
	folder string
	lock   *os.File
	loc    *time.Location
	clock  func() time.Time
}

func Open(vault, folder string, loc *time.Location) (*Store, error) {
	if !fs.ValidPath(folder) || folder == "." || strings.HasPrefix(folder, ".") || strings.Contains(folder, "/.") {
		return nil, invalid("folder must be a relative note folder")
	}
	if err := os.MkdirAll(vault, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(vault)
	if err != nil {
		return nil, err
	}
	lock, err := root.OpenFile(".tact-reminders.lock", os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		_ = root.Close()
		return nil, fmt.Errorf("another service may own this vault: %w", err)
	}
	s := &Store{vault: root, folder: folder, lock: lock, clock: time.Now, loc: loc}
	if err = root.MkdirAll(folder, 0700); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() {
	_ = s.lock.Close()
	_ = s.vault.Close()
}

// InstallTemplates only creates missing files. Divergent user templates remain owned by the vault.
func (s *Store) InstallTemplates() error {
	for _, name := range []string{"4. Resources/Assets/System/Templates/Tact/Executing/Reminder v1.md", "4. Resources/Assets/Templates/Tact/Executing/Reminder.md"} {
		if err := s.vault.MkdirAll(path.Dir(name), 0700); err != nil {
			return err
		}
		data, err := s.vault.ReadFile(name)
		if err == nil {
			if string(data) != string(template) {
				return fmt.Errorf("template differs at %s; review your existing version", name)
			}
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err = s.write(name, template, ""); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) read(name string) ([]byte, error) {
	f, err := s.vault.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, invalid("expected a regular note")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxNote+1))
	if len(data) > maxNote {
		return nil, invalid("note exceeds %d bytes", maxNote)
	}
	return data, err
}

type inventory struct {
	docs       map[string]*document
	duplicates map[string]bool
	problems   []string
}

func (s *Store) scan(now time.Time) (inventory, error) {
	files, err := fs.ReadDir(s.vault.FS(), s.folder)
	inv := inventory{docs: map[string]*document{}, duplicates: map[string]bool{}}
	if err != nil {
		return inv, err
	}
	for _, file := range files {
		if !file.Type().IsRegular() || strings.HasPrefix(file.Name(), ".") || !strings.EqualFold(path.Ext(file.Name()), ".md") {
			continue
		}
		name := path.Join(s.folder, file.Name())
		data, err := s.read(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var d *document
		if err == nil {
			d, err = parseNote(data, name, now, s.loc)
		}
		if errors.Is(err, errOtherNote) {
			continue
		}
		if err != nil {
			inv.problems = append(inv.problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		id := d.item.ID
		if old := inv.docs[id]; old != nil {
			inv.duplicates[id] = true
			inv.problems = append(inv.problems, fmt.Sprintf("duplicate uid %s in %s and %s", id, old.path, name))
		} else {
			inv.docs[id] = d
		}
	}
	sort.Strings(inv.problems)
	return inv, nil
}

func (s *Store) List(view string) (List, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock().In(s.loc)
	inv, err := s.scan(now)
	l := List{Now: now, Timezone: s.loc.String(), Reminders: []Item{}, Problems: inv.problems}
	if err != nil {
		return l, err
	}
	for id, doc := range inv.docs {
		if !inv.duplicates[id] {
			l.Reminders = append(l.Reminders, doc.item)
		}
	}
	err = l.selectView(view)
	return l, err
}

func (s *Store) find(id string, now time.Time) (*document, error) {
	if !ValidID(id) {
		return nil, invalid("id must be a UUID")
	}
	id = strings.ToLower(id)
	inv, err := s.scan(now)
	if err != nil {
		return nil, err
	}
	if inv.duplicates[id] {
		return nil, fmt.Errorf("%w: duplicate uid %s", ErrConflict, id)
	}
	d := inv.docs[id]
	if d == nil {
		return nil, ErrMissing
	}
	return d, nil
}

func (s *Store) Get(id string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.find(id, s.clock())
	if err != nil {
		return Item{}, err
	}
	return d.item, nil
}

func (s *Store) Create(p Patch) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	d, err := newDocument()
	if err != nil {
		return Item{}, err
	}
	if err = d.item.change(p, now, s.loc, true); err != nil {
		return Item{}, err
	}
	if p.ID != nil {
		_, err = s.find(*p.ID, now)
		if err == nil {
			return Item{}, fmt.Errorf("%w: id already exists", ErrConflict)
		}
		if !errors.Is(err, ErrMissing) {
			return Item{}, err
		}
	}
	d.path = path.Join(s.folder, noteName(d.item))
	return s.save(d, true)
}

func requireRevision(actual, expected string) error {
	if expected == "" {
		return ErrRevision
	}
	if actual != expected {
		return fmt.Errorf("%w: reminder changed; read its current revision", ErrConflict)
	}
	return nil
}

func (s *Store) Update(id, revision string, p Patch) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	d, err := s.find(id, now)
	if err != nil {
		return Item{}, err
	}
	if err = requireRevision(d.item.Revision, revision); err != nil {
		return Item{}, err
	}
	old := d.item
	if err = d.item.change(p, now, s.loc, false); err != nil {
		return Item{}, err
	}
	if old == d.item {
		return d.item, nil
	}
	if old.Title != d.item.Title && old.Description == d.item.Description {
		// A title-only change keeps every other line, including handwritten spacing.
		h := strings.Index(d.body, "# ")
		end := strings.IndexByte(d.body[h:], '\n') + h
		d.body = d.body[:h] + "# " + d.item.Title + d.body[end:]
	}
	return s.save(d, old.Description != d.item.Description)
}

func (s *Store) save(d *document, editBody bool) (Item, error) {
	data, err := d.render(editBody)
	if err != nil {
		return Item{}, err
	}
	if err = s.write(d.path, data, d.item.Revision); err != nil {
		return Item{}, err
	}
	d.item.Revision = digest(data)
	return d.item, nil
}

func (s *Store) unchanged(name, revision string) error {
	data, err := s.read(name)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: the note moved during the operation", ErrConflict)
	}
	if err != nil {
		return err
	}
	return requireRevision(digest(data), revision)
}

// Publish complete bytes from a sibling temporary file. Link gives creates no-replace semantics.
func (s *Store) write(name string, data []byte, revision string) error {
	tmp := path.Join(path.Dir(name), ".tact-"+NewID()+".tmp")
	f, err := s.vault.OpenFile(tmp, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = s.vault.Remove(tmp) }()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if revision == "" {
		err = s.vault.Link(tmp, name)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%w: destination exists", ErrConflict)
		}
		return err
	}
	if err = s.unchanged(name, revision); err != nil {
		return err
	}
	return s.vault.Rename(tmp, name)
}

func (s *Store) Delete(id, revision string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.find(id, s.clock())
	if err != nil {
		return err
	}
	if err = requireRevision(d.item.Revision, revision); err != nil {
		return err
	}
	if err = s.vault.MkdirAll(".trash", 0700); err != nil {
		return err
	}
	if err = s.unchanged(d.path, revision); err != nil {
		return err
	}
	return s.vault.Rename(d.path, path.Join(".trash", NewID()+"-"+d.item.ID+".md"))
}

// Preview evaluates a proposal with the same rules used to write a reminder,
// using a copy of the current record and the clock shown to the user.
func (s *Store) Preview(item Item, patch Patch, at time.Time, create bool) (Item, error) {
	err := item.change(patch, at, s.loc, create)
	return item, err
}
