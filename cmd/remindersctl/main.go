package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"go.octolab.org/tact/reminders/internal/assistant"
	"go.octolab.org/tact/reminders/internal/buildinfo"
	"go.octolab.org/tact/reminders/internal/control"
	"go.octolab.org/tact/reminders/internal/core"
	"go.octolab.org/tact/reminders/internal/mcpserver"
	"go.octolab.org/tact/reminders/internal/transfer"
)

const help = `Usage: remindersctl [--url URL] [--json] COMMAND [options]

list [--view stack|today|timeline|gantt]   Show reminders
screen TAB                                 Read a dashboard view shared from Ask Tact
get ID                                     Inspect one reminder and its revision
create --title TITLE --due DATE            Create a Markdown note
update ID [fields]                         Edit the supplied fields
complete ID | reopen ID                    Change completion
snooze ID --until RFC3339                  Defer a notification (--until "" to resume)
delete ID                                  Move the note to the vault trash
notifications                              List signals ready to deliver
mcp                                        Run an MCP server on stdio
sync import|export --list NAME|--file PATH [--apply]
                                           Preview or apply an Apple transfer
skill show|info|export|install|status      Show or install the agent skills
version                                    Print the binary version

Fields: --title, --description, --due, --start, --warn, --deadline hard|soft.
Create accepts --id UUID for retry-safe identity.
A date is YYYY-MM-DD or RFC3339 with an offset. Use --warn "" to clear.
For an existing reminder, --revision SHA guards the version you saw.
Without that option the CLI reads the latest revision immediately before writing.
REMINDERS_URL sets the default service address.`

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitCode(err))
	}
}

func run(ctx context.Context, args []string, out, stderr io.Writer) error {
	base := os.Getenv("REMINDERS_URL")
	if base == "" {
		base = control.DefaultURL
	}
	flags := flag.NewFlagSet("remindersctl", flag.ContinueOnError)
	flags.SetOutput(stderr)
	address := flags.String("url", base, "service address")
	asJSON := flags.Bool("json", false, "structured output")
	version := flags.Bool("version", false, "print version")
	flags.Usage = func() { _, _ = fmt.Fprintln(stderr, help) }
	if err := flags.Parse(args); err != nil {
		return err
	}
	args = flags.Args()
	if *version || (len(args) == 1 && args[0] == "version") {
		_, err := fmt.Fprintln(out, "remindersctl", buildinfo.Version)
		return err
	}
	if len(args) == 0 || args[0] == "help" {
		_, err := fmt.Fprintln(out, help)
		return err
	}
	cmd, rest := args[0], args[1:]
	if cmd == "skill" {
		// Works offline: no service address is needed.
		return runSkill(rest, out, stderr, *asJSON)
	}
	client, err := control.New(*address)
	if err != nil {
		return err
	}
	if cmd == "mcp" {
		if len(rest) > 0 {
			return errors.New("mcp takes no arguments")
		}
		return mcpserver.Run(ctx, client)
	}
	if cmd == "sync" {
		return transfer.Run(ctx, client, rest, out)
	}
	var v any
	switch cmd {
	case "list", "notifications":
		f := flag.NewFlagSet(cmd, flag.ContinueOnError)
		f.SetOutput(stderr)
		view := "stack"
		if cmd == "list" {
			f.StringVar(&view, "view", view, "stack, today, timeline or gantt")
		}
		if err = f.Parse(rest); err != nil {
			return err
		}
		if f.NArg() != 0 {
			return errors.New("unexpected extra arguments")
		}
		if cmd == "list" {
			v, err = client.List(ctx, view)
		} else {
			v, err = client.Notifications(ctx)
		}
	case "screen":
		if len(rest) != 1 {
			return errors.New("usage: remindersctl screen TAB")
		}
		v, err = client.Screen(ctx, rest[0])
	case "get":
		if len(rest) != 1 {
			return errors.New("usage: remindersctl get ID")
		}
		v, err = client.Get(ctx, rest[0])
	case "create", "update", "complete", "reopen", "snooze", "delete":
		v, err = change(ctx, client, cmd, rest, stderr)
	default:
		return fmt.Errorf("unknown command %q; see remindersctl --help", cmd)
	}
	if err != nil {
		return err
	}
	if *asJSON {
		return json.NewEncoder(out).Encode(v)
	}
	var text strings.Builder
	switch val := v.(type) {
	case assistant.Snapshot:
		fmt.Fprintf(&text, "%s · %d reminders in view\n", val.View, val.Total)
		if val.Selected != nil {
			fmt.Fprintln(&text, "Selected:", val.Selected.Title, val.Selected.ID)
		}
		for _, item := range val.Visible {
			fmt.Fprintf(&text, "%s  %s  %s  %s\n", item.ID, item.Signal, item.Due, item.Title)
		}
		if val.Truncated {
			fmt.Fprintln(&text, "Partial view. Use list to inspect more reminders.")
		}
	case core.List:
		t := tabwriter.NewWriter(&text, 1, 2, 2, ' ', 0)
		if _, err := fmt.Fprintln(t, "ID\tSIGNAL\tDUE\tTITLE"); err != nil {
			return err
		}
		for _, r := range val.Reminders {
			if _, err := fmt.Fprintf(t, "%s\t%s\t%s\t%s\n", r.ID, r.Signal, r.Due, r.Title); err != nil {
				return err
			}
		}
		if err := t.Flush(); err != nil {
			return err
		}
		for _, problem := range val.Problems {
			if _, err := fmt.Fprintln(stderr, problem); err != nil {
				return err
			}
		}
	case core.Item:
		fmt.Fprintf(&text, "%s  %s\n%s → %s  %s (%s)\n", val.ID, val.Title, val.Start, val.Due, val.Signal, val.Deadline)
		if val.Description != "" {
			fmt.Fprintln(&text, val.Description)
		}
		if val.SnoozedUntil != "" {
			fmt.Fprintln(&text, "Snoozed until", val.SnoozedUntil)
		}
		fmt.Fprintln(&text, "Revision", val.Revision)
	case map[string]string:
		fmt.Fprintln(&text, "Moved to trash", val["id"])
	}
	_, err = io.WriteString(out, text.String())
	return err
}

