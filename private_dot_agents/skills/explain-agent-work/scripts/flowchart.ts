import type { Graph, Viz } from "@viz-js/viz@3.31.0";
import { figurePanel, widthOf, type Figure, type View } from "./figure";

type Shape = "process" | "decision" | "terminal";
export type Flowchart = Figure & {
  type: "flowchart";
  nodes: Record<string, string | [Shape, string]>;
  edges: [string, string, (string | number)?][];
};

const shapes = {
  process: { dot: "box", left: "[", right: "]" },
  decision: { dot: "diamond", left: "{", right: "}" },
  terminal: { dot: "oval", left: "([", right: "])" },
} as const;

// Keep author-supplied labels literal in both output languages.
function label(value: unknown) {
  if (typeof value !== "string" || !value.trim()) throw new Error("Use a nonempty text label");
  return value.trim().replace(/\s+/gu, " ");
}

const dotText = (value: string) => value.replaceAll("\\", "\\\\");
const mermaidText = (value: string) =>
  '"' + value.replace(/["&<>#|%`\\]/gu, c => `#${c.codePointAt(0)};`) + '"';

let layoutEngine: Promise<Viz> | undefined;
async function layout(graph: Graph) {
  layoutEngine ??= import("@viz-js/viz@3.31.0").then(module => module.instance());
  return (await layoutEngine).renderString(graph, { format: "svg_inline", engine: "dot" });
}

export async function flowchart(part: Flowchart, id: string): Promise<View> {
  const nodes = Object.entries(part.nodes).map(([key, definition], index) => {
    const [shape, text] = typeof definition === "string" ? ["process" as const, definition] : definition;
    if (!Object.hasOwn(shapes, shape)) throw new Error(`Unknown flowchart shape: ${shape}`);
    return { key, name: `n${index}`, shape, text: label(text) };
  });
  if (!nodes.length) throw new Error("A flowchart needs at least one node");
  const byKey = new Map(nodes.map(node => [node.key, node]));
  const edges = part.edges.map(edge => {
    if (!Array.isArray(edge) || (edge.length !== 2 && edge.length !== 3))
      throw new Error("A flowchart edge is [from, to] or [from, to, condition]");
    const [from, to, condition] = edge;
    const source = byKey.get(from), target = byKey.get(to);
    if (!source || !target) throw new Error(`Unknown flowchart node in ${from} → ${to}`);
    return { source, target, condition: condition === undefined ? "" : label(typeof condition === "number" ? String(condition) : condition) };
  });

  const svg = await layout({
    directed: true,
    graphAttributes: { id: `${id}-graph`, bgcolor: "transparent", rankdir: "TB", ranksep: 0.30, nodesep: 0.24, pad: 0.08 },
    nodeAttributes: { fontname: "sans-serif", fontsize: 14, color: "#2056a0", penwidth: 1.4, style: "filled", margin: "0.15,0.08" },
    edgeAttributes: { fontname: "sans-serif", fontsize: 12, color: "#2056a0", arrowsize: 0.68, penwidth: 1.4 },
    nodes: nodes.map(node => ({
      name: node.name, attributes: {
        id: `${id}-${node.name}`, label: dotText(node.text), shape: shapes[node.shape].dot,
        // The WASM font metrics underestimate Japanese glyph widths. Supply the minimum in inches.
        width: (widthOf(node.text) + 24) * (node.shape === "decision" ? 1.6 : 1) / 72,
        fillcolor: node.shape === "decision" ? "#ffead6" : "#ffffff",
        color: node.shape === "decision" ? "#b94c00" : "#2056a0",
      },
    })),
    edges: edges.map(({ source, target, condition }, i) => ({
      tail: source.name, head: target.name, attributes: { id: `${id}-e${i}`, label: dotText(condition) },
    })),
  });
  const routes = edges.map(({ source, target, condition }) =>
    `${source.text} → ${target.text}${condition ? `（${condition}）` : ""}`);
  const accessible = new HTMLRewriter().on("svg", {
    element(el) {
      const width = Number(el.getAttribute("viewBox")!.split(/\s+/)[2]);
      el.removeAttribute("width");
      el.removeAttribute("height");
      el.setAttribute("style", `min-width:${Math.ceil(width * 0.9)}px;max-width:${Math.ceil(width * 1.25)}px`);
      el.setAttribute("role", "img");
      el.setAttribute("aria-labelledby", `${id}-title`);
      el.setAttribute("aria-describedby", `${id}-desc`);
      el.prepend(`<title id="${id}-title">${Bun.escapeHTML(part.title)}</title><desc id="${id}-desc">${Bun.escapeHTML(routes.join("。") || nodes.map(n => n.text).join("、"))}</desc>`, { html: true });
    },
  }).transform(svg);

  const lines = ["flowchart TD"];
  for (const node of nodes) {
    const { left, right } = shapes[node.shape];
    lines.push(`  ${node.name}${left}${mermaidText(node.text)}${right}`);
  }
  for (const { source, target, condition } of edges) {
    const branch = condition ? `|${mermaidText(condition)}|` : "";
    lines.push(`  ${source.name} -->${branch} ${target.name}`);
  }
  return figurePanel(part,
    `<div class="figure-scroll flowchart" tabindex="0" aria-label="${Bun.escapeHTML(part.title)}">${accessible}</div>`,
    ["```mermaid", ...lines, "```"].join("\n"));
}
