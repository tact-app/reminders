---
name: Tact Reminders
version: v1
description: See every deadline coming. Reminders as working windows that heat up toward their deadline, shared with your AI agents.
themes:
  dark:
    bg: "#07080B"
    panel: "#0D0E12"
    surface: "#121419"
    ink: "#F1F3F6"
    muted: "#8F95A2"
    primary: "#F4F5F7"
    agent: "#8F7DFF"
    agent-ink: "#B4A9FF"
    open: "#2ED3A0"
    warn: "#FFB224"
    overdue: "#FF4F62"
    upcoming: "#7C8597"
    now: "#FFFFFF"
  light:
    bg: "#F3F3F5"
    panel: "#FFFFFF"
    surface: "#FAFAFB"
    ink: "#0D0F14"
    muted: "#5D6370"
    primary: "#0D0F14"
    agent: "#6A55F6"
    agent-ink: "#4F38E4"
    open: "#12B886"
    open-ink: "#0A7A59"
    warn: "#F59F00"
    warn-ink: "#955500"
    overdue: "#F03E52"
    overdue-ink: "#C1233A"
    upcoming: "#8A93A5"
    now: "#0D0F14"
typography:
  sans: Geist (variable, local)
  mono: Geist Mono (local) for clocks, axis labels, counts, code and keyboard hints
  display: {size: "clamp(46px, 7.2vw, 100px)", weight: 640, tracking: "-0.055em", leading: 0.96}
  section: {size: "clamp(36px, 5.2vw, 64px)", weight: 640, tracking: "-0.045em"}
  workspace-title: {size: 22px, weight: 620, tracking: "-0.03em"}
  row: {size: 14.5px, weight: 540}
  meta: {size: 12.5px, weight: 400}
components:
  ribbon: {height: "20px app, 26px landing, 36px anatomy", radius: 6px, cap: "3px, solid hard / striped soft", elapsed: "diagonal hatch"}
  ghost: {border: "1.5px dashed agent", fill: "agent wash with moving shimmer"}
  playhead: {width: 2px, color: now, label: "mono pill 'Now 16:18'"}
---

# Tact Reminders design

## Promise and owner brief

**See every deadline coming.** A reminder is a working window, not a ping: it is visible from the day work can start, warms up at its warning, and ends at a deadline cap. The person and their agents read the same window, the same urgency and the same Markdown note, so nothing slips.

The owner accepted the concept and rejected two visual iterations: the first was untidy with poorly thought-out scenarios, the second was clean but modest and produced no “wow”, and neither felt agent-native. References in priority order: Cal.com (bold type, playful inline product details, generous staging), Linear (technological dark surfaces, density control, keyboard), Agent-Native (shared screen, typed actions, observable agent work). This version answers with a distinctive, technological visual language built from the product's own subject: **time that heats up**.

## Signature: heat, playhead, presence

Three ideas carry the identity everywhere, from the landing chip to the dashboard row:

1. **Heat ribbons.** A working window is a ribbon. Its open part is mint, its warning part amber, its deadline a bright cap; a passed hard deadline turns the whole ribbon red with a slow ember glow on the cap. A soft deadline has a striped cap. The part of the window already behind “now” is hatched, so the remaining time reads at a glance.
2. **The playhead.** “Now” is a single white (light theme: ink) line with a mono label, like a sequencer's playhead. On the dashboard it runs through every row of the week; on the landing it sweeps the week on load.
3. **Agent presence.** Violet belongs only to agents: the Ask Tact dock, the shared-context card, the selected row's edge, proposals (dashed shimmering ghost ribbons) and the Saved-by-Tact receipt. Violet never means a successful connection until a turn proves it.

Semantic green, amber, red and slate belong only to reminder states and always come with a word (Open, Approaching, Overdue, Upcoming, Completed, “Past due · Soft”).

## Themes and type

The public site is dark only: deep near-black with violet and amber glows behind the product stage, a faint grid that fades out, and white display type with a subtle vertical gradient. The dashboard follows the system theme and offers System / Light / Dark in the rail and the command palette; both themes share every component, and signal text uses the *-ink tokens that meet WCAG AA on panel and surface. Ribbons glow only in the dark theme.

Geist and Geist Mono are local. Mono is reserved for time, counts, axis labels, commands and keyboard hints; prose and row titles stay in Geist. Display headlines are large and tightly tracked; Cyrillic row text keeps normal tracking. Numbers use tabular figures.

## The landing

Order and intent:

