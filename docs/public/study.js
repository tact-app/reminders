import { records, noon, labels, plot, status, detail, summary, note, nextDay, dayName, shortDate, firstAnswer, spent, dayCounts, firstDay, dayLength, rangeLabel } from "./week.mjs";

const $ = (selector) => document.querySelector(selector);
const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
const weekday = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
const thursday = "2026-05-14";
let items = structuredClone(records);
let selectedID = "cover";
let day = 2;
let t = noon(2);
let proposal = null;
let externalAdded = false;
let intro = null;
let lastNote = "";
let notice = "";

const current = () => items.find((item) => item.id === selectedID);
const beforeThursday = () => t < Date.parse(thursday + "T00:00:00Z");
const clock = (at) => new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", timeZone: "UTC" }).format(at);
function el(tag, cls, text) {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  if (text !== undefined) node.textContent = text;
  return node;
}

/* Rendering ---------------------------------------------------------------- */
function renderTicks() {
  const counts = dayCounts(items);
  document.querySelectorAll(".ticks [data-day]").forEach((tick) => {
    const i = Number(tick.dataset.day);
    const date = "2026-05-" + String(11 + i);
    const due = counts[i];
    const after = due.length - (proposal?.previous.startsWith(date) ? 1 : 0) + (proposal?.next.startsWith(date) ? 1 : 0);
    tick.classList.toggle("current", i === Math.min(6, Math.floor((t - firstDay) / dayLength)));
    tick.classList.toggle("crowded", due.length > 1);
    tick.classList.toggle("proposed-day", due.length !== after);
    tick.querySelector(".tick-load").textContent = due.length === after ? (due.length ? due.length + " due" : "") : due.length + " → " + after;
    const pips = tick.querySelector(".pressure");
    pips.replaceChildren(...due.map((r) => el("i", (r.deadline === "soft" ? "soft" : "") + (status(r, t) === "red" ? " hot" : ""))));
  });
}
function chips(selected) {
  const counts = { red: 0, amber: 0 };
  for (const item of items) {
    const s = status(item, t);
    if (s in counts) counts[s]++;
  }
  const list = [
    ["Today", ""],
    [items.length + " visible", ""],
    ["Selected note", ""],
    ["Urgency " + (counts.red + counts.amber), counts.red + counts.amber ? "hot" : ""],
  ];
  $("#ask-chips").replaceChildren(...list.map(([text, cls]) => el("li", cls, text)));
  return selected;
}
function answerText(selected) {
  if (selected.id === "cover" && beforeThursday())
    return selected.due === thursday
      ? "Thursday holds two hard deadlines and this flexible one. I can move only “Choose cover stock” to Friday. Proofs and print files stay on Thursday."
      : "The flexible deadline is Friday now. Both hard deadlines stay on Thursday. The windows still overlap: this moves deadline pressure, not booked hours.";
  return firstAnswer(selected, t);
}
function questionText(selected) {
  if (selected.id === "cover" && beforeThursday()) return "Thursday looks crowded. Can you make room?";
  return "When should I start “" + selected.title + "”?";
}
function noteMarkup(selected) {
  const text = note(selected);
  const code = $("#note-code");
  if (text === lastNote) return;
  const changedDue = lastNote && lastNote.split("\n")[0] === text.split("\n")[0] && $("#note-name").textContent === selected.title + ".md";
  lastNote = text;
  code.replaceChildren(
    ...text.split("\n").flatMap((line, i) => {
      const mark = changedDue && line.startsWith("due:") ? el("mark", "", line) : document.createTextNode(line);
      return i ? [document.createTextNode("\n"), mark] : [mark];
    }),
  );
  $("#note-name").textContent = selected.title + ".md";
}
function render() {
  const selected = current();
  const cursor = (100 * (t - firstDay)) / (7 * dayLength);
  for (const host of [$("#study-rows"), $(".axis")]) host.style.setProperty("--cursor", cursor + "%");
  $("#now-label").textContent = weekday[Math.min(6, Math.floor((t - firstDay) / dayLength))] + " " + clock(t);
  // Keep the playhead label inside the stage at the edges of the week.
  $("#now-handle").style.translate = (cursor < 7 ? 0 : cursor > 93 ? -100 : -50) + "% 0";
  $("#study-range").value = day;
  $("#study-range").setAttribute("aria-valuetext", dayName(day));
  $("#study-date").textContent = dayName(day);
  $("#study-summary").textContent = summary(items, t);
  document.querySelectorAll(".study-row").forEach((row) => {
    const item = items.find((record) => record.id === row.dataset.id);
    const signal = status(item, t);
    row.dataset.signal = signal;
    row.setAttribute("aria-pressed", String(item.id === selectedID));
    row.querySelector(".row-state").textContent = labels[signal];
    row.querySelector(".row-dates").textContent = rangeLabel(item) + " · " + (item.deadline === "soft" ? "Soft" : "Hard");
    row.querySelector(".row-extra").textContent = detail(item, t);
    const band = row.querySelector(".band");
    const shape = plot(item);
    band.style.setProperty("--left", shape.left + "%");
    band.style.setProperty("--width", shape.width + "%");
    band.style.setProperty("--warn-at", shape.warning + "%");
    band.style.setProperty("--spent", spent(item, t) * 100 + "%");
    band.dataset.clipped = String(shape.clipped);
    band.dataset.kind = item.deadline;
  });
  renderTicks();
  $("#ask-selection").textContent = selected.title;
  chips(selected);
  const answer = answerText(selected);
  if ($("#answer").dataset.text !== answer && !$("#answer").classList.contains("typing")) {
    $("#answer").dataset.text = answer;
    $("#answer").textContent = answer;
  }
  $("#question").textContent = questionText(selected);
  // A CLI write is not an Ask turn: show it as an event, not as a conversation.
  $("#event-line").hidden = !notice;
  $("#event-line").textContent = notice;
  for (const id of ["#question", "#answer-box"]) $(id).hidden = Boolean(notice);
  const crowded = selected.id === "cover" && beforeThursday() && selected.due === thursday;
  $("#propose").textContent = crowded ? "Make room for Thursday →" : selected.deadline === "hard" ? "Preview a later hard deadline →" : "Preview a later deadline →";
  if (notice) $("#propose").hidden = true;
  else if (!proposal) $("#propose").hidden = false;
  noteMarkup(selected);
}

