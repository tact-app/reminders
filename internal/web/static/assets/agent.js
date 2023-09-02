import { formatDefaultWarning } from "./dates.js";
import { calendarFrame, calendarDays, comparisonTrack } from "./canvas.js";

const $ = (id) => document.getElementById(id);
const words = {
  title: "Title",
  description: "Description",
  start: "Start",
  warn: "Warn from",
  due: "Due",
  deadline: "Deadline",
  done: "Completed",
  completed_at: "Completed at",
  snoozed_until: "Quiet until",
  signal: "Signal",
};
const actions = {
  create: "Create",
  update: "Update",
  complete: "Complete",
  reopen: "Reopen",
  snooze: "Change snooze for",
  delete: "Delete",
};
const signals = {
  green: "Open",
  amber: "Approaching",
  red: "Overdue",
  upcoming: "Upcoming",
  done: "Completed",
};
function element(tag, text, cls) {
  const el = document.createElement(tag);
  if (text !== undefined) el.textContent = text;
  if (cls) el.className = cls;
  return el;
}
function button(text, handle, cls) {
  const b = element("button", text);
  b.type = "button";
  if (cls) b.className = cls;
  b.onclick = handle;
  return b;
}
async function api(path, method = "GET", data, signal) {
  const response = await fetch("/api/agent/" + path, {
    method,
    signal,
    cache: "no-store",
    headers: data ? { "Content-Type": "application/json" } : {},
    body: data ? JSON.stringify(data) : undefined,
  });
  const result = await response.json();
  if (!response.ok) {
    const error = new Error(result.error || "The service could not complete this request.");
    error.status = response.status;
    throw error;
  }
  return result;
}
// Undo goes through the ordinary reminder API with the revision Apply read back.
async function restore(method, item, patch) {
  const response = await fetch("/api/reminders/" + encodeURIComponent(item.id), {
    method,
    cache: "no-store",
    headers: { "Content-Type": "application/json", "If-Match": JSON.stringify(item.revision) },
    body: patch ? JSON.stringify(patch) : undefined,
  });
  const result = response.status === 204 ? null : await response.json();
  if (!response.ok) {
    const error = new Error(result?.error || "The service could not undo this change.");
    error.status = response.status;
    throw error;
  }
  return result;
}
export function initAgent({ context, clock, display, scopeItems, select, refresh, navigate, showDialog, onReadback, onProposal, onProviders }) {
  const tab = crypto.randomUUID(),
    route = "screens/" + tab;
  const dialog = $("agent-panel"),
    providers = $("agent-provider"),
    prompt = $("agent-prompt");
  let installed = [],
    active,
    pending,
    history = [],
    lastSent = "",
    sharedAt = 0,
    queue = Promise.resolve(),
    snapshot,
    connected = false;
  function setStatus(message) {
    $("agent-status").textContent = message;
  }
  function sync(force = false) {
    const run = async () => {
      const data = context();
      if (!data) throw new Error("Wait for the reminder view to load, then try again.");
      const signature = JSON.stringify(data);
      if (force || signature !== lastSent || Date.now() - sharedAt > 60000) {
        snapshot = await api(route, "PUT", data);
        if (dialog.open) contexts();
        lastSent = signature;
        sharedAt = Date.now();
      }
      connected = true;
      return snapshot;
    };
    queue = queue.catch(() => {}).then(run);
    return queue;
  }
  function lock() {
    const busy = Boolean(active);
    dialog.toggleAttribute("data-pending", Boolean(pending));
    dialog.classList.toggle("busy", busy);
    $("agent-stop").hidden = !busy;
    $("agent-send").disabled = busy || Boolean(pending) || !installed.some((p) => p.id === providers.value && p.installed);
    providers.disabled = busy || Boolean(pending);
    $("clear-selection").disabled = busy || Boolean(pending);
    $("agent-pending-hint").hidden = !pending;
    $("agent-suggestions").hidden = !providers.value || history.length > 0;
    const footer = $("agent-decisions");
    footer.hidden = !pending;
    if (!pending) footer.replaceChildren();
  }
  // What the provider will read, in words and as the server-resolved snapshot.
  function chips(data, selected, count, suffix, label) {
    const list = $("shared-chips");
    const items = [];
    const chip = (text, value, cls) => {
      const li = element("li", undefined, cls);
      li.append(document.createTextNode(text));
      if (value !== undefined) li.append(document.createTextNode(" "), element("b", String(value)));
      return li;
    };
    items.push(chip(label));
    items.push(chip("Visible", count + suffix));
    if (selected) items.push(chip("Selected note"));
    const counts = snapshot?.attention?.counts;
    if (counts) {
      const urgent = (counts.red || 0) + (counts.amber || 0);
      items.push(chip("Vault urgency", urgent, urgent ? "hot" : ""));
    }
    const { now, zone } = clock();
    items.push(chip(zone, new Intl.DateTimeFormat(undefined, { timeZone: zone, hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(now)));
    list.replaceChildren(...items);
    $("context-json").textContent = snapshot ? JSON.stringify(snapshot, null, 2) : "The shared screen is not available yet.";
    if (snapshot) {
      const urgent = (snapshot.attention?.counts?.red || 0) + (snapshot.attention?.counts?.amber || 0);
      $("context-summary").textContent =
        snapshot.visible.length +
        (snapshot.truncated ? " of " + snapshot.total : "") +
        " rows · " +
        (snapshot.selected ? "selected “" + snapshot.selected.title + "” at revision " + snapshot.selected.revision.slice(0, 8) : "no selection") +
        " · " +
        urgent +
        " urgent in vault";
    }
  }
  function contexts() {
    const data = context();
    if (!data) return;
    const label = data.view[0].toUpperCase() + data.view.slice(1);
    const selected = scopeItems().find((i) => i.id === data.selected_id);
    $("agent-selection").hidden = !selected;
    $("agent-selection").textContent = selected ? selected.title + " · Due " + printable("due", selected.due) : "";
    const count = Math.min(24, data.visible_count);
    const suffix = data.visible_count > 24 ? " of " + data.visible_count : "";
    const name = providers.selectedOptions[0]?.textContent?.replace(/ · unavailable$/, "") || "your agent";
    const range = data.view === "gantt" ? (data.range === "all" ? " · All windows" : " · Next " + data.range + " days") : "";
    const selectedOnly = selected ? ([...selected.description].length > 1200 ? " · selected note truncated to 1,200 characters" : " · selected note") : "";
    $("agent-disclosure").textContent =
      (providers.value ? "Shared with " + name + " on Send: " : "After connecting an agent, Send shares: ") +
      label +
      range +
      " · " +
      count +
      suffix +
      " visible " +
      (count === 1 ? "reminder" : "reminders") +
      selectedOnly +
      ", service time, recent messages and whole-vault urgency (up to 8 urgent reminders).";
    $("clear-selection").hidden = !selected;
    $("shared-view").textContent = label + range + " · " + count + suffix + " reminders";
    $("shared-context").textContent = selected
      ? "Your agent reads the same rows you see, plus the selected note and whole-vault urgency."
      : "Your agent reads the same rows you see and whole-vault urgency. Choose Ask on a row to add its note.";
    chips(data, selected, count, suffix, label + range);
    const starters = $("agent-suggestions").querySelectorAll("button");
    starters[0].textContent = starters[0].dataset.question = selected
      ? selected.signal === "red"
        ? "What is the next step for this overdue reminder?"
        : "Does this deadline collide with others in this view?"
      : "What needs my attention first?";
    starters[1].textContent = starters[1].dataset.question = selected?.deadline === "soft" ? "Suggest moving this soft deadline to a less crowded day." : "Which deadlines overlap in this view?";
    $("agent-welcome").hidden = $("agent-log").childElementCount > 0;
    const preview = $("agent-time-preview");
    const comparing = pending?.proposal.action === "create" ? null : selected;
    preview.hidden = !selected && !pending?.proposal.preview;
    preview.replaceChildren();
    if (!preview.hidden) {
      const future = pending?.proposal.preview;
      const { now, zone } = clock();
      const frame = calendarFrame(now, zone, pending ? [comparing, future] : []);
      const title = element("strong", comparing?.title || pending?.proposal.title || selected?.title);
      const dates = element("p", comparing ? signals[comparing.signal] + " · Start " + display(comparing.start) + " · Due " + display(comparing.due) : "New reminder · not saved");
      preview.append(title, dates, calendarDays(frame), comparisonTrack(comparing, future, frame));
      const detail = element("p", future ? "Solid: saved · Dashed: proposed · Due " + display(future.due) : "Warning: " + display(selected.warn || selected.warn_at));
      preview.append(detail);
      if (future && comparing) {
        const fixed = scopeItems()
          .filter((i) => !i.done && i.deadline === "hard" && i.id !== comparing.id && i.due.slice(0, 10) === comparing.due.slice(0, 10))
          .slice(0, 2);
        if (fixed.length) preview.append(element("p", "Stays fixed: " + fixed.map((i) => i.title + " · " + display(i.due)).join("; "), "fixed-neighbours"));
      }
    }
    prompt.placeholder = selected ? "Ask about this reminder…" : "Ask about this view…";
  }
  function changed() {
    contexts();
    const screen = context();
    if (pending && pending.scope !== JSON.stringify(screen)) pending.retire("The view changed. Ask again to propose a change in this context.");
    if (!screen) return;
    void sync().catch(() => {
      connected = false;
    });
  }
  const command = "remindersctl " + (location.port === "17843" ? "" : "--url http://127.0.0.1:" + location.port + " ") + "--json screen " + tab;
  $("screen-command").textContent = command;
  const wide = matchMedia("(min-width:1280px)");
  function present(trigger) {
    const dock = wide.matches && !$("editor").open;
    dialog.classList.toggle("docked", dock);
    showDialog(dialog, trigger, dock);
    $("ask-tact").setAttribute("aria-expanded", "true");
  }
  wide.addEventListener("change", () => {
    if (dialog.open) {
      dialog.close();
      present($("ask-tact"));
    }
  });
  dialog.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && dialog.classList.contains("docked")) {
      event.preventDefault();
      dialog.close();
    }
  });
  async function open(trigger, passive = false) {
    const before = document.activeElement;
    if (!passive)
      try {
        sessionStorage.removeItem("tact-agent-hidden");
      } catch {
        /* Session storage may be unavailable. */
      }
    contexts();
    present(trigger);
    if (!active && !pending && !passive) prompt.focus();
    if (passive) {
      if (before === document.body) document.activeElement?.blur();
      else before?.focus({ preventScroll: true });
    }
    try {
      const list = await api("providers");
      const previous = providers.value;
      installed = list.providers;
      onProviders?.(installed);
      providers.replaceChildren(
        ...installed.map((p) => {
          const option = element("option", p.label + (p.installed ? "" : " · unavailable"));
          option.disabled = !p.installed;
          option.value = p.id;
          return option;
        }),
      );
      providers.value = installed.find((p) => p.id === previous && p.installed)?.id || installed.find((p) => p.installed)?.id || "";
      const missing = !providers.value;
      $("agent-setup").hidden = !missing;
      $("provider-retry").hidden = !missing;
      if (missing) {
        const none = element("option", "No local agent found");
        none.value = "";
        none.disabled = true;
        providers.prepend(none);
        providers.value = "";
        $("agent-setup").open = true;
      }
      if (!providers.value)
        setStatus("Install and sign in to Claude Code or Codex, then restart Tact with the CLI on its PATH. You can still share this view with an MCP client.");
      await sync(true);
    } catch (err) {
      setStatus(err.message);
    }
    lock();
    contexts();
    if (passive && dialog.open && (document.activeElement === $("agent-close") || document.activeElement === dialog)) {
      // show() can focus after its initial rendering; restore only untouched focus.
      if (before === document.body) {
        document.activeElement.blur();
        document.body.tabIndex = -1;
        document.body.focus({ preventScroll: true });
        document.body.removeAttribute("tabindex");
      } else before?.focus({ preventScroll: true });
    }
  }
  function appendTurn(sender, message, human = false) {
    const turn = element("div", undefined, "turn" + (human ? " human" : ""));
    turn.append(element("strong", sender), element("p", message));
    $("agent-log").append(turn);
    $("agent-suggestions").hidden = true;
    $("agent-welcome").hidden = true;
    turn.scrollIntoView({ block: "nearest" });
  }
  function remember(role, content) {
    history = [...history, { role, content: [...content].slice(0, 1200).join("") }].slice(-6);
  }
  function printable(field, value) {
    if (!value) return "Empty";
    if (["start", "due", "warn", "snoozed_until", "completed_at"].includes(field) && /^\d{4}-\d{2}-\d{2}/.test(value)) return display(value, "medium", true);
    return value;
  }
  function diff(field, before, after, create) {
    const dd = element("dd");
    if (!create) dd.append(element("del", printable(field, before)), document.createTextNode(" → "));
    dd.append(element("ins", printable(field, after)));
    return dd;
  }
  function showProposal(proposal, question) {
    const card = element("section", undefined, "proposal");
    const heading = element("h3", (actions[proposal.action] || "Change") + " “" + proposal.title + "”");
    const changes = element("dl");
    for (const change of proposal.changes) changes.append(element("dt", words[change.field] || change.field), diff(change.field, change.before, change.after, proposal.action === "create"));
    const status = element("p");
    status.setAttribute("role", "status");
    const yes = button(proposal.action === "delete" ? "Apply deletion" : "Apply", () => decide(true), "primary");
    const no = button("Dismiss", () => decide(false));
    const buttons = element("div", undefined, "proposal-buttons");
    buttons.append(yes, no);
    card.append(heading, changes);
    if (proposal.preview) {
      const preview = proposal.preview;
      const note = element(
        "p",
        "After Apply: " +
          (signals[preview.signal] || preview.signal) +
          (preview.signal === "done"
            ? ""
            : " · " + (preview.warn ? "Warn from " + printable("warn", preview.warn) : "Default warning " + formatDefaultWarning(preview.warn_at, snapshot.timezone))),
        "proposal-preview",
      );
      card.append(note);
    }
    if (proposal.expires_at) card.append(element("p", "Review by " + display(proposal.expires_at) + ". Nothing is written until you apply.", "hint proposal-expiry"));
    card.append(buttons, status);
    $("agent-log").append(card);
    let expiryTimer;
    function retire(reason) {
      if (yes.disabled) return;
      const decisionFocused = [yes, no].includes(document.activeElement) || $("agent-decisions").contains(document.activeElement);
      clearTimeout(expiryTimer);
      buttons.remove();
      card.classList.add("retired");
      pending = null;
      onProposal(null);
      contexts();
      card.querySelectorAll(".proposal-preview,.proposal-expiry").forEach((el) => el.remove());
      status.textContent = reason;
      lock();
      if (!prompt.value) prompt.value = question;
      if (decisionFocused && dialog.open) prompt.focus();
    }
    pending = { scope: JSON.stringify(context()), retire, proposal, question };
    const footer = $("agent-decisions");
    const change = proposal.changes.find((c) => c.field === "due") || proposal.changes[0];
    footer.replaceChildren(
      element(
        "p",
        (proposal.action === "create" ? "New reminder · " : "") +
          (words[change.field] || change.field) +
          ": " +
          (proposal.action === "create" ? "" : printable(change.field, change.before) + " → ") +
          printable(change.field, change.after),
      ),
      button(proposal.action === "delete" ? "Apply deletion" : "Apply", () => decide(true), "primary"),
      button("Dismiss", () => decide(false)),
    );
    onProposal(proposal, decide);
    contexts();
    if (proposal.expires_at)
      expiryTimer = setTimeout(() => retire("This proposal expired. Ask again for a fresh proposal."), Math.max(0, Date.parse(proposal.expires_at) - Date.now()));
    lock();
    card.scrollIntoView({ block: "nearest" });
    yes.focus({ preventScroll: true });
    async function decide(apply) {
      if (yes.disabled) return;
      clearTimeout(expiryTimer);
      yes.disabled = no.disabled = true;
      $("agent-decisions")
        .querySelectorAll("button")
        .forEach((b) => (b.disabled = true));
      status.textContent = apply ? "Applying…" : "Dismissing…";
      try {
        const result = await api(route + "/decisions", "POST", { id: proposal.id, apply });
        buttons.remove();
        pending = null;
        onProposal(null);
        contexts();
        card.querySelectorAll(".proposal-preview,.proposal-expiry").forEach((el) => el.remove());
        const readback = result.item;
        let receipt = "Dismissed. The reminder stays as it was.";
        if (apply) {
          card.classList.add("receipt");
          if (result.warning) {
            receipt = result.warning;
          } else if (readback) {
            receipt = "Saved “" + readback.title + "” · " + signals[readback.signal] + " · read back from vault.";
            const saved = element("dl", undefined, "saved-fields");
            for (const { field } of proposal.changes) saved.append(element("dt", words[field] || field), element("dd", printable(field, readback[field] == null ? "" : String(readback[field]))));
            status.after(saved);
            const undo = button("Undo", async () => {
              undo.disabled = true;
              try {
                let restored = null;
                if (proposal.action === "create") await restore("DELETE", readback);
                else {
                  const patch = {};
                  for (const c of proposal.changes) {
                    if (c.field === "done") patch.done = c.before === "true";
                    else if (c.field !== "completed_at") patch[c.field] = c.before;
                  }
                  restored = await restore("PATCH", readback, patch);
                }
                onReadback(restored, { ...proposal, action: proposal.action === "create" ? "delete" : proposal.action }, "Change undone");
                undo.remove();
                card.classList.remove("receipt");
                card.classList.add("undone");
                card.querySelector("dl")?.remove();
                status.textContent = restored ? "Undone · read back from vault: " + proposal.changes.filter((c) => c.field !== "completed_at").map((c) => (words[c.field] || c.field) + " " + printable(c.field, restored[c.field] == null ? "" : String(restored[c.field]))).join(" · ") : "Undone · the new reminder moved to the vault trash.";
                saved.remove();
                remember("assistant", status.textContent);
                await refresh();
              } catch (err) {
                undo.disabled = false;
                status.textContent = err.status === 409 || err.status === 412 ? "The note changed after Apply, so Tact kept the newer version. Read the current view to compare." : err.message;
              }
            });
            undo.classList.add("undo");
            saved.after(undo);
          } else receipt = "Moved “" + proposal.title + "” to the vault trash.";
          onReadback(readback, proposal);
        } else card.classList.add("retired");
        status.textContent = receipt;
        remember("assistant", receipt);
        await refresh();
        lock();
        prompt.focus();
      } catch (err) {
        pending = null;
        onProposal(null);
        contexts();
        buttons.remove();
        card.classList.add("retired");
        card.querySelectorAll(".proposal-preview,.proposal-expiry").forEach((el) => el.remove());
        if (!prompt.value) prompt.value = question;
        await refresh();
        status.textContent = /expired/i.test(err.message)
          ? "This proposal expired. No change was applied. Ask again for a fresh proposal."
          : err.status === 409
            ? "This reminder changed after the proposal. Your question is preserved. Read the current view and ask again."
            : err.message;
        if (apply && !err.status) status.textContent = "Could not verify the result. Read the current reminder before applying another change.";
        const reread = button("Read current view", async () => {
          try {
            await refresh();
            await sync(true);
            const current = snapshot?.selected;
            const fields = current ? proposal.changes.map((c) => (words[c.field] || c.field) + ": " + printable(c.field, current[c.field] == null ? "" : String(current[c.field]))).join(" · ") : "";
            status.textContent += " View refreshed." + (fields ? " Now in vault: " + fields : "");
            reread.remove();
            prompt.focus();
          } catch (e) {
            setStatus(e.message);
          }
        });
        card.append(reread);
        reread.focus();
      } finally {
        lock();
      }
    }
  }
  async function send(event) {
    event?.preventDefault();
    const message = prompt.value.trim();
    if (!message || active || pending || !providers.value) return;
    const controller = new AbortController();
    active = controller;
    const provider = providers.value,
      name = providers.selectedOptions[0].textContent;
    lock();
    setStatus(name + " is reading the shared view…");
    try {
      await sync(true);
      if (controller.signal.aborted) throw new DOMException("Stopped", "AbortError");
      appendTurn("You", message, true);
      const response = await api(route + "/ask", "POST", { provider, prompt: message, history }, controller.signal);
      remember("user", message);
      remember("assistant", response.answer);
      appendTurn(name, response.answer);
      prompt.value = "";
      if (response.proposal) showProposal(response.proposal, message);
      if (response.navigate) {
        const go = button("Show " + response.navigate.view, () => {
          if (!dialog.classList.contains("docked")) dialog.close();
          navigate(response.navigate);
          go.remove();
        });
        $("agent-log").append(go);
      }
      setStatus("");
    } catch (err) {
      if (err.status === 502 || err.status === 503) $("agent-setup").hidden = false;
      setStatus(controller.signal.aborted ? "Stopped. You can edit your question and send it again." : err.message);
    } finally {
      if (active === controller) active = null;
      lock();
      if (!pending) prompt.focus();
    }
  }
  $("clear-selection").onclick = () => {
    select("");
    changed();
  };
  providers.onchange = () => {
    history = [];
    $("agent-log").replaceChildren();
    $("agent-welcome").hidden = false;
    $("agent-suggestions").hidden = false;
    setStatus("");
    contexts();
    lock();
  };
  $("provider-retry").onclick = (event) => open(event.currentTarget);
  $("agent-form").addEventListener("submit", send);
  prompt.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      $("agent-form").requestSubmit();
    }
  });
  $("agent-close").onclick = () => {
    try {
      sessionStorage.setItem("tact-agent-hidden", "true");
    } catch {
      /* Session storage may be unavailable. */
    }
    dialog.close();
  };
  $("agent-stop").onclick = () => active?.abort();
  dialog.addEventListener("close", () => {
    if (!dialog.open) active?.abort();
    $("ask-tact").setAttribute("aria-expanded", "false");
  });
  $("agent-suggestions").onclick = (event) => {
    const starter = event.target.closest("button[data-question]");
    if (starter) {
      prompt.value = starter.dataset.question;
      prompt.focus();
    }
  };
  $("inspect-context").addEventListener("toggle", () => {
    if ($("inspect-context").open) void sync(true).then(contexts, () => {});
  });
  $("copy-context").onclick = async () => {
    try {
      await navigator.clipboard.writeText($("context-json").textContent);
      setStatus("Snapshot copied.");
    } catch {
      setStatus("Select the snapshot to copy it.");
    }
  };
  $("copy-screen").onclick = async () => {
    try {
      await sync(true);
      await navigator.clipboard.writeText(command);
      setStatus("Command copied. It reads this tab's current view.");
    } catch (err) {
      setStatus(connected ? "Select and copy the command above." : err.message);
    }
  };
  const registry = navigator.modelContext;
  if (typeof registry?.registerTool === "function") {
    registry.registerTool({
      name: "get_screen",
      description: "Read this Tact tab’s current view, time and selected reminder.",
      inputSchema: { type: "object", properties: {}, additionalProperties: false },
      annotations: { readOnlyHint: true },
      execute: async () => ({ content: [{ type: "text", text: JSON.stringify(await sync(true)) }] }),
    });
  }
  return {
    open,
    changed,
    async ask(text, trigger) {
      await open(trigger);
      if (pending || active) {
        setStatus("Finish the current turn or proposal first. Your question is in the composer.");
        if (!prompt.value) prompt.value = text;
        return;
      }
      prompt.value = text;
      if (!$("agent-send").disabled) $("agent-form").requestSubmit();
      else prompt.focus();
    },
    async share(trigger) {
      await open(trigger);
      $("share-screen").open = true;
      $("copy-screen").focus();
    },
  };
}
