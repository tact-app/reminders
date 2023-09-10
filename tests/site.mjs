import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import path from "node:path";
import { createInterface } from "node:readline";
import { fileURLToPath } from "node:url";

const docs = fileURLToPath(new URL("../docs/", import.meta.url));

export async function checkSite(browser, temp) {
  const env = {
    ...process.env,
    DOCS_OUT: path.join(temp, "site"),
    SITE_URL: "https://pages.example/reminders/",
  };
  execFileSync(process.execPath, ["scripts/build.mjs"], { cwd: docs, env });
  const server = spawn(
    process.execPath,
    ["scripts/serve.mjs", "--port", "0", "--base", "/reminders/"],
    { cwd: docs, env, stdio: ["ignore", "pipe", "inherit"] },
  );
  const stopped = once(server, "exit");
  const lines = createInterface({ input: server.stdout });
  try {
    const [address] = await Promise.race([
      once(lines, "line"),
      stopped.then(() => {
        throw new Error("Site server exited before listening");
      }),
    ]);
    const base = /http:\/\/127\.0\.0\.1:\d+\/reminders\//.exec(address)?.[0];
    assert.ok(base, "static server reported its local URL");
    for (const width of [1440, 768, 390, 320]) {
      const page = await browser.newPage({
        viewport: { width: 1440, height: 900 },
        reducedMotion: "reduce",
      });
      page.setDefaultTimeout(5000);
      try {
        const errors = [];
        page.on("pageerror", (err) => errors.push(err.message));
        page.on("request", (req) => {
          const target = new URL(req.url());
          if (target.origin !== new URL(base).origin || target.pathname.startsWith("/api/")) {
            errors.push("unexpected request from the standalone example: " + target.href);
          }
        });
        page.on("response", (res) => {
          if (res.status() >= 400) errors.push(res.url() + " " + res.status());
        });
        await page.goto(base, { waitUntil: "networkidle" });
        await page.setViewportSize({ width, height: 900 });
        await page.evaluate(() => document.fonts.ready);
        const fits = () => page.evaluate(() => document.documentElement.scrollWidth === innerWidth);
        assert.ok(await fits(), "landing overflow on live resize to " + width);
        assert.ok(
          await page.locator(".stage-shell").evaluate((shell) => {
            const outer = shell.getBoundingClientRect();
            return outer.left >= 0 && outer.right <= innerWidth && [...shell.querySelectorAll(".ask, .week, .note-card")].every((part) => {
              const r = part.getBoundingClientRect();
              return r.left >= 0 && r.right <= innerWidth + 1;
            });
          }),
          "the live week and its note fit the page at " + width,
        );
        // Wednesday noon follows the service rules: soft approaching, hard open, past hard red, future upcoming.
        assert.deepEqual(
          await page.locator(".study-row").evaluateAll((rows) => rows.map((r) => r.dataset.id + ":" + r.dataset.signal)),
          ["cover:amber", "proofs:green", "files:green", "books:red", "workshop:upcoming"],
        );
        const capsMatch = await page.evaluate(() => {
          const swatch = document.createElement("i");
          document.body.append(swatch);
          const color = (token) => {
            swatch.style.color = "var(--" + token + ")";
            return getComputedStyle(swatch).color;
          };
          const ok = [...document.querySelectorAll(".study-row")].every((row) => {
            const cap = getComputedStyle(row.querySelector(".band"), "::after");
            const expected = row.dataset.signal === "red" ? "overdue" : row.dataset.signal === "upcoming" ? "upcoming" : "warn";
            return cap.backgroundColor === color(expected) || cap.backgroundImage.includes(color(expected).replace(/\s/g, " "));
          });
          swatch.remove();
          return ok;
        });
        assert.ok(capsMatch, "deadline caps use the shared signal tokens");
        const range = page.locator("#study-range");
        const preview = page.locator("#propose");
        assert.equal(await page.locator("#ask-selection").textContent(), "Choose cover stock");
        await preview.click();
        assert.equal(await page.locator(".study-row .demo-ghost").count(), 1);
        assert.equal(await page.locator("#prior-due").textContent(), "14 May");
        assert.equal(await page.locator("#proposed-due").textContent(), "15 May");
        assert.equal(await page.locator('.ticks [data-day="3"] .tick-load').textContent(), "3 → 2");
        assert.equal(await page.locator('.ticks [data-day="4"] .tick-load').textContent(), "0 → 1");
        assert.match(await page.locator("#note-code").textContent(), /due: 2026-05-14/);
        await page.getByRole("button", { name: "Dismiss", exact: true }).click();
        assert.equal(await page.locator(".study-row .demo-ghost").count(), 0);
        await preview.click();
        await page.getByRole("button", { name: "Apply to example" }).click();
        assert.match(await page.locator("#note-code").textContent(), /due: 2026-05-15/);
        assert.match(await page.locator("#decision").textContent(), /Saved in this example · Due 15 May/);
        assert.equal(await page.locator('.ticks [data-day="3"] .tick-load').textContent(), "2 due");
        await page.locator("[data-id=proofs]").click();
        assert.match(await page.locator("#note-code").textContent(), /due: 2026-05-14/);
        await page.locator("[data-id=files]").click();
        assert.match(await page.locator("#note-code").textContent(), /T15:00:00Z/);
        await page.locator("#reset-example").click();
        assert.equal(await range.inputValue(), "2");
        assert.match(await page.locator("#note-code").textContent(), /due: 2026-05-14/);
        await preview.click();
        await range.focus();
        await page.keyboard.press("End");
        assert.equal(await page.locator(".study-row .demo-ghost").count(), 0);
        assert.match(await page.locator("#decision").textContent(), /Day changed/);
        assert.equal(await range.getAttribute("aria-valuetext"), "Sunday, May 17");
        assert.equal(await page.locator("[data-id=files]").getAttribute("data-signal"), "red");
        assert.equal(await page.locator("[data-id=cover] .row-extra").textContent(), "Past due · Soft");
        await page.keyboard.press("Home");
        assert.equal(await page.locator("[data-id=proofs]").getAttribute("data-signal"), "upcoming");
        await page.locator("#run-external").click();
        assert.ok(await page.locator("#external-record").isVisible());
        assert.ok(await page.locator("#external-output").isVisible());
        assert.equal(await page.locator(".study-row[data-id=external]").count(), 1);
        await page.locator("#run-external").click();
        assert.ok(await page.locator("#external-empty").isVisible());
        assert.equal(await page.locator(".study-row[data-id=external]").count(), 0);
        const signal = page.locator("#signal-range");
        await signal.focus();
        await page.keyboard.press("End");
        assert.equal(await page.locator("#signal-state b").textContent(), "Overdue");
        await page.getByRole("radio", { name: "Soft deadline" }).check();
        assert.equal(await page.locator("#signal-state b").textContent(), "Past due · Soft");
        await signal.focus();
        await page.keyboard.press("Home");
        assert.equal(await page.locator("#signal-state b").textContent(), "Upcoming");
        assert.match(await signal.getAttribute("aria-valuetext"), /^Sunday 00:00 · Upcoming$/);
        if (width < 720) {
          const undersized = await page
            .locator(".masthead a:visible, main button:visible, main .btn:visible, main .ask-link:visible, .segmented label:visible, #study-range, #signal-range")
            .evaluateAll((elements) =>
              elements
                .filter((e) => {
                  const b = e.getBoundingClientRect();
                  return b.width < 44 || b.height < 44;
                })
                .map((e) => e.textContent.trim() || e.id),
            );
          assert.deepEqual(undersized, [], "small touch targets at " + width);
        }
        await page.getByRole("link", { name: "Use your agent" }).click();
        assert.ok(await page.getByRole("heading", { level: 1, name: "Agent access" }).isVisible());
        assert.ok(await fits());
        if (width < 720) {
          assert.ok(
            (await page.locator(".article h1").boundingBox()).y < 190,
            "article opening below navigation",
          );
          const firstAction = page.locator(".article p").filter({ hasText: /^Open Today/ });
          assert.match(await firstAction.textContent(), /Today.+Ask/);
          const decision = page.locator(".article p").filter({ hasText: /Dismiss keeps 15 May/ });
          const setup = page.getByRole("heading", { name: "Set up a local provider" });
          assert.ok((await firstAction.boundingBox()).y < 420);
          assert.ok((await decision.boundingBox()).y < (await setup.boundingBox()).y);
          await page.getByText("Browse guides", { exact: true }).click();
        }
        await page
          .getByRole("navigation", { name: "Guides" })
          .getByRole("link", { name: "Markdown and Obsidian" })
          .click();
        assert.ok(
          await page.getByRole("heading", { level: 1, name: "Markdown and Obsidian" }).isVisible(),
        );
        assert.ok(await fits());
        const raw = await page.getByRole("link", { name: "Read as Markdown" }).getAttribute("href");
        const response = await page.request.get(new URL(raw, page.url()).href);
        assert.match(await response.text(), /\[\^template\]: \[\[Reminder v1\]\]/);
        assert.deepEqual(errors, []);
      } finally {
        await page.close();
      }
    }
  } finally {
    lines.close();
    server.kill("SIGTERM");
    await stopped;
  }
  console.log(
    "Browser passed · static release site at /reminders/, live week signals and caps, Apply/Dismiss, selected note, external command, signal anatomy, guide navigation, raw Markdown and 320/390/768/1440 px layouts",
  );
}
