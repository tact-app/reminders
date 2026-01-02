// Build every representation from the same page titles, descriptions and body.
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";

const product = "Tact Reminders";
const repo = "https://github.com/tact-app/reminders";
const xml = (s) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
const json = (value) => JSON.stringify(value, null, 2) + "\n";
// Publication dates of the articles, independent of tag publication and the build clock.
const noteDates = { "v0.1.0": "2026-11-30", "v0.1.1": "2026-12-29" };

const schema = {
  $schema: "https://json-schema.org/draft/2020-12/schema",
  title: "Tact Reminders page",
  type: "object",
  required: ["$schema", "name", "title", "description", "url", "markdown", "repository", "stop_if"],
  properties: {
    $schema: { type: "string", format: "uri" },
    name: { const: product },
    title: { type: "string", minLength: 1 },
    description: { type: "string", minLength: 1 },
    url: { type: "string", format: "uri" },
    markdown: { type: "string", format: "uri" },
    repository: { const: repo },
    version: { type: "string", pattern: "^v[0-9]+\\.[0-9]+\\.[0-9]+$" },
    note_date: { type: "string", format: "date" },
    stop_if: { type: "array", items: { type: "string", minLength: 1 } },
  },
  additionalProperties: false,
};

export function discovery(site, dist) {
  const pages = new Map();
  const href = (file) => new URL(file, site).href;
  function metadata(route, title, description) {
    const url = href(route ? route + "/" : ".");
    const version = route.startsWith("changelog/") ? route.split("/")[1] : undefined;
    const date = noteDates[version];
    if (version && !date) throw new Error("Missing note date for " + version);
    if (date && new Date(date).toISOString().slice(0, 10) !== date)
      throw new Error("Invalid note date for " + version);
    const record = {
      $schema: href("page.schema.json"), name: product, title, description, url,
      markdown: url + "index.md", repository: repo, version, note_date: date, stop_if: [],
    };
    pages.set(route, record);
    const app = {
      "@type": "SoftwareApplication", name: product, url: site.href, sameAs: repo,
      applicationCategory: "ProductivityApplication", operatingSystem: ["macOS", "Linux"],
      softwareVersion: version?.slice(1),
    };
    const entity = !route ? { ...app, description } : {
      "@type": route === "changelog" ? "CollectionPage" : "TechArticle",
      headline: title, description, url, about: app, datePublished: date, version,
    };
    const ld = JSON.stringify({ "@context": "https://schema.org", ...entity }).replaceAll("<", "\\u003c");
    return `<link rel="alternate" type="text/markdown" href="${xml(record.markdown)}">
<link rel="alternate" type="application/json" href="${xml(url)}index.json">
<link rel="describedby" href="${xml(href("llms.txt"))}">
<link rel="alternate" type="application/rss+xml" title="Tact Reminders releases" href="${xml(href("feed.xml"))}">
<script type="application/ld+json">${ld}</script>`;
  }

  async function publish(sources) {
    const all = [...pages.values()];
    const notes = all.filter((page) => page.version);
    const link = (page) => `- [${page.title}](${page.markdown}): ${page.description}`;
    const index = `# ${product}\n\n> ${pages.get("").description}\n\n## Guides\n\n` +
      all.filter((page) => !page.version && page !== pages.get("")).map(link).join("\n") +
      `\n\n## Project\n\n- [Source and releases](${repo})\n- [Agent skills](https://skills.octolab.org/)\n`;
    sources.set("", index.replace("## Guides", "Run the service on a trusted computer. The dashboard, remindersctl and MCP tools share a Markdown vault. Choose a new folder for the demo and confirm before writing files or sharing reminders with a model provider.\n\n## Guides"));
    sources.set("changelog", "# Changelog\n\n" + (notes.map(link).join("\n") || "No release yet.") + "\n");
    for (const [route, page] of pages) {
      const folder = path.join(dist, route);
      await mkdir(folder, { recursive: true });
      let text = sources.get(route).replace(/^---\n[\s\S]*?\n---\n+/, "");
      // Authoring links point to sibling source files. Export portable URLs.
      text = text.replace(/\]\(([\w-]+)\.md\)/g, (_, name) => `](${href(name + "/index.md")})`)
        .replace(/\]\(\/(?!\/)([^)]+)\)/g, (_, target) => `](${href(target)})`);
      text = text.replace(/\]\((\.\.\/assets\/[^)]+)\)/g, (_, target) => "](" + new URL(target, page.url).href + ")");
      if (page.note_date) text = text.replace("\n", "\n\nNote date: " + page.note_date + "\n");
      if (route === "quickstart") {
        const section = text.split("## When to stop\n")[1]?.split("\n## ")[0];
        if (!section) throw new Error("Missing quick start stop conditions");
        page.stop_if = section.split("\n").filter((s) => s.startsWith("- ")).map((s) => s.slice(2).trim());
        if (!page.stop_if.length || page.stop_if.some((s) => !s)) throw new Error("Empty quick start stop conditions");
      }
      await writeFile(path.join(folder, "index.md"), text);
      await writeFile(path.join(folder, "index.json"), json(page));
    }
    const put = (file, body) => writeFile(path.join(dist, file), body);
    await put("page.schema.json", json({ ...schema, $id: href("page.schema.json") }));
    await put("llms.txt", index);
    await put("robots.txt", `User-agent: *\nAllow: /\nSitemap: ${href("sitemap.xml")}\n`);
    await put("sitemap.xml", `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${all.map((p) => "  <url><loc>" + xml(p.url) + "</loc></url>").join("\n")}
</urlset>\n`);
    await put("feed.xml", `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Tact Reminders release notes</title>
<link>${xml(href("changelog/"))}</link><description>Stable release notes for Tact Reminders</description>
${notes.map((n) => `<item><title>${xml(n.title)}</title><link>${xml(n.url)}</link><guid>${xml(n.url)}</guid><pubDate>${new Date(n.note_date).toUTCString()}</pubDate><description>${xml(n.description)}</description></item>`).join("\n")}
</channel></rss>\n`);
  }
  return { metadata, publish, noteDates };
}
