package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"

	"go.octolab.org/tact/reminders/internal/control"
	"go.octolab.org/tact/reminders/internal/core"
)

const usage = "remindersctl sync import|export (--list NAME | --file PATH) [--apply]"

type service interface {
	List(context.Context, string) (core.List, error)
	Create(context.Context, core.Patch) (core.Item, error)
}

// Run uses the service API for every vault operation. Reading or writing an
// Apple list is always scoped to the explicit name supplied by the user.
func Run(ctx context.Context, client *control.Client, args []string, out io.Writer) error {
	if len(args) > 0 && (args[0] == "help" || slices.Contains(args, "--help") || slices.Contains(args, "-h")) {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	if len(args) == 0 || (args[0] != "import" && args[0] != "export") {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("sync "+args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	list := flags.String("list", "", "one existing Apple Reminders list")
	file := flags.String("file", "", "a version 1 exchange JSON file")
	apply := flags.Bool("apply", false, "write the planned creations")
	if err := flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("%w; usage: %s", err, usage)
	}
	if flags.NArg() != 0 || (*list == "") == (*file == "") {
		return errors.New(usage)
	}
	var target endpoint = exchangeFile{*file, args[0] == "export"}
	label := *file
	if *list != "" {
		target, label = appleList(*list), *list
	}
	result, runErr := transfer(ctx, client, target, args[0], label, *list != "", *apply)
	if result != nil {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return err
		}
	}
	return runErr
}

func transfer(ctx context.Context, client service, external endpoint, direction, label string, native, apply bool) (*report, error) {
	before, err := external.read(ctx)
	if err != nil {
		return nil, err
	}
	stack, err := client.List(ctx, "stack")
	if err != nil {
		return nil, err
	}
	result := &report{Direction: direction, Mode: "plan", Endpoint: label, Entries: plan(direction, before.Reminders, stack.Reminders, native)}
	if apply {
		result.Mode = "apply"
	}
	result.Notes = append(result.Notes, stack.Problems...)
	if native {
		result.Notes = append(result.Notes, "The Apple scripting interface does not transfer recurrence, tags, locations, attachments, assignments or hierarchy.")
	}
	if !apply {
		return result, nil
	}
	if len(stack.Problems) > 0 {
		return result, errors.New("resolve the vault diagnostics before applying the transfer")
	}
	for _, entry := range result.Entries {
		if entry.Action == "conflict" {
			return result, errors.New("resolve identity or shared-field conflicts before applying; no records written")
		}
	}
	var rows []record
	for i := range result.Entries {
		entry := &result.Entries[i]
		if entry.Action != "create" {
			continue
		}
		r := entry.payload
		if direction == "export" {
			rows = append(rows, record{ID: r.ID, Title: r.Title, Due: r.Due, Notes: r.Notes, Completed: r.Completed, CompletedAt: r.CompletedAt})
			continue
		}
		p := core.Patch{ID: &entry.ID, Title: &r.Title, Description: &r.Notes, Due: &r.Due, Done: &r.Completed}
		if r.CompletedAt != "" {
			p.CompletedAt = &r.CompletedAt
		}
		item, err := client.Create(ctx, p)
		if err != nil {
			entry.Action, entry.Reason = "unverified", "read a fresh plan before retrying"
			return result, fmt.Errorf("import %s: %w", entry.ID, err)
		}
		if item.ID != entry.ID || !same(r, tactRecord(item)) {
			entry.Action = "unverified"
			return result, fmt.Errorf("service response differs for %s; run the plan again", entry.ID)
		}
		entry.Action = "created"
	}
	if len(rows) == 0 && (direction == "import" || native || before.revision != "") {
		return result, nil
	}
	err = external.add(ctx, before, rows)
	for i := range result.Entries {
		if result.Entries[i].Action != "create" {
			continue
		}
		result.Entries[i].Action = "created"
		if err != nil {
			result.Entries[i].Action, result.Entries[i].Reason = "unverified", "read a fresh plan before retrying"
		}
	}
	return result, err
}
