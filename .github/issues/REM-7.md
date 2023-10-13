---
code: REM-7
id: I_kwDOWBCVZ88AAAABtkXnQg
databaseId: 7353001794
number: 89
url: https://github.com/tact-app/reminders/issues/89
title: "templates: give the installed template and its version their own identity"
issueType: Bug
labels: []
assignees:
  - kamilsk
milestone: null
parent: null
issueFields: {}
state: OPEN
stateReason: null
duplicateOf: null
createdAt: 2026-12-29T07:36:03Z
updatedAt: 2026-12-29T07:36:03Z
lastEditedAt: null
closedAt: null
---

# templates: give the installed template and its version their own identity

## Problem

The service installs one embedded note template twice: as the active template that new reminder notes are created from and as its fixed version `Reminder v1`. Both files get the same bytes with an empty `uid`, so neither has an identity of its own, and a vault whose every note must carry a unique `uid` reports both as broken. The vault cannot fix this on its side: at every start the service compares both files with the embedded template byte for byte and refuses to run when they differ.

## PoC

```bash
$ reminders                       # installs the two template files with an empty uid
# give each file its own uid in the vault, then:
$ reminders
template differs at …/Reminder v1.md; review your existing version
```

## Expected behavior

Each installed file gets its own `uid` when the service creates it, and the check at start compares the template without its `uid`, so a vault may keep the identities it gave the files.

## Acceptance criteria

- [ ] A fresh install writes the active template and `Reminder v1` with two different non-empty `uid` values; the rest of each file equals the embedded template.
- [ ] The start check ignores the `uid` value: files that differ from the embedded template only in `uid` pass, any other difference still stops the service with the same message.
- [ ] Notes created from the template still get their own `uid`, never the template's.
- [ ] Tests cover a fresh install, a vault with its own `uid` values and a template changed beyond `uid`.

## Out of scope

- Changing the template's fields or the note format.
- Migrating the version number: the template stays `Reminder v1`.