/* Proposal ----------------------------------------------------------------- */
function hideProposal() {
  document.querySelectorAll(".demo-ghost").forEach((e) => e.remove());
  proposal = null;
  renderTicks();
  $("#proposal").hidden = true;
  $("#propose").hidden = Boolean(notice);
  $(".stage").classList.remove("reviewing");
  $("#mobile-cue").hidden = true;
}
function showProposal() {
  const record = current();
  proposal = { id: record.id, previous: record.due, next: nextDay(record.due) };
  $("#prior-due").textContent = shortDate(proposal.previous);
  $("#proposed-due").textContent = shortDate(proposal.next);
  const before = proposal.previous.slice(0, 10);
  const n = items.filter((i) => i.due.startsWith(before)).length;
  const name = new Intl.DateTimeFormat("en-US", { weekday: "long", timeZone: "UTC" }).format(Date.parse(before + "T12:00:00Z"));
  $("#impact").textContent = n + " → " + (n - 1) + " deadline" + (n - 1 === 1 ? "" : "s") + " on " + name;
  $("#decision").textContent = "";
  $("#propose").hidden = true;
  $("#proposal").hidden = false;
  const shape = plot({ ...record, due: proposal.next });
  const ghost = el("i", "demo-ghost");
  ghost.style.left = shape.left + "%";
  ghost.style.width = shape.width + "%";
  document.querySelector('.study-row[data-id="' + record.id + '"] .track').append(ghost);
  $(".stage").classList.add("reviewing");
  $("#mobile-cue-text").textContent = "Claude Code proposes moving “" + record.title + "” to " + shortDate(proposal.next);
  $("#mobile-cue").hidden = innerWidth >= 960;
  renderTicks();
}
$("#propose").addEventListener("click", () => {
  stopIntro();
  showProposal();
  $("#apply").focus({ preventScroll: true });
});
$("#dismiss").addEventListener("click", () => {
  hideProposal();
  $("#decision").textContent = "Dismissed. The example keeps its original due date of " + shortDate(current().due) + ".";
  $("#propose").focus({ preventScroll: true });
});
$("#apply").addEventListener("click", () => {
  const record = current();
  if (!proposal || proposal.id !== record.id || proposal.previous !== record.due) return;
  record.due = proposal.next;
  hideProposal();
  render();
  $("#decision").textContent = "Saved in this example · Due " + shortDate(record.due) + " · " + labels[status(record, t)] + " · read back from the note";
  $(".note-card").classList.remove("flash");
  void $(".note-card").offsetWidth;
  $(".note-card").classList.add("flash");
  $("#propose").focus({ preventScroll: true });
});