func change(ctx context.Context, client *control.Client, cmd string, args []string, stderr io.Writer) (any, error) {
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(stderr)
	var p core.Patch
	var id, rev string
	if cmd != "create" {
		f.StringVar(&rev, "revision", "", "revision from a previous read")
	}
	if cmd == "create" {
		f.Func("id", "optional stable UUID for the new note", func(v string) error { p.ID = &v; return nil })
	}
	if cmd == "create" || cmd == "update" {
		for _, opt := range []struct {
			name, usage string
			value       **string
		}{
			{"title", "one-line title", &p.Title}, {"description", "Markdown body", &p.Description},
			{"start", "first available date or instant", &p.Start}, {"due", "last day or deadline instant", &p.Due},
			{"warn", "when the signal turns amber", &p.Warn}, {"deadline", "hard or soft", &p.Deadline},
		} {
			f.Func(opt.name, opt.usage, func(v string) error { *opt.value = &v; return nil })
		}
	}
	if cmd == "snooze" {
		f.Func("until", "future RFC3339 instant, or an empty string to resume", func(v string) error { p.SnoozedUntil = &v; return nil })
	}
	if cmd != "create" {
		if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
			return nil, f.Parse(args)
		}
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			return nil, fmt.Errorf("usage: remindersctl %s ID [options] (put the reminder ID before the options)", cmd)
		}
		id, args = args[0], args[1:]
	}
	if err := f.Parse(args); err != nil {
		return nil, err
	}
	if f.NArg() != 0 {
		return nil, errors.New("unexpected extra arguments")
	}
	if cmd == "create" {
		return client.Create(ctx, p)
	}
	if cmd == "snooze" && p.SnoozedUntil == nil {
		return nil, errors.New("snooze needs --until RFC3339")
	}
	if cmd == "update" && p == (core.Patch{}) {
		return nil, errors.New("supply at least one field to update")
	}
	if rev == "" {
		r, err := client.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		rev = r.Revision
	}
	if cmd == "delete" {
		return map[string]string{"id": id, "status": "deleted"}, client.Delete(ctx, id, rev)
	}
	if cmd == "complete" || cmd == "reopen" {
		done := cmd == "complete"
		p.Done = &done
	}
	return client.Update(ctx, id, rev, p)
}
