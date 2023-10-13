---
code: REM-8
id: I_kwDOWBCVZ88AAAABmgfdRg
databaseId: 6879173958
number: 82
url: https://github.com/tact-app/reminders/issues/82
title: "notes: keep dates and instants in separate properties and let the vault own the template"
issueType: Feature
labels: []
assignees:
  - kamilsk
milestone: null
parent: null
issueFields: {}
state: OPEN
stateReason: null
duplicateOf: null
createdAt: 2026-12-08T19:21:57Z
updatedAt: 2026-12-08T19:21:58Z
lastEditedAt: null
closedAt: null
---

# notes: keep dates and instants in separate properties and let the vault own the template

## Motivation

A reminder note mixes two kinds of value in one property, and the vault cannot read them as one type. `start`, `due` and `warn` hold either a day (`2026-12-07`) or an instant (`2027-03-09T10:59:00+03:00`), `snoozed until` always holds an instant, and the service writes every value as a quoted YAML string. Obsidian then sees text, not a date: its property view, Bases and the Tasks plugin cannot sort, filter or compare reminders with the vault's other dated notes, and a database view has to parse strings and guess which form it got.

The vault the service writes into keeps one rule for dated properties: a property named with the suffix `at` (`created at`, `completed at`) holds a date and time, every other dated property (`start`, `due`, `since`, `until`, `end`) holds only a day, and `start` and `due` mean what they mean in the Obsidian Tasks plugin. Values are plain YAML dates and timestamps, never quoted strings. A reminder note breaks this rule in four properties, so the vault leaves its reminders out of the migration that brings its other notes to it.

The template is the other half. The service embeds one template, installs it twice (the active template and its fixed version `Reminder v1`), refuses to start when either file differs from the embedded bytes and writes the footnote `[[Reminder v1]]` into every note. The vault cannot correct a field in its own template, cannot cut a next version, and cannot migrate its notes to it: any change to the files stops the service, and a new property in the template is invisible to the code.

## PoC

```yaml
# a reminder with a deadline at an hour after the change; the names are illustrative
start: 2026-11-30
due: 2027-03-09
due at: 2027-03-09T10:59:00+03:00
warn: 2027-03-02
deadline: hard
completed at:
```

```bash
$ grep -E '^(start|due|warn)[a-z ]*: "' Reminders/*.md   # no quoted dates
$ reminders                                               # starts with the template the vault edited
```

## Acceptance criteria

- [ ] A property without the `at` suffix holds only a day; an instant lives only in a property with the `at` suffix. The names of the instant properties (a deadline at an hour, a later start, a warning at an hour, the end of a snooze) are chosen and documented in the note format.
- [ ] The service writes dates and instants as plain YAML values: no quoted dates in notes or in the template.
- [ ] `completed at` and other instants are written to the second, with the offset.
- [ ] `start` and `due` keep the meaning of the Obsidian Tasks plugin, so a reminder and a task can be read together by day.
- [ ] Notes written by v0.1.0 are read and migrated to the new form by a documented step; the result is checked on a vault that holds both forms.
- [ ] The vault owns the template: a change to the installed template or its fixed version does not stop the service, a next fixed version can be cut by the vault, and new notes reference the version the vault names. Each installed file has its own `uid`.
- [ ] The MCP schema, `remindersctl`, the Apple transfer and the skills describe the same properties.

## Out of scope

- Changing what a reminder means: the window, the signals and the deadline kinds stay.
- Migrating the vault's other dated notes: the vault does that on its side.
