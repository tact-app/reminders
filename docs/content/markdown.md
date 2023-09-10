---
title: Markdown and Obsidian
description: Understand Tact's note properties, stable identifiers and versioned Obsidian templates.
---

# Markdown and Obsidian

Each reminder is a Markdown file in the selected reminder folder. Open it in Obsidian to change the H1 title, write its description and adjust the dates in its frontmatter. The next read by the service picks up the saved file.

## The note

A new reminder has a UUID in `uid` and the tag `type/reminder`. Keep the UUID stable when renaming the file or its title. Here is a reminder with a date-only deadline.

```markdown
---
uid: 23dfec21-624c-4de9-9237-8827f0d5971e
aliases: []
tags: [type/reminder]
related to:
remind me:
start: 2026-05-12
warn: 2026-05-14
due: 2026-05-15
deadline: hard
completed at:
snoozed until:
---
# Review page proofs

Check the cover and the final spread.

[^template]: [[Reminder v1]]
```

The optional warning falls between start and due. Change `deadline` to `soft` for an open reminder that stays amber after its due date. The service sets `completed at` and `snoozed until` when you use the matching actions.

## The template

Start the service with `--init-templates` to add the packaged template to this vault. The current Obsidian template is under `4. Resources/Assets/Templates/Tact/Executing/`. Its stable version lives under `4. Resources/Assets/System/Templates/Tact/Executing/`. The current template matches its versioned copy and the note links to that version with a footnote. When using the native Obsidian Templates command to create a reminder by hand, fill the empty `uid` with a fresh UUID. Creating it through the dashboard or CLI generates that value for you.

## Concurrent changes

Tact checks the hash of the saved file again immediately before replacing it atomically. Another editor saving in the final interval between that check and replacement acts independently. Unknown YAML values and comments are retained, and rewriting frontmatter can normalize its formatting. If the note changed while a dashboard editor was open, the editor reports a conflict. Copy any unsaved text you want to keep, then choose **Reload saved version** and apply it to the current note.

A duplicate UUID or an invalid reminder appears in **Vault issues**. Open the named file in your vault to resolve the problem. Deleting a reminder moves the note into the vault’s trash.
