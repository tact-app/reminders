---
code: REM-1
id: I_kwDOWBCVZ88AAAABj1XTQg
databaseId: 6699733826
number: 49
url: https://github.com/tact-app/reminders/issues/49
title: "vault: own reminders as versioned Markdown notes"
issueType: Feature
labels: []
assignees:
  - kamilsk
milestone: "[[REM-M1]]"
parent: null
issueFields: {}
state: OPEN
stateReason: null
duplicateOf: null
createdAt: 2026-11-30T15:24:03Z
updatedAt: 2026-11-30T15:24:04Z
lastEditedAt: null
closedAt: null
---

# vault: own reminders as versioned Markdown notes

## Motivation

Create a reminder with a title and a deadline, then change the resulting note in a text editor.

## PoC

Create, edit, complete, reopen and trash a note through the local service. Preserve its stable ID, custom frontmatter and Markdown.

## Acceptance criteria

- [x] A handwritten edit appears on readback and a stale mutation leaves it intact.
- [x] Template HEAD and v1 match and the new note links to the stable version.
