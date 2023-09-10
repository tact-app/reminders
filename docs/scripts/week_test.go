// Package site_test compares the published interactive example with the service clock rules.
package site_test

import (
	"encoding/json"
	"os/exec"
	"testing"
	"time"

	"go.octolab.org/tact/reminders/internal/core"
)

func TestExampleWeekMatchesReminderDomain(t *testing.T) {
	raw, err := exec.CommandContext(t.Context(), "node", "week-cases.mjs").Output()
	if err != nil {
		t.Fatal(err)
	}
	var examples []struct {
		Record struct {
			Title, Start, Due, Deadline string
			Warn                        *string
		}
		At         time.Time
		Signal     string
		Start, Due int64
	}
	if err = json.Unmarshal(raw, &examples); err != nil {
		t.Fatal(err)
	}
	if len(examples) < 240 {
		t.Fatalf("incomplete example week, %d cases", len(examples))
	}
	store, err := core.Open(t.TempDir(), "Reminders", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, example := range examples {
		record := example.Record
		patch := core.Patch{Title: &record.Title, Start: &record.Start, Due: &record.Due, Deadline: &record.Deadline, Warn: record.Warn}
		got, err := store.Preview(core.Item{ID: "f54783dc-5239-4c0c-812e-0eae4d514ef1"}, patch, example.At, true)
		if err != nil {
			t.Fatal(err)
		}
		if got.Signal != example.Signal || got.StartAt.UnixMilli() != example.Start || got.DueAt.UnixMilli() != example.Due {
			t.Errorf("%s at %s: sample %s [%d,%d], service %s [%d,%d]", record.Title, example.At, example.Signal, example.Start, example.Due, got.Signal, got.StartAt.UnixMilli(), got.DueAt.UnixMilli())
		}
	}
}
