---
code: REM-3
id: I_kwDOWBCVZ88AAAABj1Xe-A
databaseId: 6699736824
number: 51
url: https://github.com/tact-app/reminders/issues/51
title: "agent: manage the same vault from the CLI and MCP"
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
createdAt: 2026-11-30T15:24:12Z
updatedAt: 2026-11-30T17:30:46Z
lastEditedAt: null
closedAt: 2026-11-30T17:30:46Z
---

# agent: manage the same vault from the CLI and MCP

## Motivation

Let an external agent read the same state and apply a specific change.

## PoC

Read a revision with an MCP client, update the reminder and read the result from the CLI and browser.

## Acceptance criteria

- [x] Each reminder action is available through a structured MCP tool and the CLI.
- [x] The client receives a useful error on a stale revision and the newer data survives.
- [x] From a selected reminder the person can ask a local coding agent about its working window, inspect its proposed change, and observe the saved Markdown in the same tab.
- [x] A browser or external agent can discover the tab's bounded screen context and act on the same record, with stale writes rejected.

<!-- 2026-11-30T17:30Z https://github.com/tact-app/reminders/issues/51#issuecomment-7286420720
Done in 32495df9cae166d1c4487e0913448e49ea4c611b and released in [v0.1.0](https://github.com/tact-app/reminders/releases/tag/v0.1.0).
-->
