import { records, noon, labels, status, plot, detail, summary, note, spent, dayCounts, rangeLabel } from "../public/week.mjs";
const escape = (s) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
const weekdays = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

// Server-rendered first frame: Wednesday noon with the flexible deadline selected.
export function row(item, now = noon(2), selected = "cover") {
  const signal = status(item, now);
  const { left, width, warning, clipped } = plot(item);
  return `<button type="button" class="study-row" data-id="${item.id}" data-signal="${signal}" aria-pressed="${item.id === selected}">
    <span class="row-info"><strong>${escape(item.title)}</strong><span class="row-meta"><span class="row-state">${labels[signal]}</span><span class="row-dates">${rangeLabel(item)} · ${item.deadline === "soft" ? "Soft" : "Hard"}</span><span class="row-extra">${detail(item, now)}</span></span></span>
    <span class="row-plot"><span class="track" aria-hidden="true"><i class="band" data-kind="${item.deadline}" style="--left:${left}%;--width:${width}%;--warn-at:${warning}%;--spent:${spent(item, now) * 100}%" data-clipped="${clipped}"><i class="warning-part"></i><i class="spent"></i></i><i class="today-line"></i></span></span>
  </button>`;
}
export function ticks(items, now = noon(2)) {
  const counts = dayCounts(items);
  return weekdays
    .map((name, i) => {
      const due = counts[i];
      const cls = [i === Math.floor((now - Date.parse("2026-05-11T00:00:00Z")) / 86400000) ? "current" : "", due.length > 1 ? "crowded" : ""].filter(Boolean).join(" ");
      const pips = due.map((r) => `<i class="${r.deadline === "soft" ? "soft" : ""}"></i>`).join("");
      return `<span data-day="${i}"${cls ? ` class="${cls}"` : ""} title="${name} ${11 + i} May"><b>${name}</b><em>${11 + i}</em><small class="pressure">${pips}</small><small class="tick-load">${due.length ? due.length + " due" : ""}</small></span>`;
    })
    .join("");
}
export function renderSample(template) {
  const item = records.find((record) => record.id === "cover"),
    now = noon(2);
  return template
    .replace("__TICKS__", ticks(records, now))
    .replace("__ROWS__", records.map((r) => row(r, now)).join(""))
    .replace("__SUMMARY__", summary(records, now))
    .replace(
      "__ANSWER__",
      "Thursday holds two hard deadlines and this flexible one. I can move only “Choose cover stock” to Friday. Proofs and print files stay on Thursday.",
    )
    .replace("__NOTE__", escape(note(item)));
}
