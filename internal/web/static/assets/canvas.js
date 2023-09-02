import { markWarning } from "./axis.js";
const dayMs = 86400000;
const el = (tag, cls, text) => {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  if (text !== undefined) node.textContent = text;
  return node;
};
// Civil-day coordinates keep all-day windows and DST changes on the same grid.
// A pending move may extend this one shared frame, never create a second scale.
export function calendarFrame(now, zone, include = []) {
  const fmt = new Intl.DateTimeFormat("en-CA", {
    timeZone: zone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  });
  const coordinate = (value) => {
    if (typeof value === "string" && value.length === 10) return Date.parse(value + "T00:00:00Z") / dayMs;
    const p = Object.fromEntries(fmt.formatToParts(new Date(value)).map(({ type, value }) => [type, value]));
    return Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour, +p.minute, +p.second) / dayMs;
  };
  const today = Math.floor(coordinate(now));
  let start = today - 1,
    end = start + 7;
  for (const item of include) {
    if (!item) continue;
    start = Math.min(start, Math.floor(coordinate(item.start_at)));
    end = Math.max(end, Math.ceil(coordinate(item.due_at)));
  }
  // Long-running notes remain clipped; exact dates accompany every comparison.
  start = Math.max(start, today - 2);
  end = Math.min(end, start + 14);
  const days = end - start;
  const clip = (value) => Math.max(0, Math.min(100, ((value - start) / days) * 100));
  const nowAt = coordinate(now);
  return { start, end, days, today, coordinate, clip, nowAt, now: clip(nowAt), zone };
}

// Deadline pressure per day: one pip per deadline, hard filled, soft outlined.
export function calendarDays(frame, items = [], proposal) {
  const days = el("div", "canvas-days");
  days.style.setProperty("--days", frame.days);
  const moved = proposal?.changes?.find((c) => c.field === "due");
  for (let n = frame.start; n < frame.end; n++) {
    const date = new Date(n * dayMs);
    const weekday = date.getUTCDay();
    const due = items.filter((item) => !item.done && Math.floor(frame.coordinate(item.due)) === n);
    const cls =
      "canvas-day" +
      (n === frame.today ? " current" : "") +
      (due.length > 1 ? " crowded" : "") +
      (weekday === 0 || weekday === 6 ? " weekend" : "");
    const d = el("div", cls);
    d.append(
      el("span", "", n === frame.today ? "Today" : new Intl.DateTimeFormat("en-US", { weekday: "short", timeZone: "UTC" }).format(date)),
      el("b", "", date.getUTCDate()),
    );
    let after = due.length;
    if (moved?.before && Math.floor(frame.coordinate(moved.before)) === n) after--;
    if (moved?.after && Math.floor(frame.coordinate(moved.after)) === n) after++;
    if (due.length || after) {
      const pips = el("span", "pressure");
      pips.setAttribute("aria-hidden", "true");
      for (const item of due.slice(0, 4)) pips.append(el("i", item.signal === "red" ? "hot" : item.deadline === "soft" ? "soft" : ""));
      const count = el("small", "deadline-count", after === due.length ? due.length + " due" : due.length + " → " + after);
      if (after !== due.length) count.classList.add("proposed-count");
      count.title = due.map((i) => i.title + " · " + i.deadline).join("\n");
      count.setAttribute(
        "aria-label",
        due.length + " deadlines: " + due.filter((i) => i.deadline === "hard").length + " hard" + (after !== due.length ? ", " + after + " after the proposed change" : ""),
      );
      d.append(pips, count);
    }
    days.append(d);
  }
  return days;
}

export function calendarHeader(frame, items, proposal, clockText) {
  const axis = el("div", "canvas-axis");
  const label = el("div", "canvas-axis-title", "Working windows");
  const days = calendarDays(frame, items, proposal);
  if (frame.now > 0 && frame.now < 100) {
    const pill = el("span", "now-pill", clockText ? "Now " + clockText : "Now");
    pill.style.left = frame.now + "%";
    days.append(pill);
  }
  axis.append(label, days);
  return axis;
}

// Elapsed time is hatched so the remaining part of a window reads at a glance.
export function timeTrack(item, frame, proposed = false) {
  const track = el("div", "time-track");
  track.style.setProperty("--days", frame.days);
  track.setAttribute("aria-hidden", "true");
  const start = frame.coordinate(item.start_at),
    due = frame.coordinate(item.due_at);
  if (due < frame.start || start >= frame.end) {
    track.append(el("span", "outside-window", due < frame.start ? "Deadline passed" : "Beyond this range"));
  } else {
    const band = el("span", (proposed ? "ghost-band" : "time-band") + " " + item.signal + (item.deadline === "soft" ? " soft" : ""));
    const left = frame.clip(start),
      right = frame.clip(due);
    band.style.left = left + "%";
    band.style.width = Math.max(0.6, right - left) + "%";
    if (start < frame.start) band.classList.add("clipped-start");
    if (due > frame.end) band.classList.add("clipped-end");
    const from = Math.max(start, frame.start),
      to = Math.min(due, frame.end);
    if (!proposed && item.warn_at) markWarning(band, from, to, frame.coordinate(item.warn_at));
    if (!proposed && !item.done && item.signal !== "upcoming" && to > from) {
      const spent = Math.max(0, Math.min(1, (frame.nowAt - from) / (to - from)));
      if (spent > 0) {
        const elapsed = el("i", "elapsed");
        elapsed.style.width = spent * 100 + "%";
        band.append(elapsed);
      }
    }
    track.append(band);
  }
  const now = el("i", "time-now");
  now.style.left = frame.now + "%";
  track.append(now);
  return track;
}
export function comparisonTrack(item, preview, frame) {
  const track = timeTrack(item || preview, frame, !item);
  if (item && preview) {
    const ghost = timeTrack(preview, frame, true).querySelector(".ghost-band");
    if (ghost) track.append(ghost);
  }
  if (preview) track.classList.add("comparison-track");
  return track;
}
