---
code: REM-2
id: I_kwDOWBCVZ88AAAABj1XZGQ
databaseId: 6699735321
number: 50
url: https://github.com/tact-app/reminders/issues/50
title: "day: see open windows and defer their notifications"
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
createdAt: 2026-11-30T15:24:08Z
updatedAt: 2026-11-30T15:24:08Z
lastEditedAt: null
closedAt: null
---

# day: see open windows and defer their notifications

## Motivation

Know which opportunities can be acted on now, including a missed deadline.

## PoC

Open Today, Stack, Timeline and Gantt with overlapping, future, overdue and completed reminders. Snooze an alert past its deadline.

## Acceptance criteria

- [x] All-day dates follow local calendar days. Hard, soft and warning boundaries produce the documented signals.
- [x] The reminder remains in Today during snooze and the notification returns at its wake time.
