---
code: REM-9
id: I_kwDOWBCVZ88AAAABtksBVw
databaseId: 7353336151
number: 90
url: https://github.com/tact-app/reminders/issues/90
title: "skills: ship cli and sync in the reminders plugin"
issueType: Task
labels: []
assignees:
  - kamilsk
milestone: null
parent: null
issueFields: {}
state: CLOSED
stateReason: COMPLETED
duplicateOf: null
createdAt: 2026-12-29T07:54:55Z
updatedAt: 2026-12-29T10:35:59Z
lastEditedAt: 2026-12-29T10:33:02Z
closedAt: 2026-12-29T10:35:59Z
---

# skills: ship cli and sync in the reminders plugin

## Goal

Keep the reminders plugin and its release tags stable while renaming the primary skill to cli. Let agents load the shared maintainer release procedure on demand.

## Acceptance criteria

- [x] The client and archives ship cli and sync in that order. The tool and plugin remain reminders.
- [x] Check, link and publish use the same ordered list with remindersctl and MCP support.
- [x] Document the rename, preserve existing installations and warn about old standalone copies. Protect another tool’s cli.
- [x] Cover both agent integrations and catalog comparison. Keep published versions intact.
- [x] AGENTS.md fits the project budget and directs releases to maintainer:release.

## Out of scope

Publishing a release and editing existing installations.
