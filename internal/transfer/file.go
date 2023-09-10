package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

type endpoint interface {
	read(context.Context) (snapshot, error)
	add(context.Context, snapshot, []record) error
}

type exchangeFile struct {
	path         string
	allowMissing bool
}

func (f exchangeFile) read(_ context.Context) (snapshot, error) {
	var doc snapshot
	info, err := os.Lstat(f.path)
	if errors.Is(err, os.ErrNotExist) && f.allowMissing {
		return snapshot{Version: 1, Reminders: []record{}}, nil
	}
	if err != nil {
		return doc, err
	}
	if !info.Mode().IsRegular() {
		return doc, fmt.Errorf("%s: expected a regular JSON file", f.path)
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		return doc, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&doc); err != nil {
		return doc, fmt.Errorf("%s: %w", f.path, err)
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		return doc, fmt.Errorf("%s: trailing data", f.path)
	}
	if doc.Version != 1 || doc.Reminders == nil {
		return doc, fmt.Errorf("%s: expected version 1 and a reminders array", f.path)
	}
	doc.revision = fmt.Sprintf("%x", sha256.Sum256(data))
	return doc, nil
}

// A lock is held across verification and publication by every Tact exporter.
// Its stable inode remains valid when the destination is atomically replaced.
func withLock(path string, fn func() error) error {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("another export is using %s: %w", path, err)
	}
	return fn()
}

func (f exchangeFile) add(ctx context.Context, before snapshot, rows []record) error {
	doc := before
	doc.Reminders = append(append([]record{}, before.Reminders...), rows...)
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".tact-exchange-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(append(data, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return withLock(f.path+".lock", func() error {
		current, err := f.read(ctx)
		if err != nil {
			return err
		}
		if current.revision != before.revision {
			return errors.New("exchange file changed during planning; run a fresh plan")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if current.revision == "" {
			// Link only if the path is still free; an intervening creator wins.
			return os.Link(tmp.Name(), f.path)
		}
		return os.Rename(tmp.Name(), f.path)
	})
}
