import assert from "node:assert/strict";
import path from "node:path";
import { mkdir, writeFile } from "node:fs/promises";

// Only the language model is replaced. The browser, native process protocol,
// screen registry, Markdown store, decisions and restart-safe CRUD remain real.
export async function fixtureProvider(dir) {
  const bin = path.join(dir, "provider-bin");
  await mkdir(bin);
  await writeFile(
    path.join(bin, "claude"),
    `#!${process.execPath}
let input=""; for await (const chunk of process.stdin) input+=chunk;
const {screen,prompt}=JSON.parse(input);
const selected=screen.selected;
const reply={answer:"Proposed updating the selected reminder.",action:"update",target_id:selected.id,view:"",fields:[{field:"description",value:prompt}]};
if(prompt==="Move the default warning with the deadline")reply.fields=[{field:"due",value:"2031-05-18"}];
console.log(JSON.stringify({type:"system",subtype:"init",tools:["StructuredOutput"],mcp_servers:[]}));
console.log(JSON.stringify({type:"result",subtype:"success",structured_output:reply}));
`,
    { mode: 0o700 },
  );
  return bin;
}
export async function checkAgent(browser, base) {
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    timezoneId: "Europe/Moscow",
    locale: "en-US",
  });
  // Chromium installations differ in native WebMCP support. Exercise the page
  // registration contract; stdio MCP is covered by a separate real-client test.
  await context.addInitScript(() => {
    const registry = new Map();
    Object.defineProperty(navigator, "modelContext", {
      configurable: true,
      value: { registerTool: (t) => registry.set(t.name, t) },
    });
    window.readTactScreen = async () =>
      JSON.parse(
        (await registry.get("get_screen").execute({})).content[0].text,
      );
  });
  const created = await fetch(base + "/api/reminders", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      title: "Check the opening night booking",
      description: "Initial note",
      due: "2031-05-17",
      start: "2020-01-01",
    }),
  });
  assert.equal(created.status, 201);
  const item = await created.json();
  const itemURL = base + "/api/reminders/" + item.id;
  const read = async () => await (await fetch(itemURL)).json();
  const first = await context.newPage(),
    other = await context.newPage();
  first.setDefaultTimeout(6000);
  try {
    await first.goto(base + "?reminder=" + item.id + "#stack");
    await other.goto(base + "#timeline");
    await first.locator(".row-main").first().waitFor();
    await other.locator(".event-btn").first().waitFor();
    const selected = await first.evaluate(() => window.readTactScreen());
    const separate = await other.evaluate(() => window.readTactScreen());
    assert.equal(selected.selected.id, item.id);
    assert.equal(separate.selected, null);
    assert.equal(selected.view, "stack");
    assert.equal(separate.view, "timeline");
    const precise = await first.evaluate(async () => {
      const { formatMoment } = await import("/assets/dates.js");
      return [
        "2026-12-02T10:00:05Z",
        "2026-12-02T10:00:55Z",
        "2026-11-01T01:30:00-04:00",
        "2026-11-01T01:30:00-05:00",
        "2026-12-02T10:00:00.000000001Z",
      ].map((v) => formatMoment(v, "America/New_York", "medium", true));
    });
    assert.notEqual(precise[0], precise[1]);
    assert.notEqual(precise[2], precise[3]);
    assert.match(precise[4], /000000001/);
    const defaults = await first.evaluate(async () => {
      const { formatDefaultWarning } = await import("/assets/dates.js");
      return [
        formatDefaultWarning("2026-12-01T15:00:00Z", "Asia/Tokyo"),
        formatDefaultWarning("2026-12-01T15:30:00Z", "Asia/Tokyo"),
        formatDefaultWarning("2026-12-01T15:00:00.000000001Z", "Asia/Tokyo"),
      ];
    });
    assert.equal(defaults[0], "Dec 2, 2026");
    assert.match(defaults[1], /12:30:00 AM.*Asia\/Tokyo/);
    assert.match(defaults[2], /000000001.*Asia\/Tokyo/);
    await first.locator("#ask-tact").click();
    await first.waitForFunction(
      () => !document.querySelector("#agent-send").disabled,
    );
    await first.locator("#agent-provider").selectOption("claude");
    const propose = async (text) => {
      await first.locator("#agent-prompt").fill(text);
      const turn = first.waitForResponse((r) => r.url().endsWith("/ask"));
      await first.locator("#agent-send").click();
      const response = await turn;
      assert.equal(response.status(), 200, await response.text());
      await first.locator("#agent-panel button.primary").filter({ hasText: /^Apply$/ }).filter({ visible: true }).last().waitFor();
      return first.locator(".proposal").last();
    };
    // Phones decide in the pinned footer; the docked desktop panel decides in the card.
    const decide = (name) => first.locator("#agent-panel button").filter({ hasText: new RegExp("^" + name + "$") }).filter({ visible: true }).last().click();
    let card = await propose("Use the stage entrance");
    assert.match(await card.locator(".proposal-expiry").innerText(), /UTC/);
    assert.equal(
      await first
        .locator("#agent-selection")
        .innerText()
        .then((t) => t.includes("Check the opening night booking")),
      true,
    );
    assert.equal(await first.locator("#agent-decisions").isVisible(), true);
    assert.ok(await first.locator("#agent-decisions .primary").isVisible(), "mobile decision stays visible outside the transcript");
    assert.equal((await read()).description, "Initial note");
    await decide("Dismiss");
    await card.getByText(/Dismissed/).waitFor();
    await first.waitForFunction(
      () => document.activeElement.id === "agent-prompt",
    );
    assert.equal((await read()).description, "Initial note");
    card = await propose("Move the default warning with the deadline");
    assert.match(
      await card.locator(".proposal-preview").innerText(),
      /Default warning May 18, 2031$/,
    );
    await decide("Dismiss");
    await card.getByText(/Dismissed/).waitFor();
    card = await propose("Use the side entrance");
    await decide("Apply");
    await card.getByText(/Saved/).waitFor();
    await first.waitForFunction(
      () => document.activeElement.id === "agent-prompt",
    );
    assert.equal(
      await card.locator(".saved-fields dd").first().innerText(),
      "Use the side entrance",
    );
    let current = await read();
    assert.equal(current.description, "Use the side entrance");
    // Undo restores the previous value through the same revision-checked API.
    await card.getByRole("button", { name: "Undo", exact: true }).click();
    await card.getByText(/^Undone/).waitFor();
    current = await read();
    assert.equal(current.description, "Initial note");
    card = await propose("Use the front entrance");
    const edited = await fetch(itemURL, {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        "If-Match": JSON.stringify(current.revision),
      },
      body: JSON.stringify({ description: "Changed in another client" }),
    });
    assert.equal(edited.status, 200);
    await decide("Apply");
    await card.getByRole("button", { name: "Read current view" }).waitFor();
    assert.equal((await read()).description, "Changed in another client");

    // Keep the server clock real. Expiry of a focused browser decision must
    // restore the composer without waiting five minutes in acceptance tests.
    for (const width of [390, 1440]) {
      await first.setViewportSize({ width, height: 844 });
      await first.route("**/ask", async (route) => {
        const res = await route.fetch();
        const data = await res.json();
        data.proposal.expires_at = new Date(Date.now() + 500).toISOString();
        await route.fulfill({ response: res, json: data });
      });
      const expires = await propose("Check the expiry focus");
      await first.locator("#agent-panel button.primary").filter({ hasText: /^Apply$/ }).filter({ visible: true }).last().focus();
      await expires.getByText(/proposal expired/i).waitFor();
      await first.waitForFunction(
        () => document.activeElement.id === "agent-prompt",
      );
      await first.unroute("**/ask");
    }
    await first.setViewportSize({ width: 1440, height: 900 });
    card = await propose("New idea for the first booking");
    await first
      .locator(".row-main")
      .filter({ hasText: "Bindery visit" })
      .focus();
    await first.keyboard.press("Enter");
    await card.getByText(/view changed/i).waitFor();
    assert.equal(
      await card.getByRole("button", { name: "Apply", exact: true }).count(),
      0,
    );
    assert.equal(await first.locator("#agent-send").isDisabled(), false);
    assert.match(
      await first.locator("#agent-selection").innerText(),
      /Bindery visit/,
    );
    assert.ok(await first.locator("#editor").isVisible(), "title opens editor while dock is open");
    await first.locator("#cancel").click();
    await first.locator("#agent-close").click();
    await first.setViewportSize({ width: 390, height: 844 });
    await first.getByRole("link", { name: "Gantt", exact: true }).click();
    const scroller = first.locator(".chart-scroll");
    await scroller.waitFor();
    const chartInset = await scroller.evaluate((el) => {
      const corner = el.querySelector(".gantt-axisgrid > span:first-child");
      return (
        el.querySelector(".gantt-axis").getBoundingClientRect().left -
        corner.getBoundingClientRect().left
      );
    });
    await scroller.evaluate((el) => {
      el.scrollLeft = el.scrollWidth;
    });
    const isPinned = await scroller.evaluate((el) => {
      const bounds = el.getBoundingClientRect(),
        label = el.querySelector(".gantt-label").getBoundingClientRect();
      return (
        el.scrollLeft > 0 &&
        label.left >= bounds.left - 2 &&
        label.right < bounds.right
      );
    });
    assert.ok(
      isPinned,
      "Gantt row identity remains visible at the far end of the phone chart",
    );
    const gutterCovered = await scroller.evaluate((el, inset) => {
      const corner = el.querySelector(".gantt-axisgrid > span:first-child");
      const bounds = corner.getBoundingClientRect();
      const y = bounds.top + bounds.height / 2;
      return [1, 4, 7].every((px) =>
        corner.contains(document.elementFromPoint(bounds.left + inset - px, y)),
      );
    }, chartInset);
    assert.ok(
      gutterCovered,
      "Scrolled date labels remain behind the frozen gutter",
    );
  } finally {
    const saved = await read();
    await fetch(itemURL, {
      method: "DELETE",
      headers: { "If-Match": JSON.stringify(saved.revision) },
    });
    await context.close();
  }
  console.log(
    "Browser passed · tab-isolated screen and WebMCP registration, assistant Apply, Undo, Dismiss and conflict with a second writer",
  );
}