/* Week controls ------------------------------------------------------------ */
$("#study-range").addEventListener("input", (event) => {
  stopIntro();
  notice = "";
  day = Number(event.target.value);
  t = noon(day);
  const hadProposal = Boolean(proposal);
  hideProposal();
  $("#decision").textContent = hadProposal ? "Day changed. Review a fresh suggestion for this context." : "";
  render();
});
$("#study-rows").addEventListener("click", (event) => {
  const row = event.target.closest(".study-row");
  if (!row) return;
  stopIntro();
  selectedID = row.dataset.id;
  notice = "";
  hideProposal();
  $("#decision").textContent = "";
  render();
});
function reset() {
  items = structuredClone(records);
  externalAdded = false;
  notice = "";
  $("#mini-added").hidden = true;
  $(".study-row[data-id=external]")?.remove();
  $("#external-record").hidden = true;
  $("#external-empty").hidden = false;
  $("#external-output").hidden = true;
  $("#run-external").textContent = "Run in the example ↑";
  selectedID = "cover";
  day = 2;
  t = noon(2);
  hideProposal();
  render();
}
$("#reset-example").addEventListener("click", () => {
  stopIntro();
  reset();
  $("#decision").textContent = "The example has been reset.";
});
$("#replay").addEventListener("click", () => {
  reset();
  if (reduced) {
    $("#decision").textContent = "The example has been reset.";
    return;
  }
  void playIntro();
});
$("#run-external").addEventListener("click", () => {
  stopIntro();
  externalAdded = !externalAdded;
  $("#external-record").hidden = !externalAdded;
  $("#external-empty").hidden = externalAdded;
  $("#external-output").hidden = !externalAdded;
  $("#run-external").textContent = externalAdded ? "Remove from the example" : "Run in the example ↑";
  $("#mini-added").hidden = !externalAdded;
  $("#decision").textContent = "";
  hideProposal();
  if (externalAdded) {
    const item = { id: "external", title: "Collect the finished prints", start: "2026-05-15", due: "2026-05-17", deadline: "hard", description: "Created by the simulated external command." };
    items.push(item);
    const row = $(".study-row").cloneNode(true);
    row.dataset.id = item.id;
    row.querySelector(".row-info strong").textContent = item.title;
    row.querySelectorAll(".demo-ghost, .example-change").forEach((e) => e.remove());
    row.querySelector(".row-info").append(el("span", "example-change", "Added in vault"));
    $("#study-rows").append(row);
    row.setAttribute("aria-pressed", "false");
    notice = "remindersctl created “Collect the finished prints”. It appears as Added in vault: CLI and MCP calls write directly, while Ask proposals wait for your Apply.";
    render();
    row.scrollIntoView({ block: "nearest", behavior: reduced ? "auto" : "smooth" });
  } else {
    items = items.filter((i) => i.id !== "external");
    $(".study-row[data-id=external]").remove();
    if (selectedID === "external") selectedID = "cover";
    notice = "";
    render();
  }
});

