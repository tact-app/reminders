---
title: Agent access
description: Ask Claude Code or Codex about the visible view, review proposed changes and share a tab with an external agent.
---

# Agent access

Ask Tact about a reminder on your screen. You decide which changes to save.

## Start with the full picture

Open **Today** to see urgent work and the windows starting in the displayed week. Counts under each day reveal shared deadlines. Ask “Which deadlines overlap in this view?” Then choose **Ask** on a flexible reminder and request a move that keeps the hard deadlines unchanged. Compare the solid and dashed windows and the before/after day counts. **Apply** saves that one change and reads the note back.

To see the other direction, leave an editor draft open and [make a change from your terminal](#work-from-your-terminal). The row updates while your draft stays in place.

## Try one reminder

In **Stack**, find **Review page proofs** from the [quick start](quickstart.md) and choose **Ask** on its row. Pick Claude Code or Codex, then ask “When should I start?”

Then ask “Move it one day later.” Check that the proposed due date moves from 15 May to 16 May. **Apply** saves 16 May and shows the resulting signal. **Dismiss** keeps 15 May.

## Set up a local provider

Choose **Claude Code** or **Codex** in the provider picker. The service discovers the `claude` and `codex` executables on its own PATH. Install and sign in to the client you want to use. For Claude Code, run `claude auth login` and check `claude auth status`. For Codex, run `codex login` and check `codex login status`. Restart the Tact service with that executable on its PATH. A Homebrew service may have a different PATH from your interactive shell.

The picker shows whether a client is installed. Sending a turn also exercises the client’s account or provider configuration. If the provider reports a sign-in or connection error, fix it in that client and retry. You can cancel a pending turn in the panel.

## Choose the context

Choose **Ask** on a reminder row to include its note. **Clear selection** returns to the whole view. With the whole view selected, try “Which open reminders are approaching their deadline?” Check the provider and scope before you send.

The **Shared with your agent** card at the top of the panel names the view and lists what goes with a question: the visible rows, the selected note, the whole-vault urgency and the service time. Open **Inspect what the agent reads** to see the exact snapshot the service resolves for this tab. You can also press ⌘K (Ctrl+K on Linux), type a question and choose **Ask** to send it with the current view.

A turn includes the view, Gantt range, service time and time zone, plus up to 24 compact summaries of visible reminders. A selected reminder also contributes its ID, revision, dates, signal and description, capped at 1,200 characters. A separate whole-vault digest includes overdue and approaching counts, the next hard deadline and up to eight urgent records, even when Stack is filtered to completed reminders. The panel identifies truncated context. Use the provider you trust to process the selected data. Its CLI runs on this computer and uses its configured model service.

Today shares its active windows and the upcoming windows that start inside the displayed week. The day counts show how many visible reminders fall due, so a question about a crowded day uses the same rows you see. After Apply, the changed row is marked **Saved by Tact**.

## Review a change

![A proposal on the dashboard: the dashed band shows the new window under the saved one, Thursday drops from 3 to 2 deadlines, and Apply or Dismiss sit beside the row and in the panel.](../assets/figures/review-change.jpg)

Read the reminder name and each old and new field value. On **Apply**, Tact checks the saved revision before updating the note. A due-date or completion change can also clear an existing snooze. A time change appears as a dashed band before you apply it. The result shows the saved values and the recomputed signal. **Dismiss** discards the proposal. When the note has changed in Obsidian, **Read current view** loads the latest saved fields; your question returns to the composer so you can revise and send it again. On a phone, the selected timeline and Apply/Dismiss remain visible while you read the explanation. Proposals expire after five minutes.

## Work from your terminal

Keep the dashboard open and create a reminder with the CLI or an MCP client. The visible page checks for vault changes every two seconds. A new record appears with **Added in vault**; an externally changed one says **Updated in vault**. Your unsent question and editor draft stay in place. Hidden tabs refresh when you return. This also works for valid changes made in Obsidian.

```sh
remindersctl create --title 'Collect the finished prints' \
  --start 2026-05-15 --due 2026-05-17
```

Use dates around today, or open **Stack** to find this fixed-date example. CLI and MCP calls directly perform the operation you request. The embedded conversation instead proposes a change for review. It reasons over the disclosed snapshot and recent messages; it has no shell, vault access or additional read tools. Ask it about a different item by selecting that item. External agents can use the domain tools below to fetch more records.

Conversation and proposal state belongs to the open page. Reloading starts a new session; reminders already saved remain in the vault. If an external change removes a selected reminder, Tact clears the selection and preserves your question.

## Share the current view

In **Ask Tact**, open **Share this view with an external agent** and copy its command to an external client. The command includes this page’s token. Use the token from the tab you mean when you have more than one Tact view open.

```sh
remindersctl --json screen TAB
```

Replace `TAB` with the shared token, or run the copied command directly. An MCP client can call `get_screen` with the same `tab` argument. Both read the current view, range, visible reminders and selected record of that tab. In browsers that expose `navigator.modelContext`, Tact also registers a read-only in-page `get_screen` tool. That tool already belongs to the current page and takes no tab argument. Refreshing the page creates a fresh token. The previous token expires after 30 minutes of inactivity or when the service restarts. Share again from the current page if the token has expired.

## Command line

Use the global `--json` option before the command for machine-readable output. `remindersctl notifications` lists notices ready for delivery. The ID is stable across title changes and file renames.

```sh
remindersctl --json list --view today
remindersctl --json get YOUR_REMINDER_ID
remindersctl update YOUR_REMINDER_ID --title 'Review final page proofs'
remindersctl snooze YOUR_REMINDER_ID --until 2026-05-14T15:00:00+02:00
remindersctl complete YOUR_REMINDER_ID
remindersctl reopen YOUR_REMINDER_ID
```

Choose a future time when trying snooze. Use `remindersctl snooze YOUR_REMINDER_ID --until ''` to resume notices immediately. When a caller may retry a create after losing its response, use `--id` with a freshly generated UUID and read back that ID to check the result. Use `remindersctl delete YOUR_REMINDER_ID` when you intend to remove the note from the reminder folder. The CLI can also list `stack`, `timeline` and `gantt`. For work based on an earlier read, pass `--revision` and the returned revision after the ID to keep the update conditional on that version.

## MCP over stdio

Configure your MCP client to start the built `remindersctl` with the `mcp` subcommand. The absolute executable path makes the configuration independent of the client's working directory. For another service address, put `--url` and its value before `mcp`.

```json
{
  "mcpServers": {
    "reminders": {
      "command": "/absolute/path/to/remindersctl",
      "args": ["mcp"]
    }
  }
}
```

Use `list_reminders` or `get_reminder` to read, and `create_reminder` to add a record. The tools for changes are `update_reminder`, `complete_reminder`, `reopen_reminder`, `snooze_reminder` and `delete_reminder`. Pass the ID and revision from the latest read to each mutation of an existing reminder. If another client edited the file first, read it again and reconcile the change. `list_notifications` returns the reminders currently due for a notice.

## Skills

`remindersctl` ships two agent skills that teach Claude Code, Codex and other coding agents to work with Tact. **cli** covers the CLI, the MCP tools and the service. **sync** covers [Apple migration](apple.md), including preview, apply and conflicts. Both are written for one release and travel inside the binary, so the copy you install matches your `remindersctl` exactly.

Run `remindersctl skill info` to check the names in your binary. In v0.1.0 the CLI guide is called `reminders`. With a binary that lists `cli`, verify the new installation and check any old standalone `skills/reminders` directory for edits before moving it outside the agent’s skill directories. The installer leaves it intact. Update plugin copies through the plugin manager.

If another tool such as maintainer already owns `skills/cli`, use the plugins to keep `reminders:cli` and `maintainer:cli` separate. A standalone installation cannot replace another tool’s copy, even with `--replace`.

### Install them from the binary

```sh
remindersctl skill install --agent claude-code
remindersctl skill install --agent codex
```

The skills go to `~/.claude/skills/cli` and `~/.claude/skills/sync` for Claude Code (or under `$CLAUDE_CONFIG_DIR/skills`), and to `~/.agents/skills/cli` and `~/.agents/skills/sync` for Codex. Add `--project` to install them into the current directory for one repository only, and `--skill cli` or `--skill sync` to install one of them. This works offline and never contacts the service.

A `sync` folder that another tool installed stays as it is: `install` skips it with a note and installs the `cli` skill. Only `--skill sync` fails on it, as on any folder of another installer.

Start a new agent session. Ask for `/cli` or `/sync` in Claude Code, `$cli` or `$sync` in Codex, or describe what you want: the agent loads a skill when it fits.

### Keep them in step

After upgrading Tact, replace the skills with the new binary’s copies:

```sh
brew upgrade octolab/tap/reminders
remindersctl skill install --agent claude-code,codex --replace
```

`--replace` only replaces a copy that `remindersctl` installed and nobody changed since. Directories from other installers, symbolic links and edited copies are left alone, with an explanation.

To see what your agents load, run `remindersctl skill status`. It checks user and project copies of both skills for Claude Code and Codex, the `reminders` plugins of both agents and the legacy Codex skill directory. For each copy it reports whether it is compatible with your binary and whether it matches the binary’s skill; for copies that `remindersctl` installed it also detects edits. It warns when one agent loads more than one copy of a skill. A binary built from a working tree reports version `dev` and leaves compatibility unknown.

`skill status` exits with `1` when a copy is incompatible or was edited after `remindersctl` installed it. `--exact` also fails on a copy that differs from this release and on a plugin that does not hold exactly the binary’s skills. Use `remindersctl skill status --agent claude-code,codex --exact` to require a matching `cli` skill for both agents: without `--agent`, finding no copies is not an error. A missing sync skill is a note; `--skill sync` requires it too.

`remindersctl skill show` prints the `cli` skill and `--skill sync` the other one, `remindersctl skill info` gives the version, range and digest of each (`--json` prints one object per skill), and `remindersctl skill export -o DIR` writes both into any directory as `DIR/cli` and `DIR/sync`.

### Or get them from the OctoLab catalog

The [OctoLab skills catalog](https://skills.octolab.org/) holds the skills of the latest stable release in the `reminders` plugin of the `octolab` marketplace: check the installed version. The renamed skills load as **reminders:cli** and **reminders:sync**. In v0.1.0 use **reminders:reminders** and **reminders:sync**. Use it if you prefer your agent’s own plugin manager.

| Agent | Install | Update |
| --- | --- | --- |
| Claude Code | `claude plugin marketplace add octolab/skills`, then `claude plugin install reminders@octolab` | `claude plugin update reminders@octolab` |
| Codex | `codex plugin marketplace add octolab/skills`, then `codex plugin add reminders@octolab` | `codex plugin marketplace upgrade octolab`, then `codex plugin add reminders@octolab` |

The catalog follows the latest release, so an update can bring skills newer than your binary. Keep one copy per agent: a plugin and a copy in `~/.claude/skills` both load in Claude Code, a plugin and a copy in `~/.agents/skills` both load in Codex, and the agent may follow the older one. `remindersctl skill status` points out such duplicates and a plugin that lacks one of the skills.