1. **Hero.** Release pill, then the headline “See every deadline [heat chip] coming.” The inline chip is a tiny animated ribbon whose playhead heats it to a red cap (Cal.com's inline-widget idea applied to our subject). One-sentence promise, **Start locally** and **Watch the week**, and a Cal-style agent hint: `remindersctl mcp` with Copy.
2. **The live week.** A browser window at `reminders.localhost:17843` holds an interactive week (11–17 May 2026, UTC) and a scripted Ask Tact panel. On first view (motion allowed) the playhead sweeps Monday → Wednesday noon while ribbons heat; a labelled “Claude Code” cursor selects the soft deadline; the reply appears; the proposal draws a dashed ghost ribbon and Thursday's pressure turns **3 → 2**. Apply solidifies the move and the floating **Choose cover stock.md** card flashes `due: 2026-05-15`. Every interaction cancels the script; Replay and Reset restore it. With reduced motion the stage starts in its final pre-proposal state. A range input (“Drag through the week”) is the accessible time control.
3. **Works with** strip: Claude Code, Codex, Obsidian, MCP, Apple Reminders migration, remindersctl. Facts only; no logos, counts or testimonials.
4. **A notification is a moment. A deadline is a window.** Two looping mini-weeks: a due-date ping that is swiped away versus a Tact window that stays visible while its notice is snoozed.
5. **Four signals. Zero guesswork.** A large interactive anatomy: drag time across one Monday–Thursday window, toggle hard/soft, read the state word change (Upcoming → Open → Approaching → Overdue or Past due · Soft).
6. **Your agents see what you see. Nothing changes until you say so.** A bento of real mechanisms: the shared screen JSON, the review lifecycle (Ask → Proposal → Apply → Read back), an external-agent terminal that adds a reminder to the live week above, the typed MCP tool names and Markdown as the database.
7. **Make room for what matters.** Build-and-run commands with Copy, then a six-guide grid.

Landing scripts are explicit simulations (“Interactive example”, “Claude Code · scripted”, “local simulation”). The example week follows the service's time semantics; `go test ./docs/scripts` compares every boundary with the domain.

## The dashboard

Shell: a 236px rail on the page background, the main panel inset with a 14px radius, and a 380px agent dock from 1280px. Below 1024px the rail becomes a top bar (brand, attention pill, palette), views become tabs, and **Ask Tact** becomes a floating violet button.

- **Rail:** wordmark, **Search or ask ⌘K**, four views with live counts (Today shows the urgent count in red or amber), the whole-vault attention card on every route, the Ask Tact card stating which local agents are installed, theme switch, Shortcuts, and a quiet “Local vault · one shared context”.
- **Top bar:** view title, date, live clock and service zone; a notifications bell that opens a panel with Snooze; **New reminder**.
- **Today briefing (the morning scan):** a headline “2 need attention” with the count in its signal color, four jump tiles (Overdue, Approaching, Open, Starting) and the **next hard deadline** card with a mono countdown (“7h 41m left · due today”) and Ask about it. Identify urgency, the next deadline and the next action within five seconds without opening chat.
- **This week canvas:** one shared calendar for all groups. The sticky header shows days, today as an inverted date, per-day deadline pressure pips (hard filled, soft outlined, red when overdue) and “3 due” counts; crowded days get an amber wash; a pending move previews “3 → 2” in violet. One continuous playhead and day grid run behind every row. Rows: completion circle, title with signal word and short due text, ribbon on the shared axis, Ask. The selected row gets the violet wash and edge. A proposal adds a dashed ghost ribbon under the saved one and a decision strip with Apply / Dismiss beneath the row. At canvas widths below 940px the title column narrows and Ask becomes an icon button; below 640px each ribbon moves under its title with its own day grid and playhead.
- **Stack:** search, All / Active / Completed segments, result count, and rows with a window meter (“3d 7h left”, “Overdue by 16h”, “Opens in 1d 7h”) including the warning tick.
- **Timeline:** a vertical spine with dated groups, Start (open ring), Warning (amber ring) and Due (filled with the signal color) nodes, mono kinds, and a “Today · 16:18” marker.
- **Gantt:** All windows / Next 14 days / Next 30 days segments, the same heat ribbons, Now pill, sticky labels and a labelled horizontal scroller on phones.
- **Editor:** a sheet with a large borderless title, description, a Start / Warn from / Due grid, a live window preview that draws the ribbon against now and names the resulting signal, and Hard / Soft segments. Existing reminders add Complete, Snooze, Ask Tact about this and Delete with confirmation. Snooze offers quick choices (1 hour, this evening, tomorrow 9:00, Monday 9:00).
- **Command palette (⌘K / Ctrl+K):** navigation, new reminder, theme, sharing, fuzzy reminder search, and **Ask “…”** which sends the question with this view. Single-key shortcuts (N, A, 1–4, J/K, E, Esc, ?) work outside text fields and can be turned off in Shortcuts.

## Agent-native means observable shared work

Tact adapts the Agent-Native four areas (UI, actions, instructions, state) to a local Go/Markdown service; it does not claim to run the BuilderIO framework. Browser, CLI and MCP use the same domain service; there is no separate agent store.

The dock must answer **What can I ask? What is shared? What will change? Did it save?**

- **Shared:** a violet context card with a live dot, the view and visible count, chips (view, visible, selected note, whole-vault urgency, zone and time) and **Inspect what the agent reads**, which shows the server-resolved screen snapshot as JSON. The composer repeats the exact disclosure before Send.
- **Ask:** provider pill (Claude Code / Codex; “unavailable” when not installed), suggestions that adapt to the selection, ⌘↵ to send, Stop while a turn runs (the orb breathes). No invented chain-of-thought.
- **Change:** proposals are server-owned, bound to payload, tab, revision and expiry. The card shows old → new values as del/ins, the resulting signal and default warning, the expiry and “Nothing is written until you apply.” Apply and Dismiss in the dock, the phone footer and the canvas strip call one decision function.
- **Saved:** the receipt reads the note back (“Saved … · read back from vault”) and the row shows **Saved by Tact**. On conflict the newer file wins, the question returns to the composer and **Read current view** reloads.

The context is the tab's view, filters, Gantt range, service clock and zone, up to 24 visible summaries in order, the selected reminder with revision and bounded description, and a whole-vault digest (counts, nearest hard deadline, up to eight urgent records). Selection and route survive refresh; tabs do not share selection; changing scope retires a proposal; conversation is page-session state. External agents use `remindersctl --json screen TAB`, MCP `get_screen(tab)` or the in-page WebMCP tool; CLI/MCP calls are caller-authorized, the dock uses proposal review. Native providers run without ambient file, shell or network tools.

## Shared updates

The visible tab polls every two seconds and refreshes after its own writes; hidden tabs refresh on focus. Focus, unsent questions and editor drafts survive refreshes. External changes mark rows **Updated in vault**, **Added in vault** or announce removals; the tab's own revisions are excluded. A stale editor keeps its text and offers **Reload saved version**. Sync failures show Retry, never a false zero.

## Time is a product contract

| Domain state | Label | Meaning |
| --- | --- | --- |
| upcoming | Upcoming | Window has not opened |
| green | Open | Work can begin |
| amber | Approaching | Warning has started; soft deadlines remain here after due |
| red | Overdue | A hard deadline has passed |
| done | Completed | Completed, with a check |

The default warning starts at local midnight of the due day, clamped to start. All-day due includes the whole named day. Exact instants keep offset and precision. Snooze quiets notifications, not the window. Calendar columns are civil days in the service zone, so DST days keep one column.

## Acceptance scenarios

1. **Morning scan** (1440 and 390px, six-record vault): urgency, nearest hard deadline and next action within five seconds.
2. **Thursday collision:** Ask on the soft task, compare the ghost ribbon with the two fixed deadlines and the day pressure, Apply or Dismiss within three actions; no invented effort or free slots.
3. **Capture from text:** the agent proposes a create with explicit dates; Apply; the same Markdown appears through CLI and UI; missing dates get a clarifying answer.
4. **External-agent write:** a CLI/MCP write shows its ribbon and an Updated/Added label within three seconds without reload and without discarding a focused draft.
5. **Concurrent edit:** a stale proposal is refused, the newer file stays, the question is preserved; cancel, expiry and unavailable provider are distinct.

## Quality bar

Inspect 320, 390, 768, 1024 and 1440px in both dashboard themes and the dark site. No sideways page scroll; charts scroll inside labelled regions. Phone targets are at least 44px. Focus rings are 2px violet with offset; dialogs return focus. Reduced motion removes the intro, sweeps, shimmer and ember. Real interactive data is the only artwork: no stock imagery, fake logos, counts or testimonials. The site's Fable 5.2 review and the owner's judgement are the acceptance gates; tests (`make verify`, `node tests/browser.mjs`) protect behaviour, not taste.
