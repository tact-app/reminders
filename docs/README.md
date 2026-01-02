# Tact Reminders documentation

The site at https://reminders.octolab.org/ is a static export of the landing, five guides, the changelog and the Markdown source of each guide. All fonts and artwork ship with the site. Node runs the builder and the link checks without installed packages, so unlike the Nextra sites of the other OctoLab tools it has no dependencies.

```sh
./Taskfile docs npm run build         # docs/dist, for SITE_URL or https://reminders.octolab.org/
make docs-check                       # build under a root and a project path, check every link
./Taskfile docs npm run serve -- --port 4173
```

Open `http://127.0.0.1:4173/`. `SITE_URL` sets the origin and the base path of canonical and social URLs; `cd.docs.yml` passes the GitHub Pages URL, and a static export (`TARGET=static`) refuses to build without it. Use `--base /reminders/` when serving to preview a project path locally.

- `src/landing.html`, `src/sample.mjs`, `public/site.css`, `public/week.mjs` and `public/study.js` hold the landing and its scripted, provider-free example. `sample.mjs` renders the first frame (Wednesday noon) for readers without JavaScript; `study.js` runs the week, the scripted agent, the signal anatomy and the external-command simulation. The selected record drives the chart, proposal and Markdown card. `go test ./docs/scripts` compares its day-by-day signals and exact boundaries against the real reminder domain.
- `DESIGN.md` defines the shared Tact visual system of the site and the dashboard. The site is dark; the dashboard follows the system theme.
- `content/` holds the user guides. The H1 matches the frontmatter title. A release note in `content/changelog/` is also the release body; the build makes a page of every stable note, lists it on `changelog/`, and points the landing's release pill and the footer at the newest one. A prerelease note (`vX.Y.Z-rcN.md`) stays off the site.
- `../internal/web/static/assets/` supplies the wordmark styles, font files and licenses shared with the service. The example week and reminder on the site are fictional.
- `dist/` is the generated Pages artifact. Source and asset links are relative to each exported page; `404.html` links from the site's own path, since Pages serves it at any depth.

The site and the OctoLab hubs share `public/icon.svg` and `public/thumb.png`. The guide paths in `.github/hugs.json` are relative to the site root.

The 2400 × 1260 social preview `public/thumb.png` is rendered from the built landing: the headline with the release pill over the scripted week, with the agent's proposal on it. Serve the site and run `node docs/scripts/social-preview.mjs http://127.0.0.1:4173/`; it uses the playwright-core of `tests/` (`npm --prefix tests ci`) or `PLAYWRIGHT_CORE`, and `CHROME` for a system Chromium. The version comes from the release pill, so build the site with the new note first.

## Keep the release accurate

The binaries are the source of truth: check examples against `remindersctl --help`, `reminders --help` and the tests. Closed issues provide context, not a substitute for checking the current code.

The documentation is prepared for v0.1.1. Publish the matching release archives before directing users to its download links. Lead installation instructions with Homebrew and keep the install script, `go install` and release archives next to it. Archive names and supported platforms must match `.goreleaser.yml`. Do not describe planned features as shipped: a command that is not in a release says so where it is documented.

Release notes describe changes to the behavior of the service, the dashboard, the CLI, MCP and the agent skills, and to the compatibility of the vault and the configuration. Keep documentation, development tools, CI/CD and repository inventory changes out of the product changelog. A release note describes its release as published, with examples that reproduce on the built binaries. Preserve historical release notes when updating the current installation instructions. How to write a note and cut a release: [AGENTS.md](../AGENTS.md#releasing).

Keep the owner's real vault out of examples: no personal notes, tokens or local paths. The landing and the guides use fictional reminders only.

## Demonstrate the shared context

On first view the landing plays a short scripted run: the playhead moves to Wednesday noon while the windows heat up, a labelled Claude Code cursor selects the flexible deadline and the proposal draws a dashed band with Thursday's count going from 3 to 2. Any interaction stops the script; **Replay** runs it again and **Reset** restores the week. **Apply to example** moves the deadline and the floating Markdown card shows the saved `due`. **Run in the example** in the agents section adds a reminder from a simulated `remindersctl` command to the same week. **Four signals** lets you drag time across one window. With reduced motion the page starts in its final pre-proposal state without animation. The landing is a deterministic simulation and needs no model connection.

In the running service, choose **Ask** on a row and use a signed-in local provider. Review the dashed band and field diff before Apply, then check the **Saved by Tact** row and saved values. To show external collaboration, leave an editor draft open, use `remindersctl update ID --description 'New saved note'` in another terminal, and observe **Updated in vault** with **Reload saved version** while the draft stays intact. Use a disposable vault for demonstrations that change notes.

## Discovery

Every public page links to its index.md and index.json. The export also writes page.schema.json, llms.txt, robots.txt, sitemap.xml and feed.xml. Keep each stop condition on one line in the quick start so the JSON list matches the guide.

Add the date of each new note to noteDates in scripts/discovery.mjs. Use the publication date of the article on the site. The tag can follow later. Use an empty directory for a custom DOCS_OUT. The builder cleans only its default dist directory.
