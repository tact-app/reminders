import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";
import { checkAgent, fixtureProvider } from "./agent.mjs";
import { checkSite } from "./site.mjs";

const root = fileURLToPath(new URL("../", import.meta.url));
const vault = await mkdtemp(path.join(os.tmpdir(), "tact-browser-"));
const notes = path.join(vault, "Reminders");
// make go-build writes both binaries into bin/<os>/<arch>, as `uname` names them
const machine = { x64: "x86_64", arm64: "arm64" }[process.arch] || process.arch;
const binary = process.env.REMINDERS_BIN || path.join(root, "bin", process.platform, machine, "reminders");
const witness = randomUUID();
const date = (days) => new Date(Date.now() + days * 86400000).toISOString().slice(0, 10);
await mkdir(notes);
await writeFile(
  path.join(notes, "Later.md"),
  `---
uid: ${witness}
tags: [type/reminder]
start: ${date(7)}
due: ${date(10)}
---
# Bindery visit

[^template]: [[Reminder v1]]
`,
);
await writeFile(
  path.join(notes, "Needs a due date.md"),
  "---\ntags: [type/reminder]\n---\n# Missing fields\n\n[^template]: [[Reminder v1]]\n",
);
const providerDir=await fixtureProvider(vault);
let base;
const child = spawn(binary, ["--vault", vault, "--listen", "127.0.0.1:0"], {
  stdio: ["ignore", "pipe", "pipe"],
  env: {
    ...process.env,
    PATH: providerDir + path.delimiter + process.env.PATH,
    TZ: "UTC",
    XDG_CONFIG_HOME: path.join(vault, "config"),
    XDG_DATA_HOME: path.join(vault, "data"),
  },
});
let log = "",
  spawnFailure;
