import { DomUtils, parseDocument } from "htmlparser2@10.0.0";
import { bundledLanguages, codeToHtml, type BundledLanguage } from "shiki@4.6.0";

// Replace only Markdown code blocks. Keep surrounding HTML and include markers byte-for-byte.
let html = await Bun.stdin.text();
const document = parseDocument(html, { withStartIndices: true, withEndIndices: true });
const blocks = DomUtils.findAll(
  (node) => node.name === "pre" && node.children.length === 1,
  document.children,
);

for (const block of blocks.reverse()) {
  const code = block.children[0];
  if (code.type !== "tag" || code.name !== "code") continue;
  const language = code.attribs.class?.match(/^language-([\w+#.-]+)$/)?.[1];
  if (!language || !Object.hasOwn(bundledLanguages, language)) continue;

  const highlighted = await codeToHtml(DomUtils.textContent(code), {
    lang: language as BundledLanguage,
    theme: "github-light-default",
    transformers: [{ code(node) { node.properties.class = `language-${language}`; } }],
  });
  html = html.slice(0, block.startIndex!) + highlighted + html.slice(block.endIndex! + 1);
}
await Bun.write(Bun.stdout, html);
