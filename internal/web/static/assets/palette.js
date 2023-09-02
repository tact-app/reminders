// Command palette: one input for navigation, reminders and questions to Ask Tact.
const icon = (name) => {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "icon");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
  use.setAttribute("href", "#i-" + name);
  svg.append(use);
  return svg;
};
export { icon };

export function initPalette({ commands, reminders, ask, openReminder, signals }) {
  const dialog = document.getElementById("palette");
  const input = document.getElementById("palette-input");
  const list = document.getElementById("palette-list");
  let results = [];
  let active = 0;
  let origin = null;

  function score(text, query) {
    const hay = text.toLocaleLowerCase(),
      needle = query.toLocaleLowerCase();
    if (!needle) return 1;
    if (hay.startsWith(needle)) return 3;
    if (hay.includes(" " + needle)) return 2;
    return hay.includes(needle) ? 1 : 0;
  }
  function build() {
    const query = input.value.trim();
    const cmd = commands()
      .map((c) => ({ ...c, kind: "command", s: score(c.label + " " + (c.keywords || ""), query) }))
      .filter((c) => c.s > 0)
      .sort((a, b) => b.s - a.s);
    const rem = query
      ? reminders()
          .map((r) => ({ kind: "reminder", item: r, label: r.title, s: score(r.title, query) }))
          .filter((r) => r.s > 0)
          .sort((a, b) => b.s - a.s)
          .slice(0, 6)
      : [];
    const question = query && (/\?$/.test(query) || query.split(/\s+/).length >= 3 || (cmd.length === 0 && rem.length === 0));
    const askEntry = query ? [{ kind: "ask", label: query }] : [];
    results = question ? [...askEntry, ...rem, ...cmd] : [...cmd, ...rem, ...askEntry];
    active = 0;
    render();
  }
  function render() {
    list.replaceChildren();
    let group = "";
    results.forEach((r, index) => {
      const name = r.kind === "ask" ? "Ask Tact" : r.kind === "reminder" ? "Reminders" : "Commands";
      if (name !== group) {
        group = name;
        const h = document.createElement("li");
        h.className = "palette-group";
        h.setAttribute("role", "presentation");
        h.textContent = name;
        list.append(h);
      }
      const li = document.createElement("li");
      li.id = "palette-option-" + index;
      li.className = "palette-item" + (r.kind === "ask" ? " ask" : "");
      li.setAttribute("role", "option");
      li.setAttribute("aria-selected", String(index === active));
      if (r.kind === "ask") {
        li.append(icon("agent"), document.createTextNode("Ask “" + r.label + "”"));
        const small = document.createElement("small");
        small.textContent = "with this view";
        li.append(small);
      } else if (r.kind === "reminder") {
        const dot = document.createElement("i");
        dot.className = "sig-dot " + r.item.signal;
        li.append(dot, document.createTextNode(r.item.title));
        const small = document.createElement("small");
        small.textContent = signals[r.item.signal];
        li.append(small);
      } else {
        li.append(icon(r.icon || "arrow"), document.createTextNode(r.label));
        if (r.hint) {
          const small = document.createElement("small");
          small.textContent = r.hint;
          li.append(small);
        }
      }
      li.addEventListener("pointermove", () => {
        if (active !== index) {
          active = index;
          sync();
        }
      });
      li.addEventListener("click", () => run(index));
      list.append(li);
    });
    if (!results.length) {
      const li = document.createElement("li");
      li.className = "palette-group";
      li.textContent = "Type a question to ask Tact about this view.";
      list.append(li);
    }
    sync();
  }
  function sync() {
    list.querySelectorAll('[role="option"]').forEach((li) => li.setAttribute("aria-selected", String(li.id === "palette-option-" + active)));
    const current = document.getElementById("palette-option-" + active);
    if (current) {
      input.setAttribute("aria-activedescendant", current.id);
      current.scrollIntoView({ block: "nearest" });
    } else input.removeAttribute("aria-activedescendant");
  }
  function close() {
    if (dialog.open) dialog.close();
  }
  function run(index) {
    const r = results[index];
    if (!r) return;
    close();
    if (r.kind === "ask") ask(r.label, origin);
    else if (r.kind === "reminder") openReminder(r.item, origin);
    else r.run(origin);
  }
  input.addEventListener("input", build);
  input.addEventListener("keydown", (event) => {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!results.length) return;
      active = (active + (event.key === "ArrowDown" ? 1 : -1) + results.length) % results.length;
      sync();
    } else if (event.key === "Enter") {
      event.preventDefault();
      run(active);
    }
  });
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) close();
  });
  dialog.addEventListener("close", () => {
    if (origin?.isConnected && document.activeElement === document.body) origin.focus({ preventScroll: true });
  });
  return {
    open(trigger = document.activeElement) {
      if (dialog.open) return;
      origin = trigger;
      input.value = "";
      build();
      dialog.showModal();
      input.focus();
    },
  };
}
