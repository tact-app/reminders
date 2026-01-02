// Renders docs/public/thumb.png, the 2400 × 1260 social preview, from the live
// landing: the headline over the scripted week with the agent's proposal on
// it. Usage: node docs/scripts/social-preview.mjs [http://127.0.0.1:4173/]
// PLAYWRIGHT_CORE names playwright-core's entry (tests/node_modules has one);
// CHROME names a system Chromium.
import { fileURLToPath } from "node:url";
const core = process.env.PLAYWRIGHT_CORE || fileURLToPath(new URL("../../tests/node_modules/playwright-core/index.mjs", import.meta.url));
const { chromium } = await import(core);
const browser = await chromium.launch({
  ...(process.env.CHROME ? { executablePath: process.env.CHROME } : {}),
  headless: true,
  args: ["--disable-gpu", "--force-color-profile=srgb"],
});
try {
  // laid out at 1440 px, the width the landing is designed for, and scaled
  // up to 2400 × 1260
  const page = await browser.newPage({
    viewport: { width: 1440, height: 756 },
    deviceScaleFactor: 2400 / 1440,
    reducedMotion: "reduce",
  });
  await page.goto(process.argv[2] || "http://127.0.0.1:4173/", { waitUntil: "networkidle" });
  await page.evaluate(() => document.fonts.ready);
  await page.addStyleTag({
    content: `
    .masthead nav, .hero-actions, .hero-sub, .stage-chrome .chrome-note, .ask-link, #mobile-cue { display: none !important; }
    .hero { padding-top: 0 !important; }
    .hero-copy { padding-top: 22px !important; padding-bottom: 0 !important; }
    .release-pill { margin-bottom: 14px !important; }
    #hero-title { font-size: 64px !important; margin-bottom: 26px !important; }
    .stage-wrap { margin-top: 0 !important; }
  `,
  });
  // the agent's proposal: a dashed band moves the flexible deadline off Thursday
  await page.locator("#propose").click();
  await page.locator("#proposal").waitFor({ state: "visible" });
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ animations: "disabled", path: fileURLToPath(new URL("../public/thumb.png", import.meta.url)) });
} finally {
  await browser.close();
}
