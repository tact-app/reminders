package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed apple.js
var bridge string

type appleList string

type appleRequest struct {
	Operation string    `json:"operation"`
	List      string    `json:"list"`
	Expected  *snapshot `json:"expected,omitempty"`
	Records   []record  `json:"records,omitempty"`
}

func (list appleList) call(ctx context.Context, operation string, before *snapshot, records []record) (snapshot, error) {
	if runtime.GOOS != "darwin" {
		return snapshot{}, errors.New("--list requires Apple Reminders on macOS; --file accepts a portable JSON exchange")
	}
	payload, err := json.Marshal(appleRequest{operation, string(list), before, records})
	if err != nil {
		return snapshot{}, err
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", bridge)
	cmd.Stdin = bytes.NewReader(payload)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(msg, "-1743") {
			msg += " — allow this terminal to control Reminders in Privacy & Security → Automation"
		}
		return snapshot{}, fmt.Errorf("calling Apple Reminders: %w: %s", err, msg)
	}
	var doc snapshot
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, fmt.Errorf("invalid JSON from Apple Reminders: %w", err)
	}
	if doc.Version != 1 || doc.Reminders == nil || doc.ListID == "" {
		return doc, errors.New("incomplete list returned by Apple Reminders")
	}
	return doc, nil
}

func (list appleList) read(ctx context.Context) (snapshot, error) {
	return list.call(ctx, "read", nil, nil)
}

func (list appleList) add(ctx context.Context, before snapshot, rows []record) error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "tact-reminders", "transfer")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock := filepath.Join(dir, fmt.Sprintf("%x.lock", sha256.Sum256([]byte(before.ListID))))
	return withLock(lock, func() error {
		after, err := list.call(ctx, "add", &before, rows)
		if err != nil {
			return err
		}
		// Apple can coerce values during a write. Read-back comes from the
		// selected list, including the actual native ID and due-date form.
		projected := make(map[string][]record)
		for _, r := range after.Reminders {
			uid, notes, problem := identity(r)
			if problem != "" {
				continue
			}
			r.Notes = notes
			projected[uid] = append(projected[uid], r)
		}
		for _, row := range rows {
			found := projected[strings.TrimPrefix(row.ID, "tact:")]
			if len(found) != 1 || !same(row, found[0]) || (row.CompletedAt != "" && found[0].CompletedAt == "") {
				return fmt.Errorf("missing Apple read-back for %s; run the plan again", row.ID)
			}
		}
		return nil
	})
}
