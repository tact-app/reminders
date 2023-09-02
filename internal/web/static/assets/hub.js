import { formatMoment } from "./dates.js";
import { timeTicks, markWarning } from "./axis.js";
import { initAgent } from "./agent.js";
import { calendarFrame, calendarHeader, comparisonTrack, timeTrack } from "./canvas.js";
import { initPalette, icon } from "./palette.js";

const $ = (selector) => document.querySelector(selector);
const views = {
  today: ["Today", "Every open window this week, hottest first."],
  stack: ["Stack", "Every reminder in your vault, including completed ones."],
  timeline: ["Timeline", "Starts, warnings and deadlines in date order."],
  gantt: ["Gantt", "Compare the span of each working window."],
};
const signals = {
  upcoming: "Upcoming",
  green: "Open",
  amber: "Approaching",
  red: "Overdue",
  done: "Completed",
};
const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const service = { now: new Date(), zone: browserZone, items: [] };
let view = "today";
let sequence = 0;
let boardKey;
let noticeKey;
let briefKey;
let editing = null;
let editorDirty = false;
let quieting = null;
const dialogOrigins = new Map();
let writing = false;
let ganttRange = "all";
let selectedID = new URL(location.href).searchParams.get("reminder") || "";
let boardReady = false;
let vaultItems = [];
let agent;
let searchQuery = "",
  statusFilter = "all",
  plan = null;
let previousVault = null,
  autoPresented = false;
let attention = { red: 0, amber: 0, next: null };
let singleKeys = true;
const ownRevisions = new Map(),
  vaultChanges = new Map(),
  ownRemovals = new Set();

function selectID(id) {
  selectedID = id || "";
  const address = new URL(location.href);
  if (selectedID) address.searchParams.set("reminder", selectedID);
  else address.searchParams.delete("reminder");
  history.replaceState(null, "", address);
  render();
  for (const row of document.querySelectorAll("[data-record]")) markSelection(row);
  agent?.changed();
}
function visibleItems() {
  if (view === "stack")
    return service.items.filter(
      (i) =>
        (statusFilter !== "done" || i.done) &&
        (statusFilter !== "active" || !i.done) &&
        i.title.toLocaleLowerCase().includes(searchQuery.toLocaleLowerCase()),
    );
  if (view === "gantt" && ganttRange !== "all") {
    const now = +service.now,
      end = now + Number(ganttRange) * 86400000;
    return service.items.filter((i) => Date.parse(i.start_at) <= end && Date.parse(i.due_at) >= now);
  }
  if (view === "today") {
    const rank = { red: 0, amber: 1, green: 2, upcoming: 3 };
    return service.items.toSorted((a, b) => rank[a.signal] - rank[b.signal] || Date.parse(a.due_at) - Date.parse(b.due_at));
  }
  return service.items;
}
function screenContext() {
  if (!boardReady) return null;
  const items = visibleItems();
  return {
    view,
    query: view === "stack" ? searchQuery : "",
    status: view === "stack" ? statusFilter : "all",
    range: view === "gantt" ? ganttRange : "all",
    selected_id: selectedID,
    visible_ids: items.slice(0, 256).map((i) => i.id),
    visible_count: items.length,
    overview_ids: [],
  };
}
function scopeItems() {
  const rows = visibleItems();
  const selected = vaultItems.find((i) => i.id === selectedID);
  return selected && !rows.some((i) => i.id === selected.id) ? [selected, ...rows] : rows;
}
function markSelection(btn) {
  const current = Boolean(selectedID) && btn.dataset.record === selectedID;
  btn.classList.toggle("selected", current);
  btn.closest(".row")?.classList.toggle("selected", current);
  if (current) btn.setAttribute("aria-current", "true");
  else btn.removeAttribute("aria-current");
}
function recordButton(btn, item) {
  btn.dataset.record = item.id;
  markSelection(btn);
  return btn;
}
let toastTimer;
let nativeEnabled = false;
let sent = new Map();
try {
  nativeEnabled = localStorage.getItem("tact-notices") === "on";
  sent = new Map(JSON.parse(localStorage.getItem("tact-delivered") || "[]"));
  singleKeys = localStorage.getItem("tact-single-keys") !== "off";
} catch {
  /* Browser storage may be unavailable. */
}

