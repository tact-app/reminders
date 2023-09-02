// Package mcpserver exposes the local Reminders service to MCP clients over stdio.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.octolab.org/tact/reminders/internal/assistant"
	"go.octolab.org/tact/reminders/internal/buildinfo"
	"go.octolab.org/tact/reminders/internal/control"
	"go.octolab.org/tact/reminders/internal/core"
)

type screenInput struct {
	Tab string `json:"tab" jsonschema:"The UUID shared by the person from Ask Tact in the dashboard"`
}

type listInput struct {
	View string `json:"view,omitempty" jsonschema:"stack (default), today, timeline, or gantt"`
}

type idInput struct {
	ID string `json:"id" jsonschema:"Stable reminder UUID"`
}

type mutation struct {
	idInput
	Revision string `json:"revision" jsonschema:"Revision returned by the latest read of this reminder"`
}

func (m mutation) check() error {
	if strings.TrimSpace(m.Revision) == "" {
		return &control.HTTPError{Status: http.StatusPreconditionRequired, Message: "get_reminder returns the revision needed for this change"}
	}
	return nil
}

func (m mutation) update(ctx context.Context, client *control.Client, patch core.Patch) (core.Item, error) {
	if err := m.check(); err != nil {
		return core.Item{}, err
	}
	return client.Update(ctx, m.ID, m.Revision, patch)
}

type noteFields struct {
	Description *string `json:"description,omitempty" jsonschema:"Markdown note body"`
	Start       *string `json:"start,omitempty" jsonschema:"First active date (YYYY-MM-DD) or RFC3339 instant with offset"`
	Deadline    *string `json:"deadline,omitempty" jsonschema:"hard or soft; a missed soft deadline stays amber"`
	Warn        *string `json:"warn,omitempty" jsonschema:"Warning date or instant; an empty string restores the default"`
}

func (fields noteFields) patch(title, due *string) core.Patch {
	return core.Patch{Title: title, Due: due, Description: fields.Description,
		Start: fields.Start, Deadline: fields.Deadline, Warn: fields.Warn}
}

type createInput struct {
	noteFields
	ID    *string `json:"id,omitempty" jsonschema:"Optional client-supplied UUID; an existing UUID conflicts"`
	Title string  `json:"title" jsonschema:"One-line reminder title"`
	Due   string  `json:"due" jsonschema:"Inclusive local date (YYYY-MM-DD) or RFC3339 deadline with offset"`
}

type updateInput struct {
	mutation
	noteFields
	Title *string `json:"title,omitempty" jsonschema:"Replacement one-line title"`
	Due   *string `json:"due,omitempty" jsonschema:"Replacement inclusive local date or RFC3339 deadline with offset"`
}

type snoozeInput struct {
	mutation
	Until string `json:"until" jsonschema:"Future RFC3339 instant with offset, or an empty string to resume notices now"`
}

type deletion struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

// Run serves a single MCP session. The configured HTTP service remains the sole writer.
func Run(ctx context.Context, client *control.Client) error {
	server := mcp.NewServer(&mcp.Implementation{Name: "reminders", Version: buildinfo.Version}, &mcp.ServerOptions{
		Instructions: "Read from the active Markdown vault. Pass the revision from a read when changing or deleting an existing reminder. On conflict, read it again and reconcile your edit.",
	})
	server.AddReceivingMiddleware(toolErrors)
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
	create := &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}
	change := &mcp.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: new(false)}

	add(server, "list_reminders", "Read reminders in the selected view, including their revisions and current signals.", read,
		func(ctx context.Context, in listInput) (core.List, error) { return client.List(ctx, in.View) })
	add(server, "get_screen", "Read the view, time range, selected reminder, and visible reminder summaries of one shared dashboard tab. Use this for 'this reminder' or 'this view'.", read,
		func(ctx context.Context, in screenInput) (assistant.Snapshot, error) {
			return client.Screen(ctx, in.Tab)
		})
	add(server, "get_reminder", "Read one reminder by UUID, including its revision.", read,
		func(ctx context.Context, in idInput) (core.Item, error) { return client.Get(ctx, in.ID) })
	add(server, "list_notifications", "Read the amber and red reminders currently due for a notice.", read,
		func(ctx context.Context, _ struct{}) (core.List, error) { return client.Notifications(ctx) })
	add(server, "create_reminder", "Create a Markdown reminder and return its ID, revision and saved fields.", create,
		func(ctx context.Context, in createInput) (core.Item, error) {
			patch := in.patch(&in.Title, &in.Due)
			patch.ID = in.ID
			return client.Create(ctx, patch)
		})
	add(server, "update_reminder", "Edit the supplied fields and return the saved reminder. Omitted fields retain their values.", change,
		func(ctx context.Context, in updateInput) (core.Item, error) {
			return in.update(ctx, client, in.patch(in.Title, in.Due))
		})
	add(server, "complete_reminder", "Complete the reminder and return its saved state.", change,
		func(ctx context.Context, in mutation) (core.Item, error) {
			return in.update(ctx, client, core.Patch{Done: new(true)})
		})
	add(server, "reopen_reminder", "Reopen a completed reminder and return its saved state.", change,
		func(ctx context.Context, in mutation) (core.Item, error) {
			return in.update(ctx, client, core.Patch{Done: new(false)})
		})
	add(server, "snooze_reminder", "Defer or resume notices while keeping the same deadline and active window.", change,
		func(ctx context.Context, in snoozeInput) (core.Item, error) {
			return in.update(ctx, client, core.Patch{SnoozedUntil: &in.Until})
		})
	add(server, "delete_reminder", "Move the reminder into the vault trash.", change,
		func(ctx context.Context, in mutation) (deletion, error) {
			if err := in.check(); err != nil {
				return deletion{}, err
			}
			if err := client.Delete(ctx, in.ID, in.Revision); err != nil {
				return deletion{}, err
			}
			return deletion{ID: in.ID, Deleted: true}, nil
		})
	return server.Run(ctx, &mcp.StdioTransport{})
}

// The SDK derives both schemas, validates arguments, and supplies structured and text results.
func add[In, Out any](s *mcp.Server, name, description string, hints *mcp.ToolAnnotations, action func(context.Context, In) (Out, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description, Annotations: hints},
		func(ctx context.Context, _ *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
			out, err := action(ctx, input)
			return nil, out, err
		})
}

type problem struct {
	Error  string `json:"error"`
	Status int    `json:"status,omitempty"`
	Hint   string `json:"hint,omitempty"`
}

// Preserve MCP's tool-error flag and expose parseable errors, including schema failures
// that the SDK catches before it invokes a typed handler.
func toolErrors(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		result, err := next(ctx, method, request)
		call, ok := result.(*mcp.CallToolResult)
		if !ok || !call.IsError || call.GetError() == nil {
			return result, err
		}
		detail := problem{Error: call.GetError().Error()}
		var failure *control.HTTPError
		if errors.As(call.GetError(), &failure) {
			detail.Status = failure.Status
			if failure.Status == http.StatusConflict || failure.Status == http.StatusPreconditionRequired {
				detail.Hint = "Use get_reminder, reconcile the current fields and supply its revision."
			}
		}
		raw, _ := json.Marshal(detail) // strings and an integer
		call.Content = []mcp.Content{&mcp.TextContent{Text: string(raw)}}
		return result, err
	}
}
