import { fileURLToPath } from "node:url";
const { chromium } = await import(process.env.PLAYWRIGHT_CORE || "playwright-core");
const browser = await chromium.launch({
  ...(process.env.CHROME ? { executablePath: process.env.CHROME } : {}),
  headless: true,
});
try {
  const page = await browser.newPage({
    viewport: { width: 1200, height: 630 },
    deviceScaleFactor: 1,
  });
  await page.goto(process.argv[2] || "http://127.0.0.1:4173/", { waitUntil: "networkidle" });
  await page.evaluate(() => document.fonts.ready);
  await page.addStyleTag({
    content: `
    .masthead{margin-top:16px;min-height:49px}.masthead nav,.hero .actions,.reset,.time-control,.source-section,.guide-index,.foot,.week-summary,.proposal-trigger{display:none}
    .masthead:after{content:"v0.1.0";font:500 14px var(--mono);color:var(--muted);padding-right:12px}
    .hero{padding-block:20px 15px;display:grid;grid-template-columns:1.25fr 1fr;align-items:center;gap:40px;text-align:left}
    .hero h1{font-size:53px}.hero>p{font-size:17px;margin:0}.sample-header{padding-block:7px}
    .week,.ask{padding-block:10px}.study-row{min-height:48px}.sample{border-radius:10px}.study-row:not(:first-child),.sample-hint,.agent-guide-link{display:none}.ask .answer{font-size:12px;line-height:1.5;margin-top:12px}
  `,
  });
  await page.locator(".ask .answer").evaluate(el => el.textContent="Move the flexible deadline to Friday. Both hard deadlines stay on Thursday.");
  await page.screenshot({ path: fileURLToPath(new URL("../public/og.png", import.meta.url)) });
} finally {
  await browser.close();
}