function node(tag, cls, content) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (content !== undefined) el.textContent = content;
  return el;
}
function action(label, cls, listener, key) {
  const el = node("button", cls, label);
  el.type = "button";
  if (key) el.dataset.focus = key;
  el.addEventListener("click", listener);
  return el;
}
function toast(message, extra) {
  const box = $("#feedback");
  box.replaceChildren(node("span", "", message), ...(extra ? [extra] : []));
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => box.replaceChildren(), extra ? 10000 : 4200);
}
function localParts(date) {
  const pad = (n) => String(n).padStart(2, "0");
  return {
    date: date.getFullYear() + "-" + pad(date.getMonth() + 1) + "-" + pad(date.getDate()),
    time: pad(date.getHours()) + ":" + pad(date.getMinutes()),
  };
}
function display(value, style = "medium", exact = false) {
  return formatMoment(value, service.zone, style, exact);
}
function calendarDay(value) {
  if (value.length === 10) return value;
  return new Intl.DateTimeFormat("sv-SE", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    timeZone: service.zone,
  }).format(new Date(value));
}
function clockText(at = service.now) {
  return new Intl.DateTimeFormat(undefined, { timeZone: service.zone, hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(at);
}
// Compact durations for countdowns and window meters: 2d 4h, 9h 27m, 35m.
function span(ms) {
  const minutes = Math.max(0, Math.round(ms / 60000));
  const d = Math.floor(minutes / 1440),
    h = Math.floor((minutes % 1440) / 60),
    m = minutes % 60;
  if (d) return d + "d" + (h ? " " + h + "h" : "");
  if (h) return h + "h" + (m ? " " + m + "m" : "");
  return m + "m";
}
async function request(path, method = "GET", body, revision) {
  const headers = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (revision) headers["If-Match"] = '"' + revision.replace(/^"|"$/g, "") + '"';
  const response = await fetch("/api/" + path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    cache: "no-store",
  });
  if (!response.ok) {
    let detail;
    try {
      detail = (await response.json()).error;
    } catch {
      /* Non-API response. */
    }
    const err = new Error(detail || "The service returned HTTP " + response.status + ".");
    err.status = response.status;
    throw err;
  }
  const result = response.status === 204 ? null : await response.json();
  if (method !== "GET" && result?.id && result?.revision) ownRevisions.set(result.id, result.revision);
  return result;
}
// Refreshes can replace controls while someone is moving through the list by keyboard.
function replaceControls(container, children, fallback) {
  const focused = container.contains(document.activeElement) && document.activeElement.dataset.focus;
  container.replaceChildren(...children);
  if (focused) {
    const next = container.querySelector('[data-focus="' + CSS.escape(focused) + '"]');
    (next || fallback).focus({ preventScroll: true });
  }
}
// Browsers restore focus to a dialog's opening element. A nested write may have
// replaced that element with a new row before the outer dialog closes.
function showDialog(dialog, trigger = document.activeElement, dock = false) {
  if (dialog.open) return;
  const scope = trigger.closest("#notice-rows, #board, #briefing") || (trigger.dataset.focus ? $("#board") : null);
  dialogOrigins.set(dialog, { trigger, scope, key: trigger.dataset.focus });
  if (dock) dialog.open = true; // A nonmodal dock must not run dialog autofocus.
  else dialog.showModal();
}
for (const dialog of document.querySelectorAll("dialog")) {
  dialog.addEventListener("close", () => {
    if (dialog.open) return;
    const origin = dialogOrigins.get(dialog);
    dialogOrigins.delete(dialog);
    const active = document.activeElement;
    if (!origin || (active !== document.body && !dialog.contains(active))) return;
    if (origin.trigger.closest("dialog:not([open])")) return;
    const replacement = origin.key && origin.scope?.querySelector('[data-focus="' + CSS.escape(origin.key) + '"]');
    const fallback = origin.scope?.id === "notice-rows" ? $("#notices summary") : $("#view-title");
    (origin.trigger.isConnected ? origin.trigger : replacement || fallback).focus({ preventScroll: true });
  });
}
function isQuiet(item) {
  return Boolean(item?.snoozed_until && Date.parse(item.snoozed_until) > +service.now);
}
function reminderPath(item) {
  return "reminders/" + encodeURIComponent(item.id);
}
function formError(el, message) {
  el.hidden = !message;
  el.textContent = message;
}
function setZone(zone) {
  try {
    new Intl.DateTimeFormat(undefined, { timeZone: zone }).format();
    return zone || browserZone;
  } catch {
    return browserZone;
  }
}
function heading() {
  document.title = views[view][0] + " · Tact Reminders";
  $("#view-title").textContent = views[view][0];
  $("#view-desc").textContent = views[view][1];
  $("#view-desc").hidden = view === "today";
  for (const link of document.querySelectorAll(".views a")) {
    if (link.hash === "#" + view) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
}
function nextHard(items) {
  return items
    .filter((i) => !i.done && i.deadline === "hard" && Date.parse(i.due_at) >= +service.now)
    .sort((a, b) => Date.parse(a.due_at) - Date.parse(b.due_at))[0];
}
function dueWhen(item) {
  const isToday = calendarDay(item.due) === calendarDay(service.now.toISOString());
  const exact = item.due.length > 10 ? clockText(new Date(item.due)) : "";
  return isToday ? "today" + (exact ? ", " + exact : "") : display(item.due);
}
function globalAttention(items) {
  const active = items.filter((i) => !i.done);
  const red = active.filter((i) => i.signal === "red").length,
    amber = active.filter((i) => i.signal === "amber").length;
  const next = nextHard(active);
  attention = { red, amber, next };
  $("#attention-count").textContent = red + amber ? red + amber + " need attention" : "Nothing urgent";
  const when = next ? dueWhen(next) : "";
  $("#attention-next").textContent = next ? "Next: " + next.title + " · " + when : "No upcoming hard deadlines";
  $("#dot-red").classList.toggle("on", red > 0);
  $("#dot-amber").classList.toggle("on", amber > 0);
  $("#attention").setAttribute("aria-label", red + " overdue, " + amber + " approaching. " + $("#attention-next").textContent + ". Open Today");
  const todayCount = $("#count-today");
  todayCount.textContent = red + amber ? String(red + amber) : "";
  todayCount.className = "nav-count" + (red ? " hot" : amber ? " warm" : "");
  $("#count-stack").textContent = String(active.length);
  const current = new Map(items.map((i) => [i.id, i.revision]));
  if (previousVault) {
    let count = 0,
      removed = 0;
    for (const item of items) {
      if (previousVault.get(item.id) !== item.revision && ownRevisions.get(item.id) !== item.revision) {
        vaultChanges.set(item.id, { label: previousVault.has(item.id) ? "Updated in vault" : "Added in vault", until: Date.now() + 60000 });
        count++;
        if (editing?.id === item.id && $("#editor").open) editorError(Object.assign(new Error("Updated in vault"), { status: 409 }));
      }
    }
    for (const id of previousVault.keys())
      if (!current.has(id)) {
        if (!ownRemovals.delete(id)) removed++;
        if (selectedID === id) selectID("");
      }
    if (count || removed) {
      const first = items.find((item) => vaultChanges.get(item.id)?.until > Date.now() - 1 && previousVault.get(item.id) !== item.revision);
      const show = first
        ? action("Show", "", () => {
            const row = document.querySelector('#board [data-record="' + CSS.escape(first.id) + '"]');
            if (row) {
              row.scrollIntoView({ block: "center", behavior: "smooth" });
              row.focus({ preventScroll: true });
            } else location.hash = "stack";
          })
        : undefined;
      toast(
        [count ? count + " reminder" + (count === 1 ? "" : "s") + " added or updated in vault" : "", removed ? removed + " removed from vault" : ""]
          .filter(Boolean)
          .join(" · "),
        show,
      );
    }
  }
  previousVault = current;
  for (const [id, change] of vaultChanges) if (change.until < Date.now() || !current.has(id)) vaultChanges.delete(id);
}
function jumpToGroup(signal) {
  const h = $("#group-" + signal);
  if (!h) return;
  h.focus({ preventScroll: true });
  h.scrollIntoView({ block: "center", behavior: "smooth" });
}
// The morning scan: urgency headline, jump tiles and the next hard deadline.
function renderBriefing(items) {
  const counts = { red: 0, amber: 0, green: 0, upcoming: 0 };
  for (const item of items) counts[item.signal]++;
  const next = attention.next;
  const key = JSON.stringify([counts, attention.red, attention.amber, next?.id, next?.revision, next && span(Date.parse(next.due_at) - +service.now), next?.id === selectedID]);
  if (key === briefKey) return;
  briefKey = key;
  const urgent = attention.red + attention.amber;
  const pulse = node("div", "pulse");
  const head = node("div", "pulse-head");
  const label = node("p", "pulse-label", "Across your vault · " + clockText());
  const title = node("h2", "pulse-title");
  if (urgent) {
    title.append(node("b", attention.red ? "hot" : "warm", String(urgent)), document.createTextNode(urgent === 1 ? " needs attention" : " need attention"));
  } else title.append(node("b", "calm", "Clear."), document.createTextNode(" No reminders need attention"));
  const parts = [];
  if (attention.red) parts.push(attention.red + " overdue");
  if (attention.amber) parts.push(attention.amber + " approaching");
  if (counts.green) parts.push(counts.green + " open");
  if (counts.upcoming) parts.push(counts.upcoming + " starting this week");
  head.append(label, title, node("p", "hint", parts.join(" · ") || "Your next working window will appear here."));
  const stats = node("div", "stats");
  for (const signal of ["red", "amber", "green", "upcoming"]) {
    const tile = action("", "stat " + signal + (counts[signal] ? " on" : ""), () => jumpToGroup(signal), "summary:" + signal);
    tile.append(node("b", "", String(counts[signal])), node("span", "", signal === "upcoming" ? "Starting" : signals[signal]));
    tile.setAttribute("aria-label", counts[signal] + " " + (signal === "upcoming" ? "starting this week" : signals[signal].toLowerCase()) + ". Jump to group");
    tile.disabled = !counts[signal];
    stats.append(tile);
  }
  pulse.append(head, stats);
  const card = node("div", "deadline-card " + (next ? next.signal : "none"));
  if (next) {
    const top = node("p", "pulse-label");
    top.append(node("span", "", "Next hard deadline"), node("span", "sig " + next.signal, signals[next.signal]));
    const name = action(next.title, "deadline-title next-open", (e) => openEditor(next, e.currentTarget), "next:" + next.id);
    const countdown = node("div", "countdown");
    countdown.append(node("b", "", span(Date.parse(next.due_at) - +service.now)), node("span", "", "left · due " + dueWhen(next)));
    const actions = node("div", "deadline-actions");
    actions.append(askButton(next, "Ask about it"));
    card.append(top, name, countdown, actions);
  } else {
    const top = node("p", "pulse-label", "Next hard deadline");
    const countdown = node("div", "countdown");
    countdown.append(node("b", "", "None scheduled"));
    card.append(top, countdown, node("p", "hint", "Hard deadlines turn red when they pass. Soft ones stay amber."));
  }
  replaceControls($("#briefing"), [pulse, card], $("#view-title"));
}
function proposalSummary(p) {
  if (p.action === "create")
    return "Start " + display(p.preview.start) + " · Due " + display(p.preview.due) + " · " + (p.changes.find((c) => c.field === "deadline")?.after || "hard") + " deadline";
  return p.changes
    .map((c) => {
      const label = { due: "Due", start: "Start", warn: "Warning", description: "Note", deadline: "Deadline", title: "Title", done: "Completed" }[c.field] || c.field;
      const format = (v) => (v && ["due", "start", "warn", "snoozed_until"].includes(c.field) ? display(v) : v || "Empty");
      return label + ": " + format(c.before) + " → " + format(c.after);
    })
    .join(" · ");
}
function proposalDecisions(p) {
  const strip = node("div", "canvas-decision");
  strip.append(node("span", "proposal-label", "Proposed by Ask Tact · not saved"), node("p", "", proposalSummary(p)));
  const due = p.changes.find((c) => c.field === "due");
  if (due?.before && due.after) {
    const n = visibleItems().filter((i) => calendarDay(i.due) === calendarDay(due.before)).length;
    if (n > 1 && calendarDay(due.before) !== calendarDay(due.after))
      strip.append(node("p", "proposal-impact", display(due.before) + ": " + n + " → " + (n - 1) + " deadlines. Other reminders stay as saved."));
  }
  const controls = node("div", "canvas-decisions");
  for (const [label, apply] of [
    [p.action === "delete" ? "Apply deletion" : "Apply", true],
    ["Dismiss", false],
  ]) {
    controls.append(
      action(label, apply ? "primary" : "", async () => {
        controls.querySelectorAll("button").forEach((b) => (b.disabled = true));
        await plan?.decide(apply);
      }),
    );
  }
  strip.append(controls);
  return strip;
}
function showCanvasProposal(proposal, decide) {
  plan = proposal ? { proposal, decide } : null;
  render();
  if (proposal && $("#agent-panel").classList.contains("docked"))
    requestAnimationFrame(() => $(".canvas-decision")?.scrollIntoView({ block: "nearest", behavior: "smooth" }));
}
function askButton(item, label = "Ask") {
  const ask = action("", "row-ask", (event) => {
    const origin = event.currentTarget;
    selectID(item.id);
    agent.open(origin);
  }, (label === "Ask" ? "ask:" : "ask-brief:") + item.id);
  ask.append(icon("agent"), node("span", "", label));
  ask.setAttribute("aria-label", "Ask about " + item.title);
  return ask;
}
async function refresh() {
  const thisRun = ++sequence;
  $("#board").setAttribute("aria-busy", "true");
  try {
    const [list, pending, full] = await Promise.all([request("reminders?view=" + view), request("notifications"), request("reminders?view=stack")]);
    if (sequence !== thisRun) return;
    service.zone = setZone(list.timezone);
    service.now = new Date(list.now);
    vaultItems = full.reminders || [];
    const frame = calendarFrame(service.now, service.zone);
    service.items =
      view === "today"
        ? vaultItems.filter((i) => !i.done && (i.active || (i.signal === "upcoming" && frame.coordinate(i.start_at) < frame.end)))
        : list.reminders || [];
    boardReady = true;
    globalAttention(vaultItems);
    if (selectedID && !vaultItems.some((i) => i.id === selectedID) && !$("#editor").open) selectID("");
    $("#day").textContent = new Intl.DateTimeFormat(undefined, { weekday: "long", day: "numeric", month: "long", timeZone: service.zone }).format(service.now);
    $("#clock").textContent = clockText();
    $("#zone").textContent = service.zone;
    $("#load-error").hidden = true;
    const problems = list.problems || [];
    $("#diagnostics").hidden = problems.length === 0;
    $("#diagnostics span").textContent = String(problems.length);
    $("#diagnostics ul").replaceChildren(...problems.map((problem) => node("li", "", problem)));
    const key = JSON.stringify([
      view,
      service.zone,
      service.items,
      [...vaultChanges],
      service.items.map(isQuiet),
      view === "gantt" || view === "today" ? Math.floor(+service.now / 60000) : null,
    ]);
    if (key !== boardKey) {
      boardKey = key;
      render();
    }
    showNotices(pending.reminders || []);
    agent?.changed();
    if (!autoPresented) {
      autoPresented = true;
      let hidden = false;
      try {
        hidden = sessionStorage.getItem("tact-agent-hidden") === "true";
      } catch {
        /* Session storage may be unavailable. */
      }
      // The dock opens by itself only where the week keeps its full width beside it.
      if (matchMedia("(min-width:1600px)").matches && !hidden) void agent.open($("#ask-tact"), true);
    }
  } catch (err) {
    if (sequence !== thisRun) return;
    boardReady = false;
    $("#load-error span").textContent = err.message;
    $("#load-error").hidden = false;
    $("#briefing").hidden = true;
    if (!service.items.length) $("#board").replaceChildren(node("p", "empty", "Reminders could not be loaded."));
  } finally {
    if (sequence === thisRun) $("#board").setAttribute("aria-busy", "false");
  }
}
function empty(title, detail) {
  const box = node("div", "empty");
  const orbit = node("span", "empty-orbit");
  orbit.append(icon(view === "stack" ? "search" : "check"));
  box.append(orbit, node("strong", "", title));
  if (detail) box.append(node("span", "", detail));
  return box;
}
function openButton(item, cls) {
  const btn = action("", cls, (event) => openEditor(item, event.currentTarget), "open:" + item.id);
  const words = node("span");
  words.append(node("span", "item-name", item.title));
  words.append(node("span", "item-meta", signals[item.signal] + " · Due " + display(item.due)));
  btn.append(node("i", "dot " + item.signal), words);
  return recordButton(btn, item);
}
function deadlineText(item) {
  if (item.deadline === "soft" && !item.done && +service.now >= Date.parse(item.due_at)) return "Past due · Soft";
  return item.deadline === "soft" ? "Soft deadline" : "Hard deadline";
}
// Row dates drop the year and zone when they match the header.
function rowDate(value, weekday = true) {
  const dayOnly = value.length === 10;
  const at = new Date(dayOnly ? value + "T12:00:00Z" : value);
  const zone = dayOnly ? "UTC" : service.zone;
  const year = new Intl.DateTimeFormat("en", { year: "numeric", timeZone: zone }).format(at);
  const nowYear = new Intl.DateTimeFormat("en", { year: "numeric", timeZone: service.zone }).format(service.now);
  const date = new Intl.DateTimeFormat(undefined, { weekday: weekday ? "short" : undefined, month: "short", day: "numeric", year: year === nowYear ? undefined : "numeric", timeZone: zone }).format(at);
  return dayOnly ? date : date + ", " + clockText(at);
}
function shortDue(item, weekday = true) {
  const today = calendarDay(service.now.toISOString());
  const day = calendarDay(item.due);
  if (day === today) return "Due today" + (item.due.length > 10 ? ", " + clockText(new Date(item.due)) : "");
  return "Due " + rowDate(item.due, weekday);
}
// A compact meter: how much of the working window has passed.
function meter(item) {
  const box = node("div", "meter " + item.signal);
  const start = Date.parse(item.start_at),
    due = Date.parse(item.due_at),
    warn = Date.parse(item.warn_at),
    now = +service.now;
  const total = Math.max(1, due - start);
  const used = item.done ? 1 : Math.max(0, Math.min(1, (now - start) / total));
  const text = node("span");
  if (item.done) text.append(document.createTextNode("Completed"));
  else if (item.signal === "upcoming") text.append(document.createTextNode("Opens in "), node("b", "", span(start - now)));
  else if (item.signal === "red") text.append(document.createTextNode("Overdue by "), node("b", "", span(now - due)));
  else if (now >= due) text.append(document.createTextNode("Past due · Soft"));
  else text.append(node("b", "", span(due - now)), document.createTextNode(" left"));
  const track = node("span", "meter-track");
  track.setAttribute("aria-hidden", "true");
  const fill = node("i", "meter-fill");
  fill.style.width = used * 100 + "%";
  track.append(fill);
  if (!item.done && warn > start && warn < due) {
    const tick = node("i", "meter-warn");
    tick.style.left = (100 * (warn - start)) / total + "%";
    track.append(tick);
  }
  box.append(text, track);
  return box;
}
function listRow(item, frame) {
  const row = node("div", "row" + (frame ? " canvas-row" : "") + (item.done ? " is-done" : ""));
  row.dataset.id = item.id;
  row.dataset.signal = item.signal;
  const entry = node("div", "row-entry");
  const done = action("", "completion" + (item.done ? " is-done" : ""), () => quickDone(item, done), "complete:" + item.id);
  done.setAttribute("aria-label", (item.done ? "Reopen " : "Complete ") + item.title);
  done.title = item.done ? "Reopen" : "Complete";
  const title = openButton(item, "row-main");
  const meta = title.querySelector(".item-meta");
  meta.replaceChildren();
  if (!frame || item.signal === "red" || item.signal === "amber") meta.append(node("span", "sig " + item.signal, signals[item.signal]), document.createTextNode(" · "));
  meta.append(document.createTextNode(shortDue(item, !frame) + " · " + deadlineText(item).replace(" deadline", "")));
  if (isQuiet(item)) meta.append(document.createTextNode(" · Quiet until " + display(item.snoozed_until)));
  if (vaultChanges.has(item.id)) title.lastElementChild.append(node("span", "vault-change", vaultChanges.get(item.id).label));
  entry.append(done, title);
  row.append(entry);
  const p = plan?.proposal.target_id === item.id ? plan.proposal : null;
  const preview = p?.preview && p.changes.some((c) => ["start", "due", "warn"].includes(c.field)) ? p.preview : null;
  if (frame) row.append(comparisonTrack(item, preview, frame));
  else row.append(meter(item));
  row.append(askButton(item));
  if (p) row.append(proposalDecisions(p));
  if (selectedID === item.id) row.classList.add("selected");
  return row;
}
function timeline(items) {
  const events = [];
  for (const item of items) {
    for (const [kind, value] of [
      ["Start", item.start],
      ["Warning", item.warn || item.warn_at],
      ["Due", item.due],
    ]) {
      if (value) events.push({ item, kind, value, day: calendarDay(value) });
    }
  }
  const rank = { Start: 0, Warning: 1, Due: 2 };
  events.sort(
    (a, b) => a.day.localeCompare(b.day) || eventOrder(a) - eventOrder(b) || rank[a.kind] - rank[b.kind] || a.item.title.localeCompare(b.item.title),
  );
  const result = document.createDocumentFragment();
  let day, group;
  const today = calendarDay(service.now.toISOString());
  let marked = false;
  const todayRule = () => {
    const line = node("h2", "timeline-today", events.some((e) => e.day === today) ? "Today · " + clockText() : "Today · " + display(today, "long"));
    line.id = "timeline-today";
    line.tabIndex = -1;
    return line;
  };
  const jump = action("Jump to today", "timeline-jump", () => {
    const here = $("#timeline-today");
    here.focus({ preventScroll: true });
    here.scrollIntoView({ block: "start", behavior: "smooth" });
  }, "jump-today");
  result.append(jump);
  for (const entry of events) {
    if (day !== entry.day) {
      day = entry.day;
      if (!marked && day >= today) {
        result.append(todayRule());
        marked = true;
      }
      const block = node("section", "timeline-group");
      block.append(node("h3", "timeline-date", display(day, "full")));
      group = node("div");
      block.append(group);
      result.append(block);
    }
    const btn = action("", "event-btn", (event) => openEditor(entry.item, event.currentTarget), entry.kind + ":" + entry.item.id);
    btn.dataset.kind = entry.kind;
    btn.dataset.signal = entry.item.signal;
    const time =
      entry.value.length === 10
        ? ""
        : " · " + clockText(new Date(entry.value));
    btn.append(node("span", "event-kind", entry.kind + time), node("span", "item-name", entry.item.title));
    if (entry.kind === "Due") btn.append(node("span", "event-signal " + entry.item.signal, signals[entry.item.signal] + " · " + deadlineText(entry.item)));
    const eventRow = node("div", "timeline-event");
    eventRow.append(recordButton(btn, entry.item));
    if (entry.kind === "Due") eventRow.append(askButton(entry.item));
    group.append(eventRow);
    if (entry.kind === "Due" && plan?.proposal.target_id === entry.item.id) group.append(proposalDecisions(plan.proposal));
  }
  if (!marked) result.append(todayRule());
  return result;
}
function eventOrder(entry) {
  if (entry.value.length !== 10) return new Date(entry.value).getTime();
  return entry.kind === "Due" ? Number.MAX_SAFE_INTEGER : Number.MIN_SAFE_INTEGER;
}
function compactMoment(value) {
  const dayOnly = value.length === 10,
    at = new Date(dayOnly ? value + "T12:00:00Z" : value),
    zone = dayOnly ? "UTC" : service.zone;
  const year = new Intl.DateTimeFormat("en", { year: "numeric", timeZone: zone }).format(at);
  const nowYear = new Intl.DateTimeFormat("en", { year: "numeric", timeZone: service.zone }).format(service.now);
  return new Intl.DateTimeFormat(undefined, {
    month: "short",
    day: "numeric",
    year: year === nowYear ? undefined : "numeric",
    timeZone: zone,
    ...(dayOnly ? {} : { hour: "2-digit", minute: "2-digit", hourCycle: "h23" }),
  }).format(at);
}
function gantt(items) {
  const creating = plan?.proposal.action === "create";
  if (creating) {
    const p = plan.proposal;
    items = [...items, { ...p.preview, id: p.target_id, title: p.title, deadline: p.changes.find((c) => c.field === "deadline")?.after || "hard", done: false }];
  }
  const result = document.createDocumentFragment();
  const controls = node("div", "gantt-tools");
  const range = node("div", "segmented");
  range.setAttribute("role", "radiogroup");
  range.setAttribute("aria-label", "Show");
  for (const [value, text] of [
    ["all", "All windows"],
    ["14", "Next 14 days"],
    ["30", "Next 30 days"],
  ]) {
    const label = node("label");
    const input = node("input");
    input.type = "radio";
    input.name = "gantt-range";
    input.value = value;
    input.checked = ganttRange === value;
    input.dataset.focus = "gantt-range:" + value;
    input.addEventListener("change", () => {
      ganttRange = value;
      render();
      agent.changed();
    });
    label.append(input, node("span", "", text));
    range.append(label);
  }
  const key = node("span", "gantt-key");
  key.append(node("i"), node("span", "", "Now · " + clockText() + " " + service.zone));
  controls.append(range, key);
  result.append(controls);
  const guide = node("details", "chart-guide");
  guide.append(
    node("summary", "", "How to read the bars"),
    node(
      "p",
      "",
      "The line marks now. Green is time to act, amber starts at the warning and the end cap marks the deadline; a striped cap is a soft deadline. An all-day reminder includes its entire due day. Faded edges continue outside the range.",
    ),
  );
  result.append(guide);
  const now = service.now.getTime();
  const dayMs = 86400000;
  let left = now;
  let right = now;
  if (ganttRange === "all") {
    for (const item of items) {
      left = Math.min(left, Date.parse(item.start_at));
      right = Math.max(right, Date.parse(item.due_at));
    }
  } else right = now + Number(ganttRange) * dayMs;
  if (plan?.proposal.preview) {
    left = Math.min(left, Date.parse(plan.proposal.preview.start_at));
    right = Math.max(right, Date.parse(plan.proposal.preview.due_at));
  }
  if (right <= left) right = left + dayMs;
  const axis = node("div", "gantt-axisgrid");
  axis.append(node("span"));
  const ticks = node("div", "gantt-axis");
  const axisRange = new Intl.DateTimeFormat(undefined, { year: "numeric", month: "short", day: "numeric", timeZone: service.zone });
  const tickValues = timeTicks(left, right, service.zone);
  for (const tick of tickValues) {
    const text = node("span", "axis-tick", tick.label);
    const labelPosition = tick.labelOffset ?? tick.offset;
    text.style.left = labelPosition + "%";
    text.title = display(new Date(tick.at).toISOString(), "long");
    if (labelPosition < 3) text.classList.add("first");
    else if (labelPosition > 97) text.classList.add("last");
    ticks.append(text);
  }
  axis.firstChild.textContent = axisRange.formatRange(new Date(left), new Date(Math.max(left, right - 1)));
  const nowLabel = node("span", "axis-now", "Now");
  const nowPercent = (100 * (now - left)) / (right - left);
  nowLabel.style.left = nowPercent + "%";
  if (nowPercent > 90) nowLabel.classList.add("right");
  ticks.append(nowLabel);
  axis.append(ticks);
  const scroll = node("div", "chart-scroll");
  scroll.tabIndex = 0;
  scroll.setAttribute("role", "region");
  scroll.setAttribute("aria-label", "Working windows chart, scroll horizontally to explore dates");
  scroll.append(axis);
  result.append(scroll);
  const offset = (time) => Math.max(0, Math.min(100, (100 * (time - left)) / (right - left)));
  let visible = 0;
  for (const item of items) {
    const start = Date.parse(item.start_at),
      due = Date.parse(item.due_at);
    if (start > right || due < left) continue;
    visible++;
    const isNew = creating && item.id === plan.proposal.target_id;
    const row = isNew ? node("div", "gantt-row") : action("", "gantt-row", (event) => openEditor(item, event.currentTarget), "gantt:" + item.id);
    const entry = node("span", "gantt-label");
    entry.append(node("span", "item-name", item.title));
    entry.append(
      node("span", "gantt-range gantt-meta-desktop", signals[item.signal] + " · " + deadlineText(item).replace(" deadline", "") + " · " + compactMoment(item.start) + " – " + compactMoment(item.due)),
    );
    const compact = node("span", "gantt-range gantt-meta-mobile");
    compact.append(
      node("span", "", signals[item.signal] + " · " + (item.deadline === "soft" ? "Soft" : "Hard")),
      node("span", "", compactMoment(item.start) + " – " + compactMoment(item.due)),
    );
    entry.append(compact);
    row.setAttribute("aria-label", item.title + ". " + signals[item.signal] + ". " + deadlineText(item) + ". " + display(item.start) + " to " + display(item.due) + ". Edit reminder");
    row.append(entry);
    const track = node("span", "gantt-track");
    track.setAttribute("aria-hidden", "true");
    for (const tick of tickValues) {
      const line = node("i", "axis-line");
      line.style.left = tick.offset + "%";
      track.append(line);
    }
    const bar = node("span", (isNew ? "ghost-band " : "gantt-bar ") + item.signal + (item.deadline === "soft" ? " soft" : ""));
    bar.title = item.title + " · " + display(item.start) + " – " + display(item.due);
    bar.style.left = "min(calc(100% - 4px)," + offset(start) + "%)";
    bar.style.width = offset(due) - offset(start) + "%";
    const marker = node("i", "gantt-now");
    marker.style.left = "min(calc(100% - 2px)," + offset(now) + "%)";
    if (start < left) bar.classList.add("clipped-start");
    if (due > right) bar.classList.add("clipped-end");
    const warn = Date.parse(item.warn_at);
    const visibleStart = Math.max(left, start),
      visibleEnd = Math.min(right, due);
    if (!isNew) markWarning(bar, visibleStart, visibleEnd, warn);
    if (!isNew && !item.done && item.signal !== "upcoming" && visibleEnd > visibleStart) {
      const used = Math.max(0, Math.min(1, (now - visibleStart) / (visibleEnd - visibleStart)));
      if (used > 0) {
        const elapsed = node("i", "elapsed");
        elapsed.style.width = used * 100 + "%";
        bar.append(elapsed);
      }
    }
    track.append(bar, marker);
    row.append(track);
    const wrapper = node("div", "gantt-entry");
    const p = plan?.proposal.target_id === item.id ? plan.proposal : null;
    if (!isNew && p?.preview && p.changes.some((c) => ["start", "due", "warn"].includes(c.field))) {
      const ghost = node("span", "ghost-band");
      ghost.style.left = offset(Date.parse(p.preview.start_at)) + "%";
      ghost.style.width = Math.max(0.6, offset(Date.parse(p.preview.due_at)) - offset(Date.parse(p.preview.start_at))) + "%";
      track.append(ghost);
    }
    wrapper.append(recordButton(row, item));
    if (!isNew) wrapper.append(askButton(item));
    if (p) wrapper.append(proposalDecisions(p));
    scroll.append(wrapper);
  }
  if (!visible) result.append(empty("No windows in this range", "Choose All windows to see the entire schedule."));
  return result;
}
function canvasTop(frame) {
  const top = node("div", "canvas-top");
  const range = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric", timeZone: "UTC" });
  const title = node("h2", "", "This week");
  title.append(node("span", "", range.formatRange(new Date(frame.start * 86400000), new Date((frame.end - 1) * 86400000))), node("span", "zone-mobile", service.zone));
  const legend = node("div", "legend");
  legend.setAttribute("aria-hidden", "true");
  for (const [cls, text] of [
    ["l-open", "Time to act"],
    ["l-warn", "Warning"],
    ["l-red", "Overdue"],
    ["l-ghost", "Proposed"],
  ]) {
    const item = node("span");
    item.append(node("i", cls), document.createTextNode(text));
    legend.append(item);
  }
  const link = node("a", "canvas-range-link", "All dates →");
  link.href = "#gantt";
  const end = node("div", "canvas-top-end");
  end.append(legend, link);
  top.append(title, end);
  return top;
}
function todayBoard(items, frame) {
  const body = node("div", "canvas-body");
  body.style.setProperty("--days", frame.days);
  body.style.setProperty("--today-l", frame.clip(frame.today) + "%");
  body.style.setProperty("--today-r", frame.clip(frame.today + 1) + "%");
  body.style.setProperty("--at", frame.now + "%");
  const grid = node("div", "canvas-grid");
  grid.setAttribute("aria-hidden", "true");
  body.append(grid);
  for (const signal of ["red", "amber", "green", "upcoming"]) {
    const group = items.filter((i) => i.signal === signal);
    if (!group.length) continue;
    const h = node("h2", "group-heading " + signal, signal === "upcoming" ? "Starts this week" : signals[signal]);
    h.id = "group-" + signal;
    h.tabIndex = -1;
    h.append(node("small", "", group.length));
    body.append(h, ...group.map((item) => listRow(item, frame)));
  }
  const now = node("div", "canvas-now");
  now.setAttribute("aria-hidden", "true");
  now.hidden = frame.now <= 0 || frame.now >= 100;
  body.append(now);
  return body;
}
function render() {
  const items = visibleItems();
  $("#stack-tools").hidden = view !== "stack";
  $("#result-count").textContent = items.length + " of " + service.items.length;
  const target = plan && vaultItems.find((i) => i.id === plan.proposal.target_id);
  const canvas = view === "today" ? calendarFrame(service.now, service.zone, plan ? [target, plan.proposal.preview] : []) : null;
  const drawCanvas = Boolean(canvas && items.length);
  $("#canvas-card").classList.toggle("is-canvas", drawCanvas);
  $("#canvas-heading").replaceChildren(...(drawCanvas ? [canvasTop(canvas), calendarHeader(canvas, items, plan?.proposal, clockText())] : []));
  $("#board").classList.toggle("time-canvas", Boolean(canvas));
  $("#briefing").hidden = view !== "today" || !boardReady;
  if (view === "today" && boardReady) renderBriefing(items);
  let children;
  let host = null;
  if (!items.length) {
    const title = view === "today" ? "Nothing active today" : service.items.length ? "No matching reminders" : "No reminders here";
    const state = empty(title, view === "today" ? "Your next working window will appear here." : "");
    const next = node("a", "", "Browse the Stack →");
    next.href = "#stack";
    if (view === "stack" && service.items.length)
      state.append(
        action("Clear filters", "", () => {
          searchQuery = "";
          statusFilter = "all";
          $("#search").value = "";
          document.querySelector('#status-filter input[value="all"]').checked = true;
          render();
          agent.changed();
        }),
      );
    else if (view !== "stack") state.append(next);
    else state.append(action("Create a reminder", "primary", (e) => openEditor(null, e.currentTarget)));
    children = [state];
  } else if (view === "timeline") children = [timeline(items)];
  else if (view === "gantt") children = [gantt(items)];
  else if (view === "today") {
    host = todayBoard(items, canvas);
    children = [host];
  } else {
    host = node("div", "list");
    host.append(...items.map((item) => listRow(item)));
    children = [host];
  }
  if (plan && view !== "gantt" && (plan.proposal.action === "create" || !items.some((i) => i.id === plan.proposal.target_id))) {
    const p = plan.proposal,
      preview = node("section", "preview-record" + (canvas ? " row canvas-row" : ""));
    const entry = node("div", "row-entry preview-label"),
      words = node("div");
    words.append(node("strong", "", p.title));
    if (p.preview)
      words.append(
        node("span", "item-meta", "Due " + display(p.preview.due) + " · " + (p.changes.find((c) => c.field === "deadline")?.after || target?.deadline || "hard") + " deadline"),
      );
    entry.append(words);
    preview.append(entry);
    if (canvas && p.preview) {
      preview.append(comparisonTrack(p.action === "create" ? null : target, p.preview, canvas), node("span", "new-label", p.action === "create" ? "New" : "Proposed"));
    }
    preview.append(proposalDecisions(p));
    const anchor = host?.querySelector(".canvas-now");
    if (anchor) anchor.before(preview);
    else if (host) host.append(preview);
    else children.push(preview);
  }
  replaceControls($("#board"), children, $("#view-title"));
}
function showNotices(items) {
  $("#notice-count").textContent = items.length;
  $("#notices").classList.toggle("has-notices", items.length > 0);
  $("#notices summary").setAttribute("aria-label", "Notifications, " + items.length + " due");
  const key = JSON.stringify(items);
  if (key !== noticeKey) {
    noticeKey = key;
    const rows = items.map((item) => {
      const row = node("div", "notice-row " + item.signal);
      row.append(
        action(item.title, "row-title", (event) => openEditor(item, event.currentTarget), "open:" + item.id),
        action("Snooze…", "small", (event) => openSnooze(item, event.currentTarget), "snooze:" + item.id),
      );
      return row;
    });
    if (!rows.length) rows.push(node("p", "feedback", "No notices are due."));
    replaceControls($("#notice-rows"), rows, $("#notices summary"));
  }
  const native = "Notification" in window && window.isSecureContext;
  $("#native").hidden = !native;
  if (!native) return;
  $("#native").textContent = nativeEnabled ? "Turn off browser notices" : "Enable browser notices";
  if (!nativeEnabled || Notification.permission !== "granted") return;
  const next = new Map();
  for (const item of items) {
    const key = [item.signal, item.due, item.snoozed_until].join("|");
    if (sent.get(item.id) !== key) {
      try {
        new Notification(item.title, { body: signals[item.signal] + " · Due " + display(item.due), tag: item.id });
      } catch {
        $("#native-status").textContent = "This browser could not display a system notification.";
      }
    }
    next.set(item.id, key);
  }
  sent = next;
  try {
    localStorage.setItem("tact-delivered", JSON.stringify([...sent]));
  } catch {
    /* Session delivery still works. */
  }
}
$("#native").addEventListener("click", async () => {
  try {
    if (nativeEnabled) nativeEnabled = false;
    else nativeEnabled = (await Notification.requestPermission()) === "granted";
    try {
      localStorage.setItem("tact-notices", nativeEnabled ? "on" : "off");
    } catch {
      /* Session opt-in. */
    }
    $("#native-status").textContent = nativeEnabled
      ? "Browser notices are enabled while this dashboard is open."
      : "Browser notices are off. You can read notices here.";
    await refresh();
  } catch (err) {
    $("#native-status").textContent = err.message;
  }
});
// The notification panel closes on an outside press, except inside dialogs it opened.
document.addEventListener("pointerdown", (event) => {
  const notices = $("#notices");
  if (notices.open && !notices.contains(event.target) && !event.target.closest("dialog")) notices.open = false;
});
$("#notices").addEventListener("keydown", (event) => {
  if (event.key === "Escape" && $("#notices").open) {
    event.preventDefault();
    $("#notices").open = false;
    $("#notices summary").focus();
  }
});

/* Editor ------------------------------------------------------------------ */
function deadlineValue() {
  return document.querySelector('input[name="deadline"]:checked')?.value || "hard";
}
function setDeadline(value) {
  for (const input of document.querySelectorAll('input[name="deadline"]')) input.checked = input.value === value;
}
function fillDate(key, value) {
  const parts = !value || value.length === 10 ? { date: value || "", time: "" } : localParts(new Date(value));
  $("#" + key + "-date").value = parts.date;
  $("#" + key + "-time").value = parts.time;
}
function formDate(key, old) {
  const date = $("#" + key + "-date").value;
  const time = $("#" + key + "-time").value;
  if (!time) return date;
  if (!date) throw new Error("Choose a date for the " + key + " time.");
  if (old && old.length > 10) {
    const original = localParts(new Date(old));
    if (original.date === date && original.time === time) return old;
  }
  return toInstant(date + "T" + time);
}
function toInstant(value) {
  const instant = new Date(value);
  if (!Number.isFinite(+instant)) throw new Error("Choose a valid local date and time.");
  const parts = localParts(instant);
  if (parts.date + "T" + parts.time !== value.slice(0, 16)) throw new Error("That time is skipped in " + browserZone + ". Choose another time.");
  return instant.toISOString();
}
// A live sketch of the window being edited: where it starts, warns and ends.
function windowPreview() {
  const box = $("#window-preview");
  const due = $("#due-date").value;
  if (!due) {
    box.replaceChildren(node("p", "preview-text", "Choose a due date to see the working window."));
    return;
  }
  try {
    const value = (key) => formDate(key, editing?.[key]) || "";
    const startValue = value("start") || (editing ? editing.start : calendarDay(service.now.toISOString()) <= due ? calendarDay(service.now.toISOString()) : due);
    const dueValue = value("due");
    const warnValue = value("warn");
    const frameNow = calendarFrame(service.now, service.zone);
    const c = frameNow.coordinate;
    const at = (v) => (v.length === 10 ? Date.parse(v + "T00:00:00Z") / 86400000 : c(v));
    const s = at(startValue),
      e = dueValue.length === 10 ? at(dueValue) + 1 : at(dueValue),
      w = warnValue ? at(warnValue) : Math.max(s, Math.floor(at(dueValue)));
    if (!(s <= e)) throw new Error("Start must come before the deadline.");
    const now = frameNow.nowAt;
    const deadline = deadlineValue();
    const signal = now < s ? "upcoming" : now >= e && deadline === "hard" ? "red" : now >= w ? "amber" : "green";
    const lo = Math.min(s, Math.floor(now)) - 0.5,
      hi = Math.max(e, Math.ceil(now)) + 0.5;
    const pct = (v) => (100 * (v - lo)) / (hi - lo);
    const bar = node("div", "preview-bar");
    const band = node("span", "time-band " + signal + (deadline === "soft" ? " soft" : ""));
    band.style.left = pct(s) + "%";
    band.style.width = Math.max(0.8, pct(e) - pct(s)) + "%";
    markWarning(band, s, e, w);
    const nowMark = node("i", "time-now");
    nowMark.style.cssText = "display:block;position:absolute;top:-3px;bottom:-3px;width:2px;background:var(--now);left:" + pct(now) + "%";
    bar.append(band, nowMark);
    const text = node("p", "preview-text");
    text.append(node("b", "sig " + signal, signals[signal] + " now"), document.createTextNode(" · opens " + display(startValue) + " · warns " + (warnValue ? display(warnValue) : "on the due day") + " · " + (dueValue.length === 10 ? "due end of " : "due ") + display(dueValue)));
    box.replaceChildren(bar, text);
  } catch (err) {
    box.replaceChildren(node("p", "preview-text", err.message));
  }
}
// Unsaved editor text survives Esc and the close button; Cancel discards it.
const drafts = new Map();
let editorOutcome = "";
const draftKey = () => editing?.id || "new";
function formFields() {
  const fields = {};
  for (const el of $("#reminder-form").querySelectorAll("input:not([type=radio]), textarea")) if (el.id) fields[el.id] = el.value;
  fields.deadline = deadlineValue();
  return fields;
}
function applyFields(fields) {
  for (const [id, value] of Object.entries(fields)) if (id !== "deadline" && $("#" + id)) $("#" + id).value = value;
  setDeadline(fields.deadline);
}
function openEditor(item = null, trigger = document.activeElement, fresh = false) {
  editorDirty = false;
  editorOutcome = "";
  editing = item;
  if (item) selectID(item.id);
  $("#editor-title").textContent = item ? "Edit reminder" : "New reminder";
  $("#save").textContent = item ? "Save changes" : "Create reminder";
  $("#title").value = item?.title || "";
  $("#description").value = item?.description || "";
  for (const key of ["start", "warn", "due"]) fillDate(key, item?.[key]);
  $("#start-date").required = Boolean(item);
  setDeadline(item?.deadline || "hard");
  $("#time-help").textContent = "Dates follow " + service.zone + ". Optional times use " + browserZone + ".";
  $("#existing").hidden = !item;
  $("#toggle-done span").textContent = item?.done ? "Reopen" : "Complete";
  $("#edit-snooze").hidden = Boolean(item?.done);
  $("#edit-snooze span").textContent = isQuiet(item) ? "Change snooze…" : "Snooze…";
  $("#confirm-delete").hidden = true;
  $("#reload").hidden = true;
  formError($("#editor-error"), "");
  if (fresh) drafts.delete(draftKey());
  const draft = drafts.get(draftKey());
  const restorable = draft && (!item || draft.revision === item.revision);
  if (restorable) {
    applyFields(draft.fields);
    editorDirty = true;
  } else drafts.delete(draftKey());
  $("#draft-note").hidden = !restorable;
  windowPreview();
  showDialog($("#editor"), trigger);
  $("#title").focus();
}
$("#editor").addEventListener("close", () => {
  if ($("#editor").open) return;
  if (editorOutcome === "" && editorDirty) drafts.set(draftKey(), { fields: formFields(), revision: editing?.revision });
  else drafts.delete(draftKey());
});
$("#discard-draft").addEventListener("click", () => {
  drafts.delete(draftKey());
  editorOutcome = "discarded";
  const item = editing;
  $("#editor").close();
  openEditor(item, $("#create"), true);
});
async function mutate(actionFn) {
  if (writing) return;
  writing = true;
  try {
    await actionFn();
  } finally {
    writing = false;
  }
}
function editorError(err) {
  const conflict = err.status === 409 || err.status === 412;
  formError($("#editor-error"), conflict ? "This reminder has changed. Your edits are still here. Reload the saved version to edit it again." : err.message);
  $("#reload").hidden = !conflict;
}
async function saveForm(event) {
  event.preventDefault();
  await mutate(async () => {
    try {
      const data = { title: $("#title").value.trim(), description: $("#description").value, deadline: deadlineValue() };
      if (!data.title) throw new Error("Enter a title.");
      for (const key of ["start", "warn", "due"]) data[key] = formDate(key, editing?.[key]);
      if (editing) {
        const patch = Object.fromEntries(Object.entries(data).filter(([key, v]) => (editing[key] || "") !== v));
        if (Object.keys(patch).length) await request(reminderPath(editing), "PATCH", patch, editing.revision);
      } else {
        if (!data.start) delete data.start;
        if (!data.warn) delete data.warn;
        await request("reminders", "POST", data);
      }
      editorOutcome = "saved";
      $("#editor").close();
      toast(editing ? "Reminder saved." : "Reminder created.");
      void refresh();
    } catch (err) {
      editorError(err);
    }
  });
}
async function quickDone(item, button) {
  await mutate(async () => {
    button.setAttribute("aria-busy", "true");
    try {
      const saved = await request(reminderPath(item), "PATCH", { done: !item.done }, item.revision);
      if ($("#editor").open) {
        editorOutcome = "saved";
        $("#editor").close();
      }
      if (!item.done) {
        const undo = action("Undo", "", async () => {
          try {
            await request(reminderPath(saved), "PATCH", { done: false }, saved.revision);
            toast("Reminder reopened.");
            await refresh();
          } catch (err) {
            toast("Could not undo: " + err.message);
          }
        });
        toast("Completed “" + item.title + "”.", undo);
      } else toast("Reminder reopened.");
      void refresh();
    } catch (err) {
      if ($("#editor").open) editorError(err);
      else {
        toast(err.message);
        void refresh();
      }
    } finally {
      button.removeAttribute("aria-busy");
    }
  });
}
function quickTimes() {
  const now = new Date();
  const at = (days, hour) => {
    const d = new Date(now);
    d.setDate(d.getDate() + days);
    d.setHours(hour, 0, 0, 0);
    return d;
  };
  const options = [["In 1 hour", new Date(+now + 3600000)]];
  if (now.getHours() < 17) options.push(["This evening", at(0, 18)]);
  options.push(["Tomorrow 9:00", at(1, 9)]);
  const monday = (8 - now.getDay()) % 7 || 7;
  options.push(["Monday 9:00", at(monday, 9)]);
  return options;
}
function openSnooze(item, trigger = document.activeElement) {
  quieting = item;
  $("#snooze-for").textContent = item.title;
  $("#snooze-zone").textContent = "Local time in " + browserZone + ". The working window stays visible while the notice is quiet.";
  const later = isQuiet(item) ? new Date(item.snoozed_until) : new Date(+new Date() + 3600000);
  const parts = localParts(later);
  $("#until").value = parts.date + "T" + parts.time;
  $("#quick-snooze").replaceChildren(
    ...quickTimes().map(([label, when]) =>
      action(label, "small", () => {
        const p = localParts(when);
        $("#until").value = p.date + "T" + p.time;
        $("#snooze-form button[type=submit]").focus();
      }),
    ),
  );
  $("#unsnooze").hidden = !isQuiet(item);
  formError($("#snooze-error"), "");
  showDialog($("#snoozer"), trigger);
  $("#until").focus();
}
async function snooze(until) {
  await mutate(async () => {
    try {
      const value = until ? toInstant(until) : "";
      if (value && new Date(value) <= new Date()) throw new Error("Choose a time in the future.");
      const saved = await request(reminderPath(quieting), "PATCH", { snoozed_until: value }, quieting.revision);
      $("#snoozer").close();
      if ($("#editor").open && editing?.id === quieting.id) {
        editing = { ...editing, snoozed_until: saved.snoozed_until, revision: saved.revision };
        $("#edit-snooze span").textContent = isQuiet(editing) ? "Change snooze…" : "Snooze…";
      }
      toast(value ? "Notice snoozed until " + display(value) + "." : "Snooze cleared.");
      void refresh();
    } catch (err) {
      const conflict = err.status === 409 || err.status === 412;
      formError($("#snooze-error"), conflict ? "This reminder changed. Close this dialog and reopen the latest reminder." : err.message);
      if (conflict) {
        await refresh();
        if ($("#editor").open) editorError(err);
      }
    }
  });
}
$("#close").addEventListener("click", () => $("#editor").close());
$("#cancel").addEventListener("click", () => {
  editorOutcome = "discarded";
  $("#editor").close();
});
$("#create").addEventListener("click", (event) => openEditor(null, event.currentTarget));
$("#reminder-form").addEventListener("submit", saveForm);
$("#toggle-done").addEventListener("click", () => quickDone(editing, $("#toggle-done")));
$("#remove").addEventListener("click", () => {
  $("#confirm-delete").hidden = false;
  $("#delete-prompt").textContent = "Delete “" + editing.title + "” from the reminder vault? The note moves to the vault trash.";
  $("#keep").focus();
});
$("#keep").addEventListener("click", () => {
  $("#confirm-delete").hidden = true;
  $("#remove").focus();
});
$("#delete").addEventListener("click", () =>
  mutate(async () => {
    try {
      await request(reminderPath(editing), "DELETE", undefined, editing.revision);
      ownRemovals.add(editing.id);
      editorOutcome = "saved";
      $("#editor").close();
      toast("Reminder deleted.");
      void refresh();
    } catch (err) {
      editorError(err);
    }
  }),
);
$("#reload").addEventListener("click", async () => {
  try {
    openEditor(await request(reminderPath(editing)), document.activeElement, true);
  } catch (err) {
    editorError(err);
  }
});
$("#edit-snooze").addEventListener("click", (event) => openSnooze(editing, event.currentTarget));
$("#snooze-close").addEventListener("click", () => $("#snoozer").close());
$("#snooze-form").addEventListener("submit", (event) => {
  event.preventDefault();
  snooze($("#until").value);
});
$("#unsnooze").addEventListener("click", () => snooze(""));
$("#retry").addEventListener("click", refresh);
$("#reminder-form").addEventListener("input", () => {
  editorDirty = true;
  windowPreview();
});
$("#reminder-form").addEventListener("change", windowPreview);

/* Routing and polling ------------------------------------------------------ */
function route() {
  const name = location.hash.slice(1);
  const next = Object.hasOwn(views, name) ? name : "today";
  if (view !== next) {
    service.items = [];
    boardReady = false;
    agent?.changed();
    boardKey = undefined;
    briefKey = undefined;
    $("#briefing").hidden = true;
    $("#board").replaceChildren(node("p", "empty", "Loading reminders…"));
  }
  view = next;
  heading();
  refresh();
}
window.addEventListener("hashchange", route);
window.addEventListener("focus", () => {
  if (!$("#editor").open && !$("#snoozer").open) refresh();
});
setInterval(() => {
  if (!writing && (nativeEnabled || !document.hidden)) refresh();
}, 2000);
agent = initAgent({
  context: screenContext,
  clock: () => ({ now: service.now, zone: service.zone }),
  display,
  scopeItems,
  select: selectID,
  refresh,
  showDialog,
  navigate({ view: next, selected_id: id }) {
    if (!Object.hasOwn(views, next)) return;
    selectID(id);
    if (location.hash !== "#" + next) location.hash = next;
    else void refresh();
  },
  onProposal: showCanvasProposal,
  onProviders(list) {
    const ready = list.filter((p) => p.installed).map((p) => p.label);
    $("#agent-presence").textContent = ready.length
      ? ready.join(" and ") + " installed. Ask shares this view; you review each change."
      : "No local agent found. CLI and MCP still work.";
  },
  onReadback(item, proposal, label = "Saved by Tact") {
    if (item) {
      ownRevisions.set(item.id, item.revision);
      vaultChanges.set(item.id, { label, until: Date.now() + 60000 });
    } else if (proposal.action === "delete") ownRemovals.add(proposal.target_id);
    if (!item && selectedID === proposal.target_id) selectID("");
    if (item && editing?.id === item.id && $("#editor").open) {
      // Preserve handwritten changes in a still-open editor. Reload is explicit.
      editorError(Object.assign(new Error("Saved by the agent. Reload the saved version to continue editing."), { status: 409 }));
    }
  },
});
$("#search").oninput = () => {
  searchQuery = $("#search").value.trim();
  render();
  agent.changed();
};
$("#status-filter").addEventListener("change", (event) => {
  statusFilter = event.target.value;
  render();
  agent.changed();
});
$("#ask-tact").onclick = (event) => agent.open(event.currentTarget);
$("#ask-selected").onclick = (event) => {
  selectID(editing.id);
  if (!editorDirty) $("#editor").close();
  agent.open(editorDirty ? event.currentTarget : $("#ask-tact"));
};

/* Theme, palette and keyboard --------------------------------------------- */
function syncTheme() {
  const choice = window.tactTheme?.get() || "system";
  for (const btn of document.querySelectorAll("[data-theme-choice]")) btn.setAttribute("aria-checked", String(btn.dataset.themeChoice === choice));
}
for (const btn of document.querySelectorAll("[data-theme-choice]"))
  btn.addEventListener("click", () => {
    window.tactTheme?.set(btn.dataset.themeChoice);
    syncTheme();
  });
syncTheme();
const go = (name) => () => {
  location.hash = name;
};
const palette = initPalette({
  signals,
  reminders: () => vaultItems,
  commands: () => [
    { label: "New reminder", icon: "plus", hint: "N", run: (t) => openEditor(null, t) },
    { label: "Ask Tact about this view", icon: "agent", hint: "A", keywords: "agent claude codex", run: (t) => agent.open(t) },
    { label: "Go to Today", icon: "today", hint: "1", run: go("today") },
    { label: "Go to Stack", icon: "stack", hint: "2", keywords: "search all completed", run: go("stack") },
    { label: "Go to Timeline", icon: "timeline", hint: "3", run: go("timeline") },
    { label: "Go to Gantt", icon: "gantt", hint: "4", run: go("gantt") },
    { label: "Share this view with an external agent", icon: "terminal", keywords: "mcp cli remindersctl screen", run: (t) => agent.share(t) },
    { label: "Use dark theme", icon: "moon", keywords: "theme appearance", run: () => (window.tactTheme?.set("dark"), syncTheme()) },
    { label: "Use light theme", icon: "sun", keywords: "theme appearance", run: () => (window.tactTheme?.set("light"), syncTheme()) },
    { label: "Match system theme", icon: "monitor", keywords: "theme appearance auto", run: () => (window.tactTheme?.set("system"), syncTheme()) },
    { label: "Keyboard shortcuts", icon: "keyboard", hint: "?", run: (t) => showDialog($("#shortcuts"), t) },
  ],
  openReminder: (item, trigger) => {
    selectID(item.id);
    openEditor(item, trigger);
  },
  ask: (text, trigger) => agent.ask(text, trigger),
});
$("#open-palette").addEventListener("click", (event) => palette.open(event.currentTarget));
$("#open-shortcuts").addEventListener("click", (event) => showDialog($("#shortcuts"), event.currentTarget));
$("#shortcuts-close").addEventListener("click", () => $("#shortcuts").close());
$("#single-keys").checked = singleKeys;
$("#single-keys").addEventListener("change", (event) => {
  singleKeys = event.target.checked;
  try {
    localStorage.setItem("tact-single-keys", singleKeys ? "on" : "off");
  } catch {
    /* The choice lasts for this page. */
  }
});
function moveSelection(step) {
  const rows = [...document.querySelectorAll("#board [data-record]")];
  const ids = [...new Set(rows.map((r) => r.dataset.record))];
  if (!ids.length) return;
  const at = ids.indexOf(selectedID);
  const next = ids[at < 0 ? (step > 0 ? 0 : ids.length - 1) : Math.max(0, Math.min(ids.length - 1, at + step))];
  selectID(next);
  const target = document.querySelector('#board [data-record="' + CSS.escape(next) + '"]');
  target?.focus({ preventScroll: true });
  target?.scrollIntoView({ block: "nearest", behavior: "smooth" });
}
document.addEventListener("keydown", (event) => {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.preventDefault();
    palette.open(document.activeElement);
    return;
  }
  if (event.metaKey || event.ctrlKey || event.altKey || event.defaultPrevented) return;
  const target = event.target;
  if (target.closest("input, textarea, select, [contenteditable]")) return;
  if (document.querySelector("dialog[open]:not(.docked)")) return;
  if (event.key === "Escape" && selectedID && !document.querySelector("dialog[open]")) {
    selectID("");
    return;
  }
  if (!singleKeys) return;
  const key = event.key.toLowerCase();
  const routes = { 1: "today", 2: "stack", 3: "timeline", 4: "gantt" };
  if (routes[key]) location.hash = routes[key];
  else if (key === "n") openEditor(null, $("#create"));
  else if (key === "a") agent.open($("#ask-tact"));
  else if (key === "j") moveSelection(1);
  else if (key === "k") moveSelection(-1);
  else if (key === "e" && selectedID) {
    const item = vaultItems.find((i) => i.id === selectedID);
    if (item) openEditor(item, document.activeElement);
  } else if (event.key === "?") showDialog($("#shortcuts"), document.activeElement);
  else return;
  event.preventDefault();
});
route();
