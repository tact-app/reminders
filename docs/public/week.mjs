// A fixed UTC week keeps the example the same in every reader's time zone.
export const firstDay = Date.parse("2026-05-11T00:00:00Z");
export const dayLength = 86400000;
export const records = [
  {
    id: "cover",
    title: "Choose cover stock",
    start: "2026-05-11",
    warn: "2026-05-13",
    due: "2026-05-14",
    deadline: "soft",
    description: "Pick the paper weight for the cover.",
  },
  {
    id: "proofs",
    title: "Review page proofs",
    start: "2026-05-12",
    warn: "2026-05-14",
    due: "2026-05-14",
    deadline: "hard",
    description: "Check the cover and the final spread.",
  },
  {
    id: "files",
    title: "Send print files",
    start: "2026-05-13",
    due: "2026-05-14T15:00:00Z",
    deadline: "hard",
    description: "Send the final PDF to the print shop.",
  },
  {
    id: "books",
    title: "Return library books",
    start: "2026-05-11",
    due: "2026-05-12",
    deadline: "hard",
    description: "Return the two borrowed volumes.",
  },
  {id:"workshop",title:"Prepare workshop materials",start:"2026-05-16",due:"2026-05-17",deadline:"hard",description:"Print a handout for each participant."},
];
export const labels = {
  upcoming: "Upcoming",
  green: "Open",
  amber: "Approaching",
  red: "Overdue",
  done: "Completed",
};
export function bounds(record) {
  const start = Date.parse(record.start);
  const enteredDue = Date.parse(record.due);
  const due = enteredDue + (record.due.length === 10 ? dayLength : 0);
  const warn = record.warn
    ? Date.parse(record.warn)
    : Math.max(start, Math.floor(enteredDue / dayLength) * dayLength);
  return { start, warn, due };
}
export function status(record, now) {
  const { start, warn, due } = bounds(record);
  if (now < start) return "upcoming";
  if (now >= due && record.deadline === "hard") return "red";
  return now >= warn ? "amber" : "green";
}
export function noon(day) {
  return firstDay + day * dayLength + dayLength / 2;
}
export function shortDate(input) {
  const instant = typeof input === "string" ? Date.parse(input) : input;
  const date = new Intl.DateTimeFormat("en-GB", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  }).format(instant);
  if (typeof input !== "string" || input.length === 10) return date;
  return (
    date +
    ", " +
    new Intl.DateTimeFormat("en-GB", {
      hour: "2-digit",
      minute: "2-digit",
      timeZone: "UTC",
    }).format(instant) +
    " UTC"
  );
}
export function dayName(day) {
  return new Intl.DateTimeFormat("en-US", {
    weekday: "long",
    month: "long",
    day: "numeric",
    timeZone: "UTC",
  }).format(noon(day));
}
export function nextDay(value) {
  const moved = new Date(Date.parse(value) + dayLength).toISOString();
  return value.length === 10 ? moved.slice(0, 10) : moved.replace(".000Z", "Z");
}
export function firstAnswer(record, now) {
  const { start, warn, due } = bounds(record);
  if (now < start)
    return (
      "The window opens on " +
      shortDate(record.start) +
      ". The deadline is " +
      shortDate(record.due) +
      "."
    );
  if (now >= due)
    return (
      "The window opened on " +
      shortDate(record.start) +
      ". The " +
      record.deadline +
      " deadline was " +
      shortDate(record.due) +
      "."
    );
  return (
    "You can start now. The window opened on " +
    shortDate(record.start) +
    " and the warning starts on " +
    shortDate(warn) +
    ". It’s due " +
    shortDate(record.due) +
    "."
  );
}
export function plot(record) {
  const { start, warn, due } = bounds(record);
  const axisEnd = firstDay + 7 * dayLength;
  const left = Math.max(start, firstDay);
  const right = Math.min(due, axisEnd);
  return {
    left: (100 * (left - firstDay)) / (axisEnd - firstDay),
    width: (100 * (right - left)) / (axisEnd - firstDay),
    warning: Math.max(0, Math.min(100, (100 * (warn - left)) / (right - left))),
    clipped: due > axisEnd,
  };
}
export function detail(record, now) {
  return record.deadline === "soft" && now >= bounds(record).due ? "Past due · Soft" : "";
}
export function summary(items, now) {
  const counts = { red: 0, amber: 0, green: 0, upcoming: 0 };
  for (const item of items) counts[status(item, now)]++;
  const active = items.length - counts.upcoming;
  const parts = [active + " active today"];
  for (const signal of ["red", "amber", "green"])
    if (counts[signal]) parts.push(counts[signal] + " " + labels[signal].toLowerCase());
  return parts.join(" · ");
}
export function note(record) {
  const fields = [
    "---",
    "start: " + record.start,
    ...(record.warn ? ["warn: " + record.warn] : []),
    "due: " + record.due,
    "deadline: " + record.deadline,
    "---",
    "# " + record.title,
  ];
  return fields.join("\n");
}
// Share of the visible window already behind the playhead, for the hatched part of a band.
export function spent(record, now) {
  const { start, due } = bounds(record);
  const from = Math.max(start, firstDay),
    to = Math.min(due, firstDay + 7 * dayLength);
  if (to <= from || now <= start) return 0;
  return Math.max(0, Math.min(1, (now - from) / (to - from)));
}
// Deadlines per example day, Monday 11 May first.
export function dayCounts(items) {
  return Array.from({ length: 7 }, (_, i) => items.filter((r) => r.due.startsWith("2026-05-" + String(11 + i))));
}
// Compact window label for one-line rows: "12–14 May", "13–14 May · 15:00".
export function rangeLabel(record) {
  const s = Date.parse(record.start),
    d = Date.parse(record.due);
  const part = (t, options) => new Intl.DateTimeFormat("en-GB", { timeZone: "UTC", ...options }).format(t);
  const sd = part(s, { day: "numeric" }),
    sm = part(s, { month: "short" }),
    dd = part(d, { day: "numeric" }),
    dm = part(d, { month: "short" });
  let text = sm !== dm ? sd + " " + sm + " – " + dd + " " + dm : sd === dd ? dd + " " + dm : sd + "–" + dd + " " + dm;
  if (record.due.length > 10) text += " · " + part(d, { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
  return text;
}
