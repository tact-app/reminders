---
title: Windows and signals
description: Read Today, Stack, Timeline and Gantt, then choose when a notice should return.
---

# Windows and signals

A working window has a start and a due date. You can add a warning point and choose a hard or soft deadline. Start, warning and due accept a calendar date or an RFC 3339 timestamp with a UTC offset.

## Read the day

- **Today** opens with a brief: how many reminders need attention across the vault, a tile for each signal and the next hard deadline with the time left. Below it, **This week** draws every active window, and every window that starts this week, on one shared calendar. Rows are grouped under Overdue, Approaching, Open and Starts this week. Ask Tact receives the same rows in the same order. An unfinished reminder stays here after its due date.
- **Stack** includes future, active and completed reminders. Search by title or choose **All**, **Active** or **Completed**. A meter on each row shows how much of the window has passed and how much time is left. Select a title to edit it. Complete it or reopen it from the same row.
- **Timeline** puts starts, warnings and deadlines in date order. Select an event to open the corresponding reminder.
- **Gantt** lays windows on one time axis. Each bar runs from its start to its due boundary. The vertical line marks now. Choose **Next 14 days** or **Next 30 days** to focus on windows that intersect that interval. **All windows** includes past-due work.

## Follow a signal

A future window is **Upcoming**. At its start it becomes **Open** (green). At the warning point it becomes **Approaching** (amber). An open hard deadline becomes **Overdue** (red) when the due boundary arrives. A soft deadline stays amber until completion and shows **Past due · Soft** after its due boundary.

With a date-only due value, you have the whole local day. A timed deadline falls at its specified instant. If you leave the warning empty, amber begins on the due day, once the window is open. If you create a reminder without a start, Tact uses today or the due day when the deadline is already in the past.

## Read the window

The leading edge marks when you can start. The green part is time to act; the amber part begins at the explicit warning point or at the start of the due day. The end cap marks when the deadline arrives: a solid cap is a hard deadline, a striped cap a soft one. The hatched part of a window is time that has already passed, and the white line is now. A date-only deadline includes the entire entered day. Its end cap falls at the following local midnight. A timed deadline keeps its exact time.

Above the week, small marks under each date count its deadlines: a filled mark for a hard deadline, an outlined mark for a soft one and a red mark for one that has passed. A day with more than one deadline is highlighted, so a crowded Thursday is visible before you ask about it.

Open a reminder to read its dates. Choose **Ask Tact about this** in the editor to discuss that reminder. The panel identifies the selected record and the current range before you send a question. Try the [agent guide](agents.md) to review and apply a proposed deadline.

## Quiet a notice

Open the bell next to **New reminder**. Amber and red reminders surface here. Choose **Snooze…**, pick a quick choice such as **Tomorrow 9:00** or enter a return time. The reminder stays in Today, and its deadline keeps its original value. A hard deadline can turn red while its notice is snoozed.

You can change or clear a snooze from the reminder editor. Changing the due date, completing or reopening the reminder clears its snooze. Optional browser notices require permission and an open dashboard. Refresh the page or return to its tab after editing in Obsidian. An open dashboard also checks for changes automatically.
