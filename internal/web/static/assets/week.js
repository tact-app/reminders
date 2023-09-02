import { markWarning } from "./axis.js";
// Convert instants to positions on a calendar-day ruler in the service zone.
// Each date gets one column, even when its local day contains 23 or 25 hours.
const dayMs = 86400000;
export function weekOverview(
  items,
  now,
  zone,
  open,
  labelDate,
  signalLabel,
  selectedID,
) {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: zone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  });
  function coordinate(instant) {
    const p = Object.fromEntries(
      parts
        .formatToParts(new Date(instant))
        .map(({ type, value }) => [type, value]),
    );
    return (
      Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour, +p.minute, +p.second) /
      dayMs
    );
  }
  function el(tag, cls, value) {
    const out = document.createElement(tag);
    if (cls) out.className = cls;
    if (value !== undefined) out.textContent = value;
    return out;
  }
  const today = Math.floor(coordinate(now)),
    start = today - 2,
    end = start + 7;
  const dayLabel = new Intl.DateTimeFormat(undefined, {
    timeZone: "UTC",
    month: "short",
    day: "numeric",
  });
  const weekday = new Intl.DateTimeFormat(undefined, {
    timeZone: "UTC",
    weekday: "short",
  });
  const date = (n) => new Date(n * dayMs);
  const header = el("div", "week-head");
  const title = el("div");
  title.append(
    el("h2", "", "Week in view"),
    el(
      "span",
      "week-range",
      dayLabel.format(date(start)) + " – " + dayLabel.format(date(end - 1)),
    ),
  );
  const link = el("a", "", "Open Gantt →");
  link.href = "#gantt";
  header.append(title, link);
  const chart = el("div", "week-chart");
  const axis = el("div", "week-axis");
  axis.append(el("span", "week-axis-label", "Working window"));
  const days = el("div", "week-days");
  for (let n = start; n < end; n++) {
    const day = el("div", n === today ? "week-day current" : "week-day");
    day.append(
      el("span", "week-name", n === today ? "Today" : weekday.format(date(n))),
      el("b", "", date(n).getUTCDate()),
    );
    days.append(day);
  }
  axis.append(days);
  chart.append(axis);
  const intersecting = items.filter(
    (item) =>
      !item.done &&
      coordinate(item.start_at) < end &&
      coordinate(item.due_at) >= start,
  );
  const clip = (v) => Math.max(0, Math.min(100, ((v - start) * 100) / 7));
  const records = intersecting.slice(0, 3);
  const selected = intersecting.find((i) => i.id === selectedID);
  const pinned = selected && !records.includes(selected);
  if (pinned) records[records.length - 1] = selected;
  for (const item of records) {
    const row = el("button", "week-row");
    row.type = "button";
    row.dataset.focus = "week:" + item.id;
    row.dataset.record = item.id;
    const label = el("span", "week-label", item.title);
    label.title = item.title;
    label.append(
      el(
        "small",
        "week-signal " + item.signal,
        signalLabel(item).split(" · ")[0],
      ),
    );
    const track = el("span", "week-track");
    track.setAttribute("aria-hidden", "true");
    const a = coordinate(item.start_at),
      b = coordinate(item.due_at);
    const bar = el(
      "i",
      "week-bar " +
        item.signal +
        (b > end ? " clipped-end" : "") +
        (a < start ? " clipped-start" : ""),
    );
    bar.style.left = "min(calc(100% - 4px)," + clip(a) + "%)";
    bar.style.width = clip(b) - clip(a) + "%";
    if (item.warn_at)
      markWarning(
        bar,
        Math.max(a, start),
        Math.min(b, end),
        coordinate(item.warn_at),
      );
    track.append(bar);
    row.append(label, track);
    const details =
      item.title +
      " · " +
      signalLabel(item) +
      " · " +
      labelDate(item.start) +
      " – " +
      labelDate(item.due);
    row.title = details;
    row.setAttribute("aria-label", details);
    row.addEventListener("click", () => open(item, row));
    chart.append(row);
  }
  if (!intersecting.length)
    chart.append(
      el("p", "week-none", "No working windows intersect these dates."),
    );
  const foot = el("div", "week-foot");
  foot.append(
    el(
      "span",
      "",
      intersecting.length > 3
        ? (pinned ? "Selected window and 2 earliest of " : "Earliest 3 of ") +
            intersecting.length +
            " windows this week"
        : intersecting.length +
            " working window" +
            (intersecting.length === 1 ? "" : "s") +
            " this week",
    ),
  );
  return { nodes: [header, chart, foot], records };
}
