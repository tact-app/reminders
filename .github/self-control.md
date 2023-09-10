# Release checks that need a device or a published tag

- [ ] On a Mac with a disposable Apple Reminders list, complete the native round trip in [the sync skill](../skills/sync/SKILL.md#native-acceptance-on-a-mac). Check an all-day date, an exact midnight, completion, the identity marker and an unchanged repeat. Keep any unexpected conversion visible in the transfer report. Resolve it before using the bridge on a personal list.
- [ ] With the local hub open in the owner's browser, grant notifications and check that one amber alert appears, snooze it and check that it returns once after waking. The active row should remain visible throughout.
- [ ] Before the first signed tag, confirm GitHub Pages and the four catalog grants, then run the distribution doctor. After publication, install both commands and the two catalog skills, open the configured vault with the installed service and compare the visible revision to the CLI. [Distribution procedure](workflows/README.md)
