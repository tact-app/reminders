# 📅 Tact Reminders

Tact shows which reminders you can act on before their deadlines. Each reminder is a Markdown note in your Obsidian vault. Today, Stack, Timeline and Gantt read the same working windows as the CLI and your agent.

**Ask Tact** connects the current view or a selected reminder to a local Claude Code or Codex client. Ask “When should I start?” or request a new deadline. Review the old and new values, then apply a change against the saved revision. The dashboard shows the resulting signal.

```sh
brew install --formula octolab/tap/reminders
brew services start octolab/tap/reminders   # then open http://reminders.localhost:17843/
remindersctl --json list --view today       # the same windows from the terminal
remindersctl skill install --agent claude-code,codex
```

The current release is [v0.1.0](https://reminders.octolab.org/changelog/v0.1.0/), for macOS and Linux on `amd64` and `arm64`; archives are on the [release page](https://github.com/tact-app/reminders/releases/tag/v0.1.0). The service reads the vault named in `~/.config/tact-reminders/service.json`; the [quick start](https://reminders.octolab.org/quickstart/) shows how to point it at your vault and create a first working window.

In **Stack**, choose **Ask** on a reminder's row. Pick a provider and read the context before sending; its CLI needs to be signed in and available on the service PATH. **Share this view with an external agent** copies `remindersctl --json screen TAB` for an external agent. `remindersctl mcp` exposes the same reminder operations and per-tab context over stdio. The [CLI skill](skills/reminders/SKILL.md) and [migration skill](skills/sync/SKILL.md) cover daily use and moving supported fields to or from an Apple list; `remindersctl skill install` gives them to Claude Code or Codex, and the [OctoLab catalog](https://skills.octolab.org/) has them as the `reminders` plugin.

## Guides

- [Quick start](https://reminders.octolab.org/quickstart/)
- [Windows and signals](https://reminders.octolab.org/windows/)
- [Markdown and Obsidian](https://reminders.octolab.org/markdown/)
- [Agent access](https://reminders.octolab.org/agents/)
- [Apple migration](https://reminders.octolab.org/apple/)
- [v0.1.0 release notes](https://reminders.octolab.org/changelog/v0.1.0/)

## Development

<details>
<summary>Build from source</summary>

To work on Tact Reminders itself, clone the repository and build it with Go 1.27 or newer:

```sh
git clone https://github.com/tact-app/reminders.git
cd reminders
make setup
make install
source bin/activate
reminders --vault "$HOME/Tact Demo" --init-templates
```

`make setup` wires the git hooks in `.github/hooks` and installs the development tools into `bin/<os>/<arch>`, where `make install` puts both binaries and `source bin/activate` adds them to `PATH`; `make help` lists the other targets. The module path is `go.octolab.org/tact/reminders`.

`make verify` runs the checks of every push, `make docs-check` builds the site and checks its links, and `make test-browser` runs the site, agent and dashboard flows in headless Chrome against a disposable vault; install its Chromium once with `npm --prefix tests ci && (cd tests && npx playwright-core install chromium)`.

</details>

How the repository is checked, released and kept healthy: [AGENTS.md](AGENTS.md), [.github/workflows/README.md](.github/workflows/README.md) and [tools/README.md](tools/README.md). The site and its sources: [docs/README.md](docs/README.md).