/* Intro choreography: the week runs to Wednesday, then a scripted agent acts. */
function stopIntro() {
  if (!intro) return;
  intro.cancel();
  intro = null;
}
async function playIntro() {
  stopIntro();
  let cancelled = false,
    frame = 0;
  const timers = [];
  const cursor = $("#agent-cursor");
  intro = {
    cancel() {
      cancelled = true;
      timers.forEach(clearTimeout);
      cancelAnimationFrame(frame);
      cursor.classList.remove("on", "press");
      $("#answer").classList.remove("typing");
      $(".stage").classList.remove("intro");
      if (t !== noon(day)) {
        day = Math.min(6, Math.max(0, Math.round((t - firstDay) / dayLength - 0.5)));
        t = noon(day);
      }
      render();
    },
  };
  const wait = (ms) => new Promise((resolve) => timers.push(setTimeout(resolve, ms)));
  const stage = $(".stage");
  stage.classList.add("intro");
  selectedID = "proofs";
  t = firstDay;
  day = 0;
  render();
  await wait(500);
  const from = firstDay,
    to = noon(2),
    started = performance.now(),
    duration = 2600;
  await new Promise((resolve) => {
    const step = (now) => {
      if (cancelled) return resolve();
      const k = Math.min(1, (now - started) / duration);
      const eased = k < 0.5 ? 4 * k * k * k : 1 - Math.pow(-2 * k + 2, 3) / 2;
      t = from + (to - from) * eased;
      day = Math.min(6, Math.floor((t - firstDay) / dayLength));
      render();
      if (k < 1) frame = requestAnimationFrame(step);
      else resolve();
    };
    frame = requestAnimationFrame(step);
  });
  if (cancelled) return;
  t = noon(2);
  day = 2;
  render();
  const wide = innerWidth >= 960;
  const place = (target, dx = 0.5, dy = 0.5) => {
    const s = stage.getBoundingClientRect(),
      r = target.getBoundingClientRect();
    cursor.style.transform = "translate(" + (r.left - s.left + r.width * dx) + "px," + (r.top - s.top + r.height * dy) + "px)";
  };
  if (wide) {
    place($("#ask-chips"), 0.2, 0.5);
    await wait(60);
    cursor.classList.add("on");
    await wait(450);
    place(document.querySelector('.study-row[data-id="cover"] .band'), 0.62, 0.55);
    await wait(950);
    if (cancelled) return;
    cursor.classList.add("press");
    await wait(160);
    cursor.classList.remove("press");
  }
  selectedID = "cover";
  render();
  const answer = $("#answer");
  answer.classList.add("typing");
  answer.replaceChildren(
    ...answer.dataset.text.split(" ").map((word, i) => {
      const w = el("span", "w", word + " ");
      w.style.setProperty("--i", i);
      return w;
    }),
  );
  await wait(1500);
  if (cancelled) return;
  answer.classList.remove("typing");
  if (wide) {
    place($("#propose"), 0.3, 0.6);
    await wait(800);
    if (cancelled) return;
    cursor.classList.add("press");
    await wait(160);
    cursor.classList.remove("press");
  }
  showProposal();
  await wait(700);
  cursor.classList.remove("on");
  stage.classList.remove("intro");
  intro = null;
}
for (const type of ["pointerdown", "keydown"])
  $(".stage").addEventListener(type, (event) => {
    if (intro && !event.target.closest("#replay")) stopIntro();
  });

/* Signals anatomy: one window from Monday to the end of Thursday. */
function renderSignal() {
  const range = $("#signal-range");
  const hours = Number(range.value) * 3;
  const soft = document.querySelector('input[name="signal-kind"]:checked').value === "soft";
  let signal, label, text;
  if (hours < 24) [signal, label, text] = ["upcoming", "Upcoming", "The window opens Monday. Nothing to do yet."];
  else if (hours < 72) [signal, label, text] = ["open", "Open", "Work can begin. The warning starts Wednesday."];
  else if (hours < 120) [signal, label, text] = ["warn", "Approaching", "The warning started. It’s due at the end of Thursday."];
  else if (soft) [signal, label, text] = ["warn", "Past due · Soft", "A soft deadline stays amber after due. Nothing turns red."];
  else [signal, label, text] = ["red", "Overdue", "The hard deadline passed. It stays red until you complete it."];
  const box = $("#anatomy");
  box.dataset.signal = signal;
  box.style.setProperty("--now-at", (100 * hours) / 168 + "%");
  box.style.setProperty("--spent", Math.max(0, Math.min(100, (100 * (hours - 24)) / 96)) + "%");
  const state = $("#signal-state b");
  state.className = "sig-" + signal;
  state.textContent = label;
  $("#signal-detail").textContent = text;
  const names = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
  const at = names[Math.min(6, Math.floor(hours / 24))] + " " + String(hours % 24).padStart(2, "0") + ":00";
  range.setAttribute("aria-valuetext", at + " · " + label);
}
$("#signal-range").addEventListener("input", renderSignal);
document.querySelectorAll('input[name="signal-kind"]').forEach((input) => input.addEventListener("change", renderSignal));

/* Copy buttons -------------------------------------------------------------- */
document.querySelectorAll("[data-copy]").forEach((button) =>
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(button.dataset.copy);
      button.textContent = "Copied";
    } catch {
      button.textContent = "Select to copy";
    }
    setTimeout(() => (button.textContent = "Copy"), 1600);
  }),
);

render();
renderSignal();
if (!reduced && "IntersectionObserver" in window) {
  const watcher = new IntersectionObserver(
    (entries) => {
      if (entries.some((e) => e.isIntersecting)) {
        watcher.disconnect();
        void playIntro();
      }
    },
    { threshold: 0.15 },
  );
  watcher.observe($("#study-rows"));
}
