import { accessSync, existsSync, readdirSync } from "node:fs";
import { join } from "node:path";

const directory = process.argv[2];
if (!directory) throw new Error("Usage: bun serve.ts <document-directory>");

const index = join(directory, "index.html");
accessSync(index);
const files = new Map([
  ["/", index],
  ["/index.html", index],
  ["/issue.md", join(directory, "issue.md")],
]);
const artifact = join(directory, "artifact.html");
if (existsSync(artifact)) files.set("/artifact.html", artifact);
const githubMarkdown = join(directory, "github.md");
if (existsSync(githubMarkdown)) files.set("/github.md", githubMarkdown);
const media = join(directory, "media");
if (existsSync(media)) {
  for (const entry of readdirSync(media, { withFileTypes: true })) {
    if (entry.isFile()) files.set("/media/" + entry.name, join(media, entry.name));
  }
}

const server = Bun.serve({
  hostname: "127.0.0.1",
  port: 0,
  development: false,
  fetch(request) {
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response(null, { status: 405, headers: { Allow: "GET, HEAD" } });
    }
    let path: string;
    try {
      path = decodeURIComponent(new URL(request.url).pathname);
    } catch {
      return new Response("Invalid URL", { status: 400 });
    }
    const file = files.get(path);
    if (!file) return new Response("Not found", { status: 404 });
    return new Response(Bun.file(file), { headers: { "Cache-Control": "no-cache" } });
  },
});
console.log(server.url.href);
