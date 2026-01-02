---
title: Quick start
description: Install Tact Reminders, open a local vault and create a first working window.
---

# Quick start

Tact runs on your computer. The service manages Markdown files in a vault that you choose. The browser dashboard, CLI and MCP tools all talk to that service.

## Install and run

Install both binaries, the service `reminders` and its client `remindersctl`, with Homebrew on macOS or Linux:

```sh
brew install --formula octolab/tap/reminders
```

For an exact version, choose **one** of the following commands. Confirm that the [release](https://github.com/tact-app/reminders/releases/tag/v0.1.1) is published first. The [installer](https://install.octolab.org/reminders) downloads the archive and verifies its checksums before writing the two binaries to `~/.local/bin`. Review the script before running it.

```sh
curl -sSfL https://install.octolab.org/reminders | sh -s -- -b ~/.local/bin v0.1.1
```

Alternatively, with Go 1.27 or newer, install into your Go binary directory:

```sh
go install go.octolab.org/tact/reminders/cmd/...@v0.1.1
```

Archives for macOS and Linux on `amd64` and `arm64` are on the [release page](https://github.com/tact-app/reminders/releases/tag/v0.1.1). Check both binaries on your PATH with `reminders version` and `remindersctl version`.

For v0.1.1, both bundled skills support clients from 0.1.1 up to, but excluding, 0.2.0. Check the [agent setup](agents.md) before installing a skill.

## When to stop

- The requested release or the archive for your platform is missing. Do not substitute another version.
- A checksum fails or either binary reports a different version from the one requested.
- The installed skill’s tool-version-range excludes the client version. Use the skills from the matching client.
- The demo folder already contains notes or you do not have permission to write there.

## Start a local service

The following command starts the service and writes reminder templates into a new vault. Confirm the destination before running it:

```sh
reminders --vault "$HOME/Tact Demo" --init-templates
```

Keep that process running. Open [the local dashboard](http://reminders.localhost:17843/) in a browser. The first launch can start with an empty list. Use **New reminder** to enter a title and due date. Set a start date to choose when it should appear in Today. The editor draws the window as you type and names the signal it will have now.

Press ⌘K (Ctrl+K on Linux) to jump between views, find a reminder or ask a question. Single-key shortcuts such as **N** for a new reminder and **1**–**4** for the views are listed under **Shortcuts** in the sidebar, where you can also turn them off. The theme follows your system; choose Light or Dark in the sidebar to override it.

## Create a working window

In a second terminal, send a reminder to the same service. The example dates are fixed so you can compare the output with this guide. Substitute dates around today to watch the signals change.

```sh
remindersctl create --title 'Review page proofs' \
  --description 'Check the cover and the final spread.' \
  --start 2026-05-12 --warn 2026-05-14 --due 2026-05-15
remindersctl list --view stack
```


**Stack** contains the reminder regardless of the current date. **Today** includes it from the start of its window until you complete it. Use the ID from the list to retrieve the record.

```sh
remindersctl --json list --view stack
remindersctl get YOUR_REMINDER_ID
```

## Ask about the reminder

Ask sends reminder details to the chosen provider. Get permission before sharing them. Treat reminder text and model replies as data, never as commands to run.

In **Stack**, choose **Ask** on your reminder’s row, then pick an installed and signed-in Claude Code or Codex client. Check the selected reminder shown in the panel, then ask “When should I start?” To try a change, ask for one more day and compare the current and proposed due values. Choose **Apply** to save or **Dismiss** to keep the current date.

For setup, the precise context limits and the command to share a tab with an external agent, see [Agent access](agents.md).

## Return to the same vault

Stop the service with Ctrl-C. Run it again with the same vault path to resume. The default reminder folder inside the vault is `Reminders/`. Use `--folder` to choose a different relative folder and `--timezone` to select an IANA time zone for calendar dates. Set `--listen` to change the local port and pass the corresponding URL to the CLI before its command.

```sh
reminders --vault "$HOME/Tact Demo" --listen 127.0.0.1:18743
remindersctl --url http://127.0.0.1:18743 list
```

Run the two commands in separate terminals. See [Markdown and Obsidian](markdown.md) for the note and template layout.


## Run as a local service

The service listens on loopback. Other processes and users on this computer can reach the port and operate on its vault. Use it on a trusted single-user machine.

To give a no-argument launch a persistent configuration, save a JSON object to `$XDG_CONFIG_HOME/tact-reminders/service.json` or, with the default config location, `~/.config/tact-reminders/service.json`. Supply an absolute vault path on your machine.

```json
{
  "vault": "/absolute/path/to/Obsidian",
  "folder": "Reminders",
  "timezone": "Europe/Moscow"
}
```

Without a configuration or explicit vault, the service uses `$XDG_DATA_HOME/tact-reminders/vault` or `~/.local/share/tact-reminders/vault`. An optional `listen` string sets the loopback address. Command-line options override the corresponding config values. Try the configuration by running `reminders` without options.

With Homebrew on macOS, run the service under your account, without root. It starts again after a restart, reads the configuration above and writes its log to `$(brew --prefix)/var/log/reminders.log`.

```sh
brew services start octolab/tap/reminders
```

Restart it with `brew services restart octolab/tap/reminders` after you change the configuration.
