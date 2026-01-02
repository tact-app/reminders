import { cp, mkdir, rm, readdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { discovery } from "./discovery.mjs";
import { renderSample } from "../src/sample.mjs";
import { fileURLToPath } from "node:url";

const docs = fileURLToPath(new URL("../", import.meta.url));
const dist = path.resolve(process.env.DOCS_OUT || path.join(docs, "dist"));
// The public origin is derived at build time: cd.docs.yml passes the GitHub
// Pages URL as SITE_URL, so a domain change needs no edits here. A static
// export without it would ship a stale origin in canonical and OG tags.
if (process.env.TARGET === "static" && !process.env.SITE_URL)
  throw new Error("SITE_URL is required for a static export, e.g. SITE_URL=https://reminders.octolab.org/");
const site = new URL(process.env.SITE_URL || "https://reminders.octolab.org/");
if (!site.pathname.endsWith("/")) site.pathname += "/";
if (!["http:", "https:"].includes(site.protocol) || site.search || site.hash)
  throw new Error("SITE_URL must be an HTTP(S) site directory");

// Every stable note in content/changelog/ becomes a page, the newest first: a
// release can't ship without the page its GitHub release and catalog link to.
// A prerelease note (vX.Y.Z-rcN) stays off the site.
const semver = (name) => name.slice(1).split(".").map(Number);
const releases = (await readdir(path.join(docs, "content", "changelog")).catch(() => []))
  .filter((file) => /^v\d+\.\d+\.\d+\.md$/.test(file))
  .map((file) => file.slice(0, -3))
  .sort((a, b) => {
    const [x, y] = [semver(a), semver(b)];
    return y[0] - x[0] || y[1] - x[1] || y[2] - x[2];
  });
const pages = [
  ["quickstart", "Quick start"],
  ["windows", "Windows and signals"],
  ["markdown", "Markdown and Obsidian"],
  ["agents", "Agent access"],
  ["apple", "Apple migration"],
  ...releases.map((version) => ["changelog/" + version, "Release notes " + version]),
];
const escape = (source) =>
  source
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
const discoveryFiles = discovery(site, dist);
const sources = new Map();
const logo = '<span class="logo" aria-hidden="true"><i></i><i></i><i></i></span>Tact Reminders';
// The 404 page answers at any depth and links from the site root.
function pageFrame(route, title, description, body, base) {
  const root = base || (route ? "../".repeat(route.split("/").length) : "./");
  const address = new URL(route && !base ? route + "/" : ".", site);
  const fullTitle = route
    ? title + " · Tact Reminders"
    : "Tact Reminders · Local Markdown reminders for your agents";
  return `<!doctype html>
<html lang="en" data-theme="dark"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="dark"><meta name="theme-color" content="#07080b">
<title>${escape(fullTitle)}</title><meta name="description" content="${escape(description)}"><link rel="canonical" href="${escape(address.href)}">
<meta property="og:type" content="website"><meta property="og:title" content="${escape(fullTitle)}"><meta property="og:description" content="${escape(description)}"><meta property="og:url" content="${escape(address.href)}">
<meta property="og:image" content="${escape(new URL("assets/thumb.png", site).href)}"><meta property="og:image:width" content="2400"><meta property="og:image:height" content="1260"><meta property="og:image:alt" content="Tact Reminders with a sample working window chart.">
<meta name="twitter:card" content="summary_large_image"><link rel="icon" type="image/svg+xml" href="${root}assets/icon.svg">
<link rel="stylesheet" href="${root}assets/identity.css"><link rel="stylesheet" href="${root}assets/site.css">
${base ? '<meta name="robots" content="noindex">' : discoveryFiles.metadata(route, title, description)}
${route ? "" : '<script type="module" src="./assets/study.js"></script>'}
<script type="module" src="${root}assets/guide.js"></script>
</head><body><a class="skip" href="#main">Skip to content</a>
<header class="masthead"><div class="wrap masthead-inner"><a class="brand" href="${root}">${logo}</a><nav aria-label="Site"><a href="${root}#product">Product</a><a href="${root}#agents">Agents</a><a class="guides-link" href="${root}quickstart/"${route ? ' aria-current="page"' : ""}>Guides</a><a href="${root}changelog/">Changelog</a><a class="source-link" href="https://github.com/tact-app/reminders">GitHub <span aria-hidden="true">↗</span></a><a class="nav-cta" href="${root}quickstart/">Start locally</a></nav></div></header>
<main id="main">${body}</main><footer class="foot"><div class="wrap foot-inner"><div><a class="brand" href="${root}">${logo}</a><p>Local-first reminders. Your notes stay yours.</p></div><nav aria-label="Footer"><a href="${root}quickstart/">Quick start</a><a href="${root}agents/">Agent access</a>${releases.length ? `<a href="${root}changelog/${releases[0]}/">${releases[0]}</a>` : ""}<a href="https://skills.octolab.org/">Skills catalog</a><a href="https://github.com/tact-app/reminders">Source ↗</a></nav></div></footer></body></html>\n`;
}
// The handbooks use only headings, ordinary links, lists and fenced code.
// Fail the build on unfinished code instead of silently dropping an example.
function inline(text, route) {
  const tokens = text.split(/(`[^`]+`|\[[^\]]+\]\([^\s)]+\)|\*\*[^*]+\*\*)/);
  return tokens
    .map((token) => {
      if (token.startsWith("`") && token.endsWith("`"))
        return "<code>" + escape(token.slice(1, -1)) + "</code>";
      if (token.startsWith("**") && token.endsWith("**"))
        return "<strong>" + escape(token.slice(2, -2)) + "</strong>";
      const link = /^\[([^\]]+)\]\(([^\s)]+)\)$/.exec(token);
      if (!link) return escape(token);
      // a guide links a sibling's .md; a release note links site-relative
      // paths (/agents/), which `release.mjs render` makes absolute for the
      // GitHub release and the site resolves from the page's own depth
      const up = "../".repeat(route.split("/").length);
      const href =
        link[2].endsWith(".md") && !link[2].includes(":")
          ? up + path.posix.join(path.posix.dirname(route), link[2]).slice(0, -3) + "/"
          : /^\/(?!\/)/.test(link[2])
            ? up + link[2].slice(1)
            : link[2];
      return '<a href="' + escape(href) + '">' + escape(link[1]) + "</a>";
    })
    .join("");
}
function markdown(raw, route) {
  const meta = /^---\ntitle: (.+)\ndescription: (.+)\n---\n+/.exec(raw);
  if (!meta) throw new Error("Expected title and description in page frontmatter");
  const unquote = (value) => value.replace(/^"(.*)"$/, "$1");
  const title = unquote(meta[1]),
    description = unquote(meta[2]);
  const lines = raw.slice(meta[0].length).trim().split("\n");
  if (lines[0] !== "# " + title) throw new Error("Frontmatter and H1 differ: " + title);
  const output = [],
    paragraph = [],
    list = [],
    code = [];
  let fenced = false;
  const headings=[];
  const headingIDs=new Set();
  const flushParagraph = () => {
    if (paragraph.length)
      output.push("<p>" + inline(paragraph.splice(0).join(" "), route) + "</p>");
  };
  const flushList = () => {
    if (list.length)
      output.push(
        "<ul>" +
          list
            .splice(0)
            .map((li) => "<li>" + inline(li, route) + "</li>")
            .join("") +
          "</ul>",
      );
  };
  for (const line of lines) {
    if (line.startsWith("```")) {
      flushParagraph();
      flushList();
      if (fenced)
        output.push('<pre tabindex="0"><code>' + escape(code.splice(0).join("\n")) + "</code></pre>");
      fenced = !fenced;
    } else if (fenced) code.push(line);
    else if (/^!\[[^\]]+\]\([^\s)]+\)$/.test(line)) {
      // A figure on its own line: a real product screenshot with its caption.
      flushParagraph();
      flushList();
      const [, alt, src] = /^!\[([^\]]+)\]\(([^\s)]+)\)$/.exec(line);
      output.push('<figure><img src="' + escape(src) + '" alt="' + escape(alt) + '" loading="lazy" decoding="async"><figcaption>' + escape(alt) + "</figcaption></figure>");
    } else if (line.startsWith("- ")) {
      flushParagraph();
      list.push(line.slice(2));
    } else if (line.startsWith("#")) {
      flushParagraph();
      flushList();
      const match = /^(#{1,3}) (.+)$/.exec(line);
      if (!match) throw new Error("Invalid heading: " + line);
      const tag = "h" + match[1].length;
      // h2 and h3 get anchors; only h2 goes into "On this page"
      if(tag!=="h1"){
        const base=match[2].toLowerCase().replace(/[^a-z0-9]+/g,"-").replace(/^-|-$/g,"");
        let id=base,n=2;while(headingIDs.has(id))id=base+"-"+n++;headingIDs.add(id);
        if(tag==="h2")headings.push({id,title:match[2]});
        output.push('<'+tag+' id="'+id+'"><a href="#'+id+'">'+inline(match[2],route)+'</a></'+tag+'>');
      }else output.push("<" + tag + ">" + inline(match[2], route) + "</" + tag + ">");
    } else if (!line.trim()) {
      flushParagraph();
      flushList();
    } else {
      flushList();
      paragraph.push(line.trim());
    }
  }
  if (fenced) throw new Error("Unclosed code fence in " + title);
  flushParagraph();
  flushList();
  return { title, description, body: output.join("\n"), headings };
}
// Never remove a caller-supplied output directory.
if (!process.env.DOCS_OUT) await rm(dist, { recursive: true, force: true });
await mkdir(path.join(dist, "assets"), { recursive: true });
await cp(path.join(docs, "public"), path.join(dist, "assets"), { recursive: true });
const common = path.join(docs, "../internal/web/static/assets");
for (const file of ["identity.css", "geist-variable.woff2", "geist-mono.woff2", "Geist-LICENSE.txt"]) {
  await cp(path.join(common, file), path.join(dist, "assets", file));
}
// The release pill and the release-notes card name the newest note; before
// the first release they are left out.
const template = await readFile(path.join(docs, "src/landing.html"), "utf8");
const landing = releases.length
  ? template.replaceAll("__RELEASE__", releases[0])
  : template.replace(/[ \t]*<a [^>]*__RELEASE__[\s\S]*?<\/a>\n?/g, "");
