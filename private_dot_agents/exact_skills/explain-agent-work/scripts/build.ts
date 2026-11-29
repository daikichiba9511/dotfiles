import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const directory = process.argv[2];
if (!directory) throw new Error("Usage: bun build.ts <document-directory>");

const markdown = readFileSync(join(directory, "issue.md"), "utf8");
const title = markdown.split(/\r?\n/, 1)[0].match(/^#\s+(.+)$/)?.[1];
if (!title) throw new Error("Start issue.md with a level-one heading.");

const styleDir = join(import.meta.dir, "../assets");
let style = readFileSync(join(styleDir, "document.css"), "utf8");
const bluePaper = /^<!-- theme: blue-paper -->$/m;
const hasParts = existsSync(join(directory, "parts.yaml"));
if (hasParts || bluePaper.test(markdown)) style += "\n" + readFileSync(join(styleDir, "blue-paper.css"), "utf8");
let htmlSource = markdown;
let githubMarkdown: string | undefined;
let fragments: string[] = [];
if (hasParts) {
  const compose = join(import.meta.dir, "compose.ts");
  const assembled = await Bun.$`${process.execPath} --install=force ${compose} ${directory}`.json();
  htmlSource = assembled.htmlSource;
  githubMarkdown = assembled.markdown;
  fragments = assembled.fragments;
}
let source = Bun.markdown.html(htmlSource.replace(bluePaper, ""), { tagFilter: true });
source = source.replace(/^<!-- compiled-part-(\d+) -->$/gm, (marker, index) => fragments[Number(index)] ?? marker);
if (!hasParts && /^<!-- part: [\w-]+ -->$/m.test(source)) throw new Error("Define the referenced parts in parts.yaml.");
if (source.includes('<pre><code class="language-')) {
  // Resolve the build-time grammars from Bun's cache even inside a project with node_modules.
  const highlighter = join(import.meta.dir, "highlight.ts");
  source = await Bun.$`${process.execPath} --install=force ${highlighter} < ${new Blob([source])}`.text();
}
const mediaAttributes = {
  img: ["src"],
  video: ["src", "poster"],
  audio: ["src"],
  source: ["src"],
  track: ["src"],
};

// Shared illustrations and short clips travel with the chapter, including over file://.
const media = new HTMLRewriter();
for (const [tag, attributes] of Object.entries(mediaAttributes)) {
  media.on(tag, {
    element(element) {
      for (const attribute of attributes) {
        const url = element.getAttribute(attribute);
        if (!url || url.startsWith("data:")) continue;
        if (tag === "img" && /^https?:\/\//i.test(url)) continue;
        const match = /^(?:\.\/)?media\/([^/?#]+)$/.exec(url);
        if (!match) {
          throw new Error(`Use media/<filename> or a data URL for shared ${tag} ${attribute}: ${url}`);
        }
        const name = decodeURIComponent(match[1]);
        if (!name || /[/\\]/.test(name) || name === "." || name === "..") {
          throw new Error(`Invalid media filename: ${url}`);
        }
        const path = join(directory, "media", name);
        const encoded = readFileSync(path).toString("base64");
        element.setAttribute(attribute, `data:${Bun.file(path).type};base64,${encoded}`);
      }
    },
  });
}

const include = (filename: string) => readFileSync(join(directory, filename), "utf8");
const shared = media.transform(source.replace(
  /^<!-- include: ([\w-]+\.html) -->$/gm,
  (_marker, filename: string) => include(filename),
));
const browserMarker = /^<!-- browser: ([\w-]+\.html) -->$/gm;
const sharedImages = new HTMLRewriter().on("img[src]", {
  element(image) {
    const url = image.getAttribute("src")!;
    if (/^https?:\/\//i.test(url)) {
      const label = image.getAttribute("alt") || "参照画像を開く";
      image.replace(`<a href="${Bun.escapeHTML(url)}">${Bun.escapeHTML(label)}</a>`, { html: true });
    }
  },
});

for (const filename of ["index.html", "artifact.html"]) {
  const portable = filename === "artifact.html";
  const content = portable
    ? sharedImages.transform(shared.replace(browserMarker, ""))
    : shared.replace(browserMarker, (_marker, fragment: string) => include(fragment));
  const policy = portable
    ? '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; img-src data:; media-src data:; form-action \'none\'; base-uri \'none\'">'
    : "";
  const footer = portable ? "" : `<footer><a href="./${hasParts ? "github.md" : "issue.md"}" download>Issue 用の Markdown を保存</a></footer>`;
  const page = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
${policy}
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${Bun.escapeHTML(title)}</title>
<style>${style}</style>
</head>
<body><main>${content}</main>${footer}</body>
</html>
`;
  writeFileSync(join(directory, filename), page);
}
if (githubMarkdown !== undefined) writeFileSync(join(directory, "github.md"), githubMarkdown);
