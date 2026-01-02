import { createServer } from "node:http";
import { readFile, stat } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

const { values } = parseArgs({
  options: { port: { type: "string", default: "4173" }, base: { type: "string", default: "/" } },
});
const port = Number(values.port);
const root = path.resolve(
  process.env.DOCS_OUT || fileURLToPath(new URL("../dist/", import.meta.url)),
);
if (!/^\/(?:[\w.-]+\/)*$/.test(values.base)) throw new Error("--base must start and end with /");
const types = {
  ".html": "text/html; charset=utf-8",
  ".css": "text/css",
  ".js": "text/javascript",
  ".mjs": "text/javascript",
  ".woff2": "font/woff2",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".md": "text/markdown; charset=utf-8",
  ".txt": "text/plain",
  ".svg": "image/svg+xml",
  ".xml": "application/xml",
  ".json": "application/json",
};
const server = createServer(async (req, res) => {
  try {
    const pathname = new URL(req.url, "http://localhost").pathname;
    if (!pathname.startsWith(values.base)) throw new Error();
    const name = decodeURIComponent(pathname.slice(values.base.length));
    let file = path.resolve(root, name);
    if (file !== root && !file.startsWith(root + path.sep)) throw new Error();
    if ((await stat(file)).isDirectory()) {
      if (!pathname.endsWith("/")) {
        res.writeHead(301, { location: pathname + "/" });
        res.end();
        return;
      }
      file = path.join(file, "index.html");
    }
    const bytes = await readFile(file);
    res.writeHead(200, { "Content-Type": types[path.extname(file)] || "application/octet-stream" });
    res.end(req.method === "HEAD" ? undefined : bytes);
  } catch {
    res.writeHead(404, { "Content-Type": "text/plain" });
    res.end("Not found\n");
  }
});
server.listen(port, "127.0.0.1", () =>
  console.log("Serving " + root + " at http://127.0.0.1:" + server.address().port + values.base),
);
