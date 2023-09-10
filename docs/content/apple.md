---
title: Apple migration
description: Preview and apply a bounded exchange between an Apple Reminders list and a Tact vault.
---

# Apple migration

Choose one existing Apple Reminders list with a unique name across your accounts. Import reads that list. Export reads the entire vault stack, including completed reminders, into that list. The shared fields are title, plain-text notes, due date and completion. Try a dedicated list first so the plan is easy to inspect.

## Preview, then apply

Start the Tact service. Use `sync import` to bring reminders into the vault, or `sync export` to take Tact reminders to Apple. Without `--apply` the CLI prints its plan. Review conflicts and skipped records before applying that direction.

```sh
remindersctl sync import --list 'Tact transfer'
remindersctl sync import --list 'Tact transfer' --apply
remindersctl sync export --list 'Tact transfer'
remindersctl sync export --list 'Tact transfer' --apply
```

macOS may ask for permission to automate Reminders. Stable identifiers connect the same record on later runs. Keep the identifier that Tact appends to the notes of reminders it exports. A repeated preview lets you check which records already match and which have diverged. Applying a plan creates missing records. A conflict or a vault diagnostic stops the batch before writing.

## Exchange a file

Use `--file` in place of `--list` for a JSON exchange on macOS or Linux. Start with an export to see the supported file shape. Keep the file alongside your backup if you need a repeatable snapshot.

```sh
remindersctl sync export --file transfer.json
remindersctl sync export --file transfer.json --apply
remindersctl sync import --file transfer.json
```

## Transfer limits

Apple reminders need a due date for import. A Tact working-window start, warning point, traffic signal, snooze and hard or soft deadline belong to the Tact note. Apple-specific details such as shared assignments, location triggers, subtasks and attachments remain in Apple. The transfer leaves unrelated records in place. A conflict identifies differing data for the same record so you can resolve it before retrying.
