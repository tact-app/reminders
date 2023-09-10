---
code: REM-6
id: I_kwDOWBCVZ88AAAABj3BNBQ
databaseId: 6701468933
number: 78
url: https://github.com/tact-app/reminders/issues/78
title: "service: keep the configuration and data under reminders, not tact-reminders"
issueType: Task
labels: []
assignees:
  - kamilsk
milestone: null
parent: null
issueFields: {}
state: OPEN
stateReason: null
duplicateOf: null
createdAt: 2026-11-30T16:48:54Z
updatedAt: 2026-11-30T16:48:55Z
lastEditedAt: null
closedAt: null
---

# service: keep the configuration and data under reminders, not tact-reminders

## Motivation

The product, the binaries, the Formula and the site are all called reminders, but the service keeps its files under `tact-reminders`: the configuration in `~/.config/tact-reminders/service.json`, the default vault in `~/.local/share/tact-reminders/vault`, the transfer cache in the user cache directory, and the vault lock `.tact-reminders.lock`. A person who configures the service has to know a second name. `reminders` is free in all of these places.

## PoC

```bash
$ cat ~/.config/reminders/service.json
{"vault": "/Users/.../Notes", "folder": "Reminders"}
$ brew services restart octolab/tap/reminders   # reads the file above
$ reminders                                     # without a configuration: ~/.local/share/reminders/vault
```

## Acceptance criteria

- [ ] The service reads `$XDG_CONFIG_HOME/reminders/service.json` (default `~/.config/reminders/service.json`) and uses `$XDG_DATA_HOME/reminders/vault` (default `~/.local/share/reminders/vault`) without a configuration; the old `tact-reminders` paths are not read.
- [ ] The Apple transfer cache lives under `reminders` in the user cache directory, and the vault lock is `.reminders.lock`.
- [ ] The Apple identity marker `[tact-reminders:<uuid>]` in reminder notes stays as it is: rows transferred by v0.1.0 are still recognized.
- [ ] The quick start, the Formula caveats, the skills and the release note of the patch name the new paths, and the note says how to move an existing configuration and vault.
- [ ] This Mac moves to the new paths with the release.

## Out of scope

- Keeping the old paths readable: there is no compatibility period.
- Changing the transfer marker or the note format.
