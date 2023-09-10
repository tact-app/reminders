---
code: REM-4
id: I_kwDOWBCVZ88AAAABj1Xlhw
databaseId: 6699738503
number: 52
url: https://github.com/tact-app/reminders/issues/52
title: "transfer: migrate a selected Apple list in either direction"
issueType: Feature
labels: []
assignees:
  - kamilsk
milestone: "[[REM-M1]]"
parent: null
issueFields: {}
state: CLOSED
stateReason: COMPLETED
duplicateOf: null
createdAt: 2026-11-30T15:24:17Z
updatedAt: 2026-11-30T17:30:49Z
lastEditedAt: null
closedAt: 2026-11-30T17:30:49Z
---

# transfer: migrate a selected Apple list in either direction

## Motivation

Move useful reminders across the two systems while keeping independent items distinct.

## PoC

Preview and apply a list transfer, repeat it, then transfer in the other direction.

## Acceptance criteria

- [x] The embedded identity takes precedence over the derived Apple ID; retries do not duplicate rows. Conflicting records and unsupported rows are reported.
- [x] Dates without times, instants, notes and completion survive supported round trips.

<!-- 2026-11-30T17:30Z https://github.com/tact-app/reminders/issues/52#issuecomment-7286422405
Done in 623fa73ff5973489ae959517b8571505b53c4216 and released in [v0.1.0](https://github.com/tact-app/reminders/releases/tag/v0.1.0).
-->
