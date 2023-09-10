# Agent guide

## Working together

Ask questions and request decisions once in the current conversation. Use the terminal question prompt when available. Wait when work depends on the answer. Use Plannotator for reviews when the owner requests it.

Use a feature worktree under `~/Sandbox/tact-app/reminders` for implementation. Keep personal vaults, screenshots, review transcripts and release drafts in ignored storage (`.agents/`). Use an ephemeral loopback port and a disposable vault for tests; never write to a personal vault.

## Features

A larger feature goes from its issue to the code to the user guide.

- **The issue comes first.** Before you implement it, its issue in `.github/issues/REM-N.md` states the expected behavior, the limits and the acceptance criteria. When the requirements change, update the issue before the code. The issue sets the requirements: don't rewrite it to fit a defect or a limit of the implementation.
- **The guide finishes it.** A feature is done when `docs/content/` describes it for users: what it does, how to use it, and an example of the result. Check the examples against the code and `--help`. The guide and the affected skills in `skills/` change in the product commit ([ground rules](#ground-rules)); what a guide may claim is in [docs/README.md](docs/README.md#keep-the-release-accurate).
- A guide stands on its own: no development history, implementation plans, test reports, internals or promises of unreleased behavior.

## Product contract

Use [docs/DESIGN.md](docs/DESIGN.md) when changing the dashboard, its shared tokens or the site. Keep the agent's shared screen aligned with the visible rows, selection, whole-vault attention digest, filters and time range. Confirm the proposed fields and then the saved Markdown on a disposable vault.

The service owns the reminder actions and their time semantics. Browser UI, CLI and MCP all read and change the same vault through the service. Test a new capability through its normal entry points. Preserve handwritten Markdown, unknown frontmatter and stable note identity. Check local-day arithmetic across DST and fixed instants with an explicit offset.

For day-to-day operations from a checkout, read [the reminders skill](skills/reminders/SKILL.md) or [the Apple transfer skill](skills/sync/SKILL.md). An MCP client can start `remindersctl mcp` and discover its tools without any API key; [agent access](docs/content/agents.md) includes the client configuration.

## Binaries

Tact Reminders ships two binaries from one module, `go.octolab.org/tact/reminders`: the service `reminders` (`cmd/reminders`) and its client `remindersctl` (`cmd/remindersctl`). Both go into every archive and the one Formula; `make install` and `make go-build` build both into `bin/<os>/<arch>/`, and `source bin/activate` puts them on `PATH`. `remindersctl` embeds the two agent skills, `reminders` and `sync`, for its own version: `remindersctl skill info --json` reports their digests, which the release compares with the archives and the catalog.

## Local services

`reminders` is a local service. It follows the convention of octopot/indexit, octomation/maintainer and octomation/pulse: it listens on loopback only, on `127.0.0.1` and `::1`, and answers at `http://reminders.localhost:17843/`. The Formula carries its service block: `brew services start octolab/tap/reminders` runs it as the user, without root, with the log in `$(brew --prefix)/var/log/reminders.log`. Installing the Formula does not start it. Under launchd the service has no shell environment, so the vault comes from `~/.config/tact-reminders/service.json`.
## Issues and the board

The issues are mirrored in `.github/issues/` and laid out in `.github/roadmap/` by the `projects:maintainer` skill; `maintainer.py lint` checks the files. Local codes (`REM-N`) can exist before their GitHub issues; only real GitHub numbers belong in commit references. The mirror changes with the commit that changes the issue's state, or with the next `chore(project): sync the mirror …` commit.

## Releasing

A release is a curated note plus a signed tag. A stable release also publishes the agent skills to the [octolab/skills](https://github.com/octolab/skills) catalog, the Formula to [octolab/homebrew-tap](https://github.com/octolab/homebrew-tap), the installer to [install.octolab.org](https://install.octolab.org/) and the module to [go.octolab.org](https://go.octolab.org/) through [octolab/vanity](https://github.com/octolab/vanity). A prerelease (`vX.Y.Z-rcN`) is a release too: it has its own note and tag and is frozen once published. GoReleaser publishes it as a prerelease that never becomes *Latest* and leaves the tap as it is, and the catalogs keep stable releases only. Pipeline mechanics, secrets and hooks are in [.github/workflows/README.md](.github/workflows/README.md); docs conventions are in [docs/README.md](docs/README.md#keep-the-release-accurate).

### Ground rules

- The agent brings the shells, the maintainer fires: the agent prepares each step in full and hands over one command; the maintainer reviews it in Sublime Merge, commits, tags and pushes. Nothing else waits for him.
- A change is a series of commits planned up front, each bound to its issue (`, issue #N` while it is in progress, `, closes #N` on the commit that finishes it). During parallel work the index stays free for the owner. Once he accepts the series, the agent stages one self-contained commit at a time, checks its staged stat, writes its message to a file outside the repository and gives `git contrib < /absolute/path/to/message`: `type(scope): summary`, then, when it helps, a body wrapped at 72 columns. It checks HEAD after each acknowledgement before staging the next one. An intermediate state the working tree no longer has is staged from blobs (`git hash-object -w` and `git update-index --cacheinfo`), leaving the tree as it is. Tests and linters run on the end state, not on each commit.
- What can be verified mechanically the agent does without asking: the checks before the release, the release commit, the note, the image and the tag annotation, the checks after the push with the upgrade of this Mac, the issue mirror, the announcement row, `.github/self-control.md` and the cleanup. It asks only for decisions: scope, wording the owner cares about, a criterion to change.
- Product changes first, release commit last: `chore(release): prepare vX.Y.Z`. A guide that explains new behavior changes with the product commit, and so do the agent skills in `skills/reminders/` and `skills/sync/`; `go test ./skills ./cmd/remindersctl` keeps them valid, embedded and in step with the CLI.
- The binaries are the source of truth for what the docs, the notes and the skills claim.
- A published release is frozen: its tag, annotation, image and catalog entries stay as tagged. Its note may still get pictures or wording that keep it true to the tag. A missed fix ships in the next patch, or in the next candidate before the final tag.
- A release that changes stored data, configuration or URLs ships with the way to move to it, and the agent moves this Mac with it: it backs up the vault and the configuration, migrates them, checks that the running service and both binaries work on the result, and removes the backup once the owner confirms.

### Before you start

`git fetch` and reconcile `main` with `origin/main`, then:

```sh
for w in ci cd.docs tools doctor; do gh run list -w "$w.yml" -b main -L 1; done
gh run list -R octolab/skills -w ci.yml -b main -L 1
make doctor
make docs-check
```

- The latest `ci` and `cd.docs` runs on `main` are green.
- `tools` is green, or fails only on govulncheck advisories in `tools/` that have no fixed version (`Fixed in: N/A`): `cd` installs the tools but doesn't scan them.
- `doctor` is green: it mints the tap, skill, module and installer catalog tokens from the OctoLab Releaser App, which proves the App can publish to each. If the App, its installations, the `OCTOLAB_RELEASER_*` secrets or `doctor.yml` changed since its last run, run it again: `make workflow-doctor REASON="before vX.Y.Z"` dispatches it on `main` and waits for the result; `REASON` is optional.
- `ci` in `octolab/skills` is green, and its `catalog.json` registers `reminders` with the extra skill `sync`: the publish action refuses an invalid catalog and an unregistered tool.
- `make doctor` has no `fail`.

On the candidate commit, with `GITHUB_TOKEN` set:

```sh
make clean-check
make test-browser
```

`clean-check` runs `make verify`, `make docs-check`, `make go-integration-test`, `make go-dist-check` and `make release-config-check` on a clean worktree of `HEAD`, with the pinned tools of this tree, so uncommitted work, such as another session's, neither blocks the checks nor slips into them. `test-browser` runs the site, the agent and the dashboard flows in headless Chrome on a disposable vault and an ephemeral port. A failure stops the release until its cause is fixed or the owner accepts it as unrelated to the release.

Exercise the candidate by hand on a disposable vault: a new vault, a restarted service, the real CLI, MCP and the web views, and an Ask Tact proposal applied and undone with a signed-in provider.

`make release-config-check` accepts exactly the GoReleaser `brews` deprecation and nothing else: `brews` ships both binaries and the macOS service as one Formula.

### 1. Changelog

The note covers everything that changed since the last stable release, not only the issues of the milestone, and a final note after candidates also counts from that stable tag. Read the whole range before writing (for the first release, from the initial commit):

```sh
base="$(git describe --tags --abbrev=0 --exclude='*-rc*' 2>/dev/null || git rev-list --max-parents=0 HEAD)"
git log --oneline "$base"..HEAD
git diff --stat "$base"..HEAD -- . ':!docs' ':!tools' ':!tests' ':!.github' ':!AGENTS.md'
```

Go through every product change the second command lists: the service, the dashboard, the CLI and MCP, the agent skills, the release channels, and each dependency the binaries ship with (`go.mod`), whose own release notes say whether users see a difference. Only what users get goes into the note; tooling, CI, docs and the mirror stay out, however large.

Write `docs/content/changelog/vX.Y.Z.md`; it becomes the GitHub release:

```md
---
title: vX.Y.Z — Slogan.
description: One sentence on what changed for the user.
---

# vX.Y.Z — Slogan.

Lead paragraph: what the release does, in terms of views, commands and results.

## A section per user-facing change

Short, concrete paragraphs or bullets.

## Known limitations

- What the release does not do yet, in user terms.

**Upgrade:** with Homebrew, run `brew update` followed by `brew upgrade --formula octolab/tap/reminders` and `brew services restart octolab/tap/reminders`. With the install script, pass the tag: `sh -s -- -b ~/.local/bin vX.Y.Z`. With Go, run `go install go.octolab.org/tact/reminders/cmd/...@vX.Y.Z`. Run `reminders version` and `remindersctl version` to check. If you use the agent skills, [replace them](/agents/#keep-them-in-step) with the new binary's copies.
```

- English; a short slogan ending with a period.
- Only what users get: behavior and the compatibility of the vault, its Markdown and the configuration, no docs, tools or CI/CD. Explain jargon in user terms; no comparisons to release candidates.
- Links are site-relative with a trailing slash (`render` makes them absolute for the GitHub release). Markdown and HTML only.
- The first release has no **Upgrade:** paragraph: it says how to install instead.

A prerelease note, `vX.Y.Z-rcN.md`, is short and self-contained: what to try, what to report, and links only to pages that are already on the site, not to the final note. The site build leaves it out: only stable notes become pages. Of the list below, a prerelease changes only the `SKILL.md` of each skill: the current version elsewhere stays the stable one.

Then, in the same release commit:

- Nothing in `docs/scripts/build.mjs` or `docs/src/landing.html`: every stable note in `docs/content/changelog/` becomes a page and a line on `changelog/`, and the newest one names the release pill, the release-notes card and the footer link.
- The current version in `README.md`, `docs/README.md`, `docs/content/quickstart.md` and the guides, catalog tags such as `reminders--vX.Y.Z` included.
- `skills/reminders/SKILL.md` and `skills/sync/SKILL.md`: `metadata.version` is the tag without `v`; `tool-version-range` and any range in the skill's text become `>=0.Y.Z <0.(Y+1).0` before 1.0, `>=X.Y.Z <(X+1).0.0` after, and the exact tag without `v` for a prerelease, such as `=0.2.0-rc1`. `make release-check` rejects another version, `go test ./skills` mismatched ranges.

```sh
grep -rn 'X\.Y\.W' README.md docs/README.md docs/content docs/src skills  # only old notes and "since" facts may remain
go test ./skills ./cmd/remindersctl
node .github/scripts/release.mjs render vX.Y.Z --site-url https://reminders.octolab.org/ --out "$(mktemp -d)/notes.md"
TARGET=static SITE_URL=https://reminders.octolab.org/ ./Taskfile docs npm run build
```

### 2. Social preview image

`docs/public/og.png` (1200 × 630) is a screenshot of the landing, rendered by `docs/scripts/social-preview.mjs` from a local preview: the headline with the release pill, which names the newest note, over the week with the agent's proposal. Build the site with the new note, serve it and render the image again, as [docs/README.md](docs/README.md) describes. Compare the new image with the previous one: only the version label may differ unless the landing changed in this release. A prerelease doesn't change the image.

### 3. Tag annotation

Follow the previous tag, `git tag -l --format='%(contents)' vX.Y.W`:

```text
vX.Y.Z — Slogan.

One or two sentences on what the release does, wrapped
at 72 columns.

- lowercase imperative bullets without trailing periods

Release notes: docs/content/changelog/vX.Y.Z.md
```

Same scope as the note. Write it to `.agents/release/vX.Y.Z/annotation.txt`: `.agents/` is not tracked, so it never reaches a commit.

### 4. Tag, check, push

For a prerelease, record the stable channels first:

```sh
gh release view --json tagName -q .tagName
gh api repos/octolab/homebrew-tap/contents/Formula/reminders.rb -q .sha
```

Then the maintainer runs one line, which the agent hands over with the release commit:

```sh
git tag -s vX.Y.Z -F .agents/release/vX.Y.Z/annotation.txt && git tag -v vX.Y.Z && make clean-check CHECKS=release-check TAG=vX.Y.Z && git push --atomic origin main vX.Y.Z
```

Run it on `main` with the release commit checked out: `make release-check` checks the tag against the branch you are about to push, as the `pre-push` hook does, together with tidy modules and the GoReleaser config. `clean-check` runs it on a clean worktree of the tag, so the tree may hold uncommitted work that is not part of the release.

`git tag -v` must report a good signature from a key GitHub knows for your email: `cd` checks that GitHub verifies the tag before anything is published, and the catalogs publish only from a verified tag.

If the push lock is set (`remote.origin.pushurl` is `no_push`), lift it for this push only and set it again afterwards.

Never push the tag separately. A tag pushed by mistake can be deleted only before the GitHub release exists; after that, ship the next patch.

### 5. After the push

The agent runs this section by itself once the push is done, the upgrade of this Mac included, and reports what it saw.

```sh
gh run watch --exit-status "$(gh run list -w cd.yml -c "$(git rev-parse 'vX.Y.Z^{commit}')" -L 1 --json databaseId -q '.[0].databaseId')"
gh release view vX.Y.Z --json name,isPrerelease,assets -q '.name, .isPrerelease, .assets[].name'
gh api 'repos/octolab/homebrew-tap/commits?per_page=1' -q '.[] | .commit.verification.verified, .commit.message'
gh api repos/octolab/skills/commits/reminders--vX.Y.Z -q '.commit.verification.verified, .commit.message'
gh run list -R octolab/skills -w ci.install.yml -b reminders--vX.Y.Z -L 1
```

- `cd` is green; for a prerelease, its skill, vanity and install jobs are skipped. If `gh run watch` says the run is not found, `cd` hasn't started yet: run the line again.
- The release has the note's title and body, four archives and `checksums.txt`.
- A stable release: the Formula commit for vX.Y.Z in the tap is verified, signed as the App.
- A prerelease: `isPrerelease` is `true`, `gh release view --json tagName -q .tagName` still names the previous stable release, and the Formula has the recorded `sha`.
- Every channel delivers vX.Y.Z, checked by `reminders version`, `remindersctl version` and `remindersctl --help`, not by a successful download alone: the archives, the installer `curl -sSf https://install.octolab.org/reminders | sh -s -- -b <dir> vX.Y.Z` (the `install` job renders it for each stable release: its first lines name install-action), `go install go.octolab.org/tact/reminders/cmd/...@vX.Y.Z` (and `@latest` for a stable release) outside a checkout, and Homebrew: `brew update && brew upgrade --formula octolab/tap/reminders && reminders version`.
- On macOS, after `brew services restart octolab/tap/reminders`, `curl -fsS http://reminders.localhost:17843/ -o /dev/null -w '%{http_code}'` prints `200` and the dashboard opens the configured vault; `remindersctl list` shows the same revision as the browser.
- A stable release only: the catalog tag `reminders--vX.Y.Z` points at a verified commit, and `ci (install)` there is green for that tag. The skill job's step "Compare the catalog with the release binary" passed: it read `plugins/reminders/skills/` at that tag back and proved that the catalog holds exactly the skills of the release binary, with the digests `remindersctl skill info --json` gives.
- A stable release only: the catalog plugins are updated, then `remindersctl skill status --agent claude-code,codex --exact` passes:

  ```sh
  claude plugin marketplace update octolab && claude plugin update reminders@octolab
  codex plugin marketplace upgrade octolab && codex plugin add reminders@octolab
  ```

  The skills come from the catalog, not from `remindersctl skill install`; `ci` checks that install on every change. A copy that `status` reports next to the plugin is a leftover: remove it, the agent would load both.
- A stable release only: `go.octolab.org/tact/reminders` answers with its `go-import` tag, and the vanity, install and tap catalogs list the new version; a new project gets its cards there by hand, as each catalog's AGENTS.md describes.
- The site shows the new changelog page and release pill at https://reminders.octolab.org/ once `cd.docs` finishes for the release commit.
- The change of the release works with the installed binaries on this Mac, on the owner's real vault where it touches it.
- What the owner has to see himself, such as notifications in a browser or the Apple Reminders round trip, goes to [.github/self-control.md](.github/self-control.md).

### When `cd` fails

- **Before the GitHub release exists** (the tag checks, tests or the build; `gh release view vX.Y.Z` finds no release): nothing is published. Delete the tag with `git push --delete origin vX.Y.Z && git tag -d vX.Y.Z`, fix the cause on `main` or in your signing setup, and go back to step 4.
- **A prerelease reached a stable channel** (*Latest* or the tap changed): restore the previous stable release as *Latest* and the Formula, then file an issue before the next candidate.
- **Only the skill, vanity or install job failed**: the release and the tap are out and stay. Fix the cause, for example the App's installation on the catalog or the tool's entry in `octolab/skills/catalog.json`, and run the failed job again: `gh run rerun <run-id> --failed`.
- **The catalog compare failed after `reminders--vX.Y.Z` exists**: the catalog tag is frozen like the release. Read the step's errors first. If the compare itself could not run (the token, the network, the GitHub API), run the failed job again. If the catalog holds a missing, an extra or a different skill, the publication was wrong: leave the tag, file an issue and ship the fix in the next patch.
- **Anything else after the release exists**: it is frozen; ship the fix in the next patch.

### 6. Announcement

Add a row for "Latest contributions" in the [kamilsk/kamilsk](https://github.com/kamilsk/kamilsk) profile README, in the checkout `~/Development/public/kamilsk/kamilsk`, stage it and hand over its `git contrib` with a message that tells the release:

```text
chore: add reminders vX.Y.Z to contribution log

Announce vX.Y.Z, "Slogan.": what the user gets from the release, in one
or two sentences of the note's scope, wrapped at 72 columns.

Release notes: https://github.com/tact-app/reminders/releases/tag/vX.Y.Z
```

Newest first, one row per release day; a prerelease gets no row. Follow the rows of the other projects: the reference label is the project initials plus the version digits, and Notes is a short phrase saying what the user gets.

### 7. Self-control and cleanup

[.github/self-control.md](.github/self-control.md) holds the checks that outlive a session: each item says when to look, what proves it and what to do if it fails. The agent adds the checks a release leaves open, removes an item once it is proven or filed as an issue, and keeps the follow-ups that still need one. The file is public: no private paths, notes, secrets or names of agent sessions.

The drafts of a release live in `.agents/release/vX.Y.Z/` (plan, note, annotation, migration). After the checks of step 5 the agent removes them, its scratch services, builds, disposable vaults and test folders, and any backup the owner has confirmed.
