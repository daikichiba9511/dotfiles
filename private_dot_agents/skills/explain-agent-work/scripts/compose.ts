import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fromMarkdown } from "mdast-util-from-markdown@2.0.2";
import { DomUtils, parseDocument } from "htmlparser2@10.0.0";
import { render } from "./components";

const directory = process.argv[2];
const source = readFileSync(join(directory, "issue.md"), "utf8");
const parts = Bun.YAML.parse(readFileSync(join(directory, "parts.yaml"), "utf8"));
const fragments: string[] = [];
let htmlSource = "", markdown = "", cursor = 0;

// Custom diagrams share their captions with Issue readers.
function describeInclude(file: string) {
  const nodes = parseDocument(readFileSync(join(directory, file), "utf8")).children;
  const figures = DomUtils.findAll(e => e.name === "figure", nodes);
  return figures.map(figure => {
    const labels = DomUtils.findAll(e => e.name === "img" || e.name === "title" || e.name === "desc" || e.name === "figcaption", figure.children);
    return labels.map(e => e.name === "img" ? e.attribs.alt : DomUtils.textContent(e).trim()).filter(Boolean).join("\n\n");
  }).join("\n\n");
}

// Source positions keep markup shown inside code examples literal, including in the Issue export.
for (const node of fromMarkdown(source).children) {
  if (node.type !== "html") continue;
  const part = /^<!-- part: ([\w-]+) -->$/.exec(node.value);
  const include = /^<!-- include: ([\w-]+\.html) -->$/.exec(node.value);
  if (!part && !include && !/^<!-- (?:theme: blue-paper|browser: [\w-]+\.html) -->$/.test(node.value)) continue;
  const { start, end } = node.position!;
  const before = source.slice(cursor, start.offset!);
  htmlSource += before;
  markdown += before;
  if (part) {
    const name = part[1];
    try {
      if (!Object.hasOwn(parts, name)) throw new Error("missing definition");
      const index = fragments.length;
      const view = await render(parts[name], `lesson-part-${index}`);
      fragments.push(view.html);
      htmlSource += `<!-- compiled-part-${index} -->`;
      markdown += view.markdown;
    } catch (error) {
      throw new Error(`parts.yaml → ${name} (issue.md:${start.line}): ${error}`);
    }
  } else {
    htmlSource += node.value;
    if (include) markdown += describeInclude(include[1]);
  }
  cursor = end.offset!;
}
const tail = source.slice(cursor);
await Bun.write(Bun.stdout, JSON.stringify({ htmlSource: htmlSource + tail, markdown: markdown + tail, fragments }));