child.stdout.on("data", (chunk) => (log += chunk));
child.stderr.on("data", (chunk) => (log += chunk));
child.on("error", (err) => {
  spawnFailure = err;
});
const stopped = new Promise((resolve) => child.once("close", resolve));
let browser;
async function readList() {
  const response = await fetch(base + "/api/reminders?view=stack");
  assert.equal(response.status, 200);
  return response.json();
}
async function eventually(check, label) {
  let last;
  for (let attempt = 0; attempt < 120; attempt++) {
    try {
      const value = await check();
      if (value) return value;
    } catch (err) {
      last = err;
    }
    if (spawnFailure || child.exitCode !== null)
      throw new Error("Service did not stay running: " + (spawnFailure || log));
    await delay(75);
  }
  throw new Error("Timed out waiting for " + label + (last ? ": " + last.message : ""));
}
const target = "Review page proofs";
const getItem = async () => (await readList()).reminders.find((r) => r.id !== witness);
const evidence = process.env.TACT_BROWSER_EVIDENCE;
try {
  base = await eventually(
    () => /listening on (http:\/\/127\.0\.0\.1:\d+)\//.exec(log)?.[1],
    "an ephemeral service port",
  );
  await eventually(
    async () => (await readList()).reminders.some((r) => r.id === witness),
    "the disposable vault",
  );
  browser = await chromium.launch({
    headless: true,
    ...(process.env.CHROME ? { executablePath: process.env.CHROME } : {}),
  });
  await checkSite(browser, vault);
  await checkAgent(browser,base);
  const context = await browser.newContext({
    viewport: { width: 1240, height: 900 },
    timezoneId: "UTC",
    locale: "en-US",
  });
  const page = await context.newPage();
  page.setDefaultTimeout(7500);
  const errors = [];
  const banners = [];
  page.on("pageerror", (err) => errors.push(err.message));
  // The OS banner is the only replaced boundary. Record calls without alerting a desktop user.
  await page.exposeFunction("recordBanner", (...args) => banners.push(args));
  await page.addInitScript(() => {
    window.Notification = class {
      static permission = "default";
      static requestPermission() {
        this.permission = "granted";
        sessionStorage.setItem("grant-test-notices", "yes");
        return Promise.resolve("granted");
      }
      constructor(title, options) {
        window.recordBanner(title, options);
      }
    };
    if (sessionStorage.getItem("grant-test-notices") === "yes")
      window.Notification.permission = "granted";
  });
  await page.goto(base);
  await page.getByText("Nothing active today").waitFor();
  await page.locator("#diagnostics summary").click();
  assert.match(await page.locator("#diagnostics ul").textContent(), /Needs a due date/);
  // Esc keeps an unsaved draft; reopening restores it until it is discarded.
  await page.getByRole("button", { name: "New reminder", exact: true }).click();
  await page.getByLabel("Title", { exact: true }).fill("Unsaved idea");
  await page.keyboard.press("Escape");
  await page.locator("#editor").waitFor({ state: "hidden" });
  await page.getByRole("button", { name: "New reminder", exact: true }).click();
  assert.equal(await page.locator("#title").inputValue(), "Unsaved idea");
  await page.getByRole("button", { name: "Discard draft" }).click();
  assert.equal(await page.locator("#title").inputValue(), "");
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await page.getByRole("button", { name: "New reminder", exact: true }).click();
  assert.equal(await page.locator("#title").inputValue(), "");
  await page.getByLabel("Title", { exact: true }).fill(target);
  await page.getByLabel("Description").fill("Check the cover.");
  await page.getByLabel("Start", { exact: true }).fill(date(-2));
  await page.getByLabel("Warn from").fill(date(-1));
  await page.getByLabel("Due", { exact: true }).fill(date(2));
  await page.getByRole("button", { name: "Create reminder" }).click();
  await page.locator(".row-main").filter({ hasText: target }).waitFor();
  const original = await getItem();
  assert.equal(original.signal, "amber");
  assert.ok(original.notification);
  await page.locator("#notices summary").click();
  const note = path.join(
    notes,
    (await readdir(notes)).find((name) => name.includes(original.id)),
  );
  const noticeButton = page.locator("#notice-rows").getByRole("button", { name: "Snooze…" });
  async function focusRefresh() {
    const reply = page.waitForResponse((resp) => resp.url().endsWith("/api/notifications"));
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    await reply;
    await page.waitForFunction(
      () => document.querySelector("#board").getAttribute("aria-busy") === "false",
    );
  }
  await noticeButton.focus();
  await focusRefresh();
  assert.ok(
    await noticeButton.evaluate((el) => el === document.activeElement),
    "an unchanged poll displaced focus",
  );
  await writeFile(
    note,
    (await readFile(note, "utf8")).replace("---\n", "---\ncustom-note-field: retained\n"),
  );
  await focusRefresh();
  assert.ok(
    await noticeButton.evaluate((el) => el === document.activeElement),
    "a changed revision displaced focus",
  );
  await page.getByRole("button", { name: "Enable browser notices" }).click();
  await eventually(() => banners.length === 1, "one browser notification");
  await page.reload();
  await page.locator(".row-main").filter({ hasText: target }).waitFor();
  assert.equal(banners.length, 1, "reload repeated the same notification");
  await page.locator("#notices summary").click();
  await page.locator("#notice-rows").getByRole("button", { name: "Snooze…" }).click();
  const later = new Date(Date.now() + 7200000).toISOString().slice(0, 16);
  await page.getByLabel("Quiet until").fill(later);
  await page.getByRole("button", { name: "Snooze", exact: true }).click();
  await page.getByText("No notices are due.").waitFor();
  assert.ok(
    await page.locator("#notices summary").evaluate((el) => el === document.activeElement),
    "removing a notice lost keyboard focus",
  );
  const snoozed = await getItem();
  assert.ok(snoozed.snoozed_until);
  assert.equal(snoozed.due, original.due);
  assert.ok(snoozed.active);
  const sleepNote = await readFile(note, "utf8");
  const earlier = date(-1) + "T12:00:00Z";
  await writeFile(note, sleepNote.replace(snoozed.snoozed_until, earlier));
  await focusRefresh();
  assert.doesNotMatch(await page.locator(".row .item-meta").innerText(), /Quiet until/, "an expired snooze still appeared in the row");
  await page.locator("#notice-rows").getByRole("button", { name: "Snooze…" }).click();
  await page.getByLabel("Quiet until").fill(later);
  await page.getByRole("button", { name: "Snooze", exact: true }).click();
  await page.getByText("No notices are due.").waitFor();
  await page.locator(".row-main").filter({ hasText: target }).click();
  await page.getByRole("button", { name: "Change snooze…" }).click();
  await page.getByRole("button", { name: "Clear snooze" }).click();
  await eventually(async () => !(await getItem()).snoozed_until, "cleared snooze");
  await page.locator("#edit-snooze").click();
  await page.getByLabel("Quiet until").fill(later);
  await page.getByRole("button", { name: "Snooze", exact: true }).click();
  await eventually(async () => Boolean((await getItem()).snoozed_until), "new snooze");
  await page.locator("#snoozer").waitFor({ state: "hidden" });
  await page.waitForFunction(
    () => document.querySelector("#board").getAttribute("aria-busy") === "false",
  );
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  const origin = page.locator(".row-main").filter({ hasText: target });
  await page.locator("#editor").waitFor({ state: "hidden" });
  await eventually(
    () => origin.evaluate((el) => el === document.activeElement),
    "closing an editor after a nested snooze to return keyboard focus",
  );
  await origin.press("Enter");
  await page.getByLabel("Title", { exact: true }).fill("Save my draft");
  assert.equal(await page.locator("#title").inputValue(), "Save my draft");
  await writeFile(
    note,
    (await readFile(note, "utf8")).replace("Check the cover.", "Check the entire proof."),
  );
  await page.getByRole("button", { name: "Save changes" }).click();
  await page.getByRole("button", { name: "Reload saved version" }).waitFor();
  assert.equal(await page.locator("#title").inputValue(), "Save my draft");
  await page.getByRole("button", { name: "Reload saved version" }).click();
  await eventually(
    async () => (await page.getByLabel("Description").inputValue()) === "Check the entire proof.",
    "fresh note in editor",
  );
  await page.getByLabel("Title", { exact: true }).fill("Final proofs");
  await page.getByLabel("Due", { exact: true }).fill(date(3));
  await page.getByRole("button", { name: "Save changes" }).click();
  await page.locator(".row-main").filter({ hasText: "Final proofs" }).waitFor();
  const updated = await getItem();
  assert.equal(updated.id, original.id);
  assert.equal(updated.snoozed_until, undefined);
  await page.locator(".completion").first().click();
  await page.getByText("Nothing active today").waitFor();
  await page.getByRole("link", { name: "Stack", exact: true }).click();
  await page.getByRole("button", { name: "Reopen Final proofs", exact: true }).click();
  await eventually(async () => !(await getItem()).done, "reopened reminder");
  await page.getByRole("link", { name: "Timeline", exact: true }).click();
  await page.locator(".event-btn").filter({ hasText: "Final proofs" }).first().waitFor();
  assert.deepEqual(
    await page
      .locator(".event-btn")
      .filter({ hasText: "Final proofs" })
      .locator(".event-kind")
      .allTextContents(),
    ["Start", "Warning", "Due"],
  );
  await page.getByRole("link", { name: "Gantt", exact: true }).click();
  await page.locator(".gantt-bar").first().waitFor();
  const bounds = await page.locator(".gantt-bar").evaluateAll((rows) =>
    rows.map((el) => {
      const r = el.getBoundingClientRect();
      return { left: r.left, width: r.width };
    }),
  );
  assert.equal(bounds.length, 2);
  assert.ok(bounds[0].left < bounds[1].left);
  assert.ok(bounds[0].width > bounds[1].width);
  await page.getByRole("radio", { name: "Next 14 days" }).check();
  assert.equal(await page.locator(".gantt-bar").count(), 2);
  if (evidence) {
    await mkdir(evidence, { recursive: true });
    await page.screenshot({ path: path.join(evidence, "hub-gantt.png") });
  }
  await page.setViewportSize({ width: 390, height: 844 });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
  await page.locator(".gantt-row").filter({ hasText: "Final proofs" }).click();
  assert.equal(
    await page.locator("#editor").evaluate((el) => el.scrollWidth > el.clientWidth),
    false,
  );
  if (evidence) await page.screenshot({ path: path.join(evidence, "hub-mobile-editor.png") });
  await page.getByRole("button", { name: "Delete…" }).click();
  await page.getByRole("button", { name: "Keep reminder" }).click();
  assert.equal((await getItem()).id, original.id);
  await page.getByRole("button", { name: "Delete…" }).click();
  await page.getByRole("button", { name: "Delete reminder", exact: true }).click();
  await eventually(async () => !(await getItem()), "delete from private test vault");
  assert.ok((await readdir(path.join(vault, ".trash"))).some((name) => name.includes(original.id)));
  await page.locator(".gantt-row").filter({ hasText: "Bindery visit" }).click();
  await page.getByLabel("Title", { exact: true }).fill("Draft in another editor");
  const witnessNote = path.join(notes, "Later.md");
  await writeFile(
    witnessNote,
    (await readFile(witnessNote, "utf8")).replace("Bindery visit", "Updated outside"),
  );
  await page.getByRole("button", { name: "Save changes" }).click();
  await page.getByRole("button", { name: "Reload saved version" }).waitFor();
  await rm(witnessNote);
  await page.getByRole("button", { name: "Reload saved version" }).click();
  await eventually(
    async () => /not found/i.test(await page.locator("#editor-error").innerText()),
    "deleted reminder warning",
  );
  assert.equal(await page.locator("#title").inputValue(), "Draft in another editor");
  assert.deepEqual(errors, []);
  console.log(
    "Browser passed · Today, Stack, Timeline, Gantt, note conflict, diagnostics, editor drafts, create/edit/delete, complete/reopen, snooze, banner deduplication, keyboard focus, 404 recovery, desktop and mobile",
  );
} finally {
  if (browser) await browser.close();
  if (!spawnFailure && child.exitCode === null) child.kill("SIGTERM");
  await stopped;
  await rm(vault, { recursive: true, force: true });
}