await writeFile(
  path.join(dist, "index.html"),
  pageFrame(
    "",
    "Tact Reminders",
    "Reminders that stay in view from the day you can start until the day they’re due. Your AI agents read the same timeline and help you make room. Local, Markdown, agent-native.",
    renderSample(landing),
  ),
);
for (const [route] of pages) {
  const raw = await readFile(path.join(docs, "content", route + ".md"), "utf8");
  sources.set(route, raw);
  const page = markdown(raw, route);
  const date = discoveryFiles.noteDates[route.split("/")[1]];
  if (date) page.body = page.body.replace("</h1>", `</h1><p>Note date: <time datetime="${date}">${date}</time></p>`);
  const root = "../".repeat(route.split("/").length);
  const nav = pages
    .map(
      ([slug, label]) =>
        `<a href="${root}${slug}/"${slug === route ? ' aria-current="page"' : ""}>${label}</a>`,
    )
    .join("");
  const index=pages.findIndex(([slug])=>slug===route),prev=pages[index-1],next=pages[index+1];
  const pager='<nav class="guide-pager" aria-label="Next guide">'+(prev?'<a href="'+root+prev[0]+'/">← '+prev[1]+'</a>':'<span></span>')+(next?'<a href="'+root+next[0]+'/">'+next[1]+' →</a>':'')+'</nav>';
  const toc='<nav class="on-this-page" aria-label="On this page"><strong>On this page</strong>'+page.headings.map(h=>'<a href="#'+h.id+'">'+escape(h.title)+'</a>').join('')+'</nav>';
  const body = `<div class="doc-shell wrap"><nav class="guide-nav" aria-label="Guides"><strong>Documentation</strong>${nav}</nav><details class="mobile-nav"><summary>Browse guides</summary><nav aria-label="Guides">${nav}</nav></details><article class="article">${page.body}<a class="raw-link" href="./index.md">Read as Markdown ↓</a>${pager}</article>${toc}</div>`;
  const folder = path.join(dist, route);
  await mkdir(folder, { recursive: true });
  await writeFile(
    path.join(folder, "index.html"),
    pageFrame(route, page.title, page.description, body),
  );
  const rawFile = path.join(dist, "content", route + ".md");
  await mkdir(path.dirname(rawFile), { recursive: true });
  await writeFile(rawFile, raw);
}
// Every release note gets a line on changelog/, the newest first.
const notes = [];
for (const [route] of pages.filter(([slug]) => slug.startsWith("changelog/"))) {
  const { title, description } = markdown(await readFile(path.join(docs, "content", route + ".md"), "utf8"), route);
  notes.push(`<li><a href="${route.slice("changelog/".length)}/"><strong>${escape(title)}</strong></a><p>${escape(description)}</p></li>`);
}
// before the first release the page exists and says so: the smoke test of
// cd.docs and doctor wants changelog/ to answer
if (!notes.length) notes.push("<li><p>No release yet.</p></li>");
await mkdir(path.join(dist, "changelog"), { recursive: true });
await writeFile(
  path.join(dist, "changelog", "index.html"),
  pageFrame(
    "changelog",
    "Changelog",
    "What changed in each release of Tact Reminders.",
    `<div class="wrap article-page"><article class="article"><h1>Changelog</h1><p>What changed in each release of Tact Reminders.</p><ul class="release-list">${notes.join("")}</ul></article></div>`,
  ),
);
// GitHub Pages answers a missing path with this page at any depth.
await writeFile(
  path.join(dist, "404.html"),
  pageFrame(
    "404",
    "Page not found",
    "This page does not exist.",
    `<div class="wrap article-page"><article class="article"><h1>Page not found</h1><p>Nothing lives at this address. Start from the <a href="${site.pathname}">home page</a> or the <a href="${site.pathname}quickstart/">quick start</a>.</p></article></div>`,
    site.pathname,
  ),
);
await discoveryFiles.publish(sources);
await writeFile(path.join(dist, ".nojekyll"), "");
console.log("Built landing and " + pages.length + " guides in " + dist);
