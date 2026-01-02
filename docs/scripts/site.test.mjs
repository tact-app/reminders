import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { cp, mkdtemp, readFile, readdir, rm, stat } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const docs = fileURLToPath(new URL("../", import.meta.url));
async function* files(dir) {
  for (const file of await readdir(dir, { withFileTypes: true })) {
    const target = path.join(dir, file.name);
    if (file.isDirectory()) yield* files(target);
    else yield target;
  }
}
for (const base of ["https://pages.example/", "https://pages.example/reminders/"]) {
  test("exports working page, source and asset links under " + base, async () => {
    const out = await mkdtemp(path.join(os.tmpdir(), "tact-docs-"));
    try {
      execFileSync(process.execPath, ["scripts/build.mjs"], {
        cwd: docs,
        env: { ...process.env, DOCS_OUT: out, SITE_URL: base },
      });
      const origin = new URL(base);
      let pages = 0;
      async function check(address, link) {
        const url = new URL(link.replaceAll("&amp;", "&"), address);
        if (url.origin !== origin.origin) return;
        assert.ok(url.pathname.startsWith(origin.pathname), "escaped project path: " + url);
        let target = path.join(out, decodeURIComponent(url.pathname.slice(origin.pathname.length)));
        if ((await stat(target)).isDirectory()) target = path.join(target, "index.html");
        const bytes = await readFile(target);
        if (url.hash)
          assert.ok(
            bytes.toString().includes('id="' + url.hash.slice(1) + '"') || (target.endsWith(".md") && [...bytes.toString().matchAll(/^#{1,6}\s+(.+)$/gm)].some(([,heading]) => heading.toLowerCase().replace(/[^a-z0-9]+/g,"-").replace(/^-|-$/g,"") === url.hash.slice(1))),
            "missing fragment: " + url,
          );
        return bytes;
      }
      for await (const filename of files(out)) {
        const name = path.relative(out, filename);
        const address = new URL(name, base);
        if (name.endsWith(".html")) {
          pages++;
          const html = await readFile(filename, "utf8");
          assert.equal((html.match(/<h1[ >]/g) || []).length, 1, name);
          // the 404 page answers at any path, so it names the home page
          const canonical = name === "404.html" ? base : address.href.replace(/index\.html$/, "");
          assert.ok(html.includes('<link rel="canonical" href="' + canonical + '">'), name);
          for (const match of html.matchAll(/(?:href|src)="([^"]+)"/g))
            await check(address, match[1]);
          const og = /property="og:image" content="([^"]+)"/.exec(html);
          const img = await check(address, og[1]);
          assert.ok(img.length <= 2 * 1024 * 1024);
          for (const [key, offset, expected] of [["width", 16, 2400], ["height", 20, 1260]]) {
            assert.equal(img.readUInt32BE(offset), expected);
            assert.ok(html.includes(`property="og:image:${key}" content="${expected}"`), name);
          }
          assert.ok(html.includes('assets/icon.svg"'), name);
        } else if (name.endsWith(".css")) {
          const css = await readFile(filename, "utf8");
          for (const match of css.matchAll(/url\(([^)]+)\)/g)) await check(address, match[1]);
        } else if (name.endsWith(".md")) {
          const markdown = await readFile(filename, "utf8");
          // a release note links site-relative paths: from the site's base
          for (const match of markdown.matchAll(/\[[^\]]+\]\(([^\s)]+)\)/g))
            await check(address, /^\/(?!\/)/.test(match[1]) ? base + match[1].slice(1) : match[1]);
        }
      }
      // the landing, five guides, a page per stable release note, the
      // changelog index and the 404 page
      const notes = (await readdir(path.join(docs, "content", "changelog")).catch(() => [])).filter((f) => /^v\d+\.\d+\.\d+\.md$/.test(f));
      assert.equal(pages, 1 + 5 + notes.length + 2);
    } finally {
      await rm(out, { recursive: true, force: true });
    }
  });
}

// Before the first release commit there is no note: the site still builds,
// changelog/ answers and nothing links a release.
test("builds without release notes", async () => {
  const tmp = await mkdtemp(path.join(os.tmpdir(), "tact-docs-empty-"));
  try {
    const copy = path.join(tmp, "docs");
    for (const dir of ["scripts", "src", "public", "content"])
      await cp(path.join(docs, dir), path.join(copy, dir), { recursive: true });
    await cp(path.join(docs, "../internal/web/static/assets"), path.join(tmp, "internal/web/static/assets"), { recursive: true });
    await rm(path.join(copy, "content", "changelog"), { recursive: true, force: true });
    execFileSync(process.execPath, ["scripts/build.mjs"], { cwd: copy, env: { ...process.env, DOCS_OUT: path.join(tmp, "out") } });
    const index = await readFile(path.join(tmp, "out", "changelog", "index.html"), "utf8");
    assert.match(index, /No release yet/);
    assert.doesNotMatch(await readFile(path.join(tmp, "out", "index.html"), "utf8"), /changelog\/v\d/);
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
});
