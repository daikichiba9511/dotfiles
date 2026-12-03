import { expect, test } from "bun:test";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

test("reused components get independent controls and export the same content to an Issue", async () => {
  const dir = mkdtempSync(join(tmpdir(), "lesson-build-"));
  const script = join(import.meta.dir, "../scripts/build.ts");
  try {
    const marker = "<!-- part: cases -->";
    writeFileSync(join(dir, "issue.md"), [
      "# Example", marker, marker, "<!-- part: law -->", "```md\n<!-- part: literal -->\n```",
    ].join("\n\n"));
    writeFileSync(join(dir, "parts.yaml"), `
cases:
  type: choices
  prompt: Pick
  options:
    - {label: First, result: One}
    - {label: Second, result: Two}
law:
  type: equations
  rows:
    - tex: 'E={blue|F|}/q'
      why: 'Force {blue|F|}'
`);
    await Bun.$`${process.execPath} ${script} ${dir}`.quiet();
    const html = await Bun.file(join(dir, "artifact.html")).text();
    const md = await Bun.file(join(dir, "github.md")).text();
    const names = [...html.matchAll(/type="radio" name="([^"]+)"/g)].map(match => match[1]);
    expect(names.length).toBe(4);
    expect(new Set(names).size).toBe(2);
    expect(html).toContain('class="term-blue"');
    expect(html).toContain('class="shiki github-light-default"');
    expect(md).toContain("$$\nE=F/q\n$$\n\nForce F");
    expect(md).toContain("**Second**　Two");
    expect(md).toContain("```md\n<!-- part: literal -->\n```");
    expect(md).not.toContain(marker);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test("figure data preserve orientation, row and column selection, and endpoints in both exports", async () => {
  const dir = mkdtempSync(join(tmpdir(), "lesson-figures-"));
  try {
    const parts = {
      v: { type: "vector", components: [-3, 4], axes: ["x", "y"], unit: "m" },
      l: { type: "line", axes: ["x", "y"], points: [[0, 7], [10, 7]], focus: 0 },
      m: { type: "matrix", values: [[2, 4, 6], [1, 3, 5]], window: [0, 1, 2, 2] },
      c: { type: "comparison", axis: "time", conditions: ["A", "B"], rows: [["equal", 2, 2]] },
      s: { type: "sequence", actors: ["A", "B"], messages: [["A","B","req"], ["B","B","work"], ["B","A","reply"]] },
      d: { type: "decision", subject: "limit", branches: [["n < 2", "small"], ["n ≥ 2", "large"]] },
    };
    const data = Object.fromEntries(Object.entries(parts).map(([key, def], i) =>
      [key, { ...def, figure: i + 1, title: key, caption: key }]));
    writeFileSync(join(dir, "parts.yaml"), JSON.stringify(data));
    writeFileSync(join(dir, "issue.md"), ["# Figures", ...Object.keys(data).map(k => `<!-- part: ${k} -->`)].join("\n\n"));
    const build = join(import.meta.dir, "../scripts/build.ts");
    await Bun.$`${process.execPath} ${build} ${dir}`.quiet();
    const html = await Bun.file(join(dir, "artifact.html")).text();
    const md = await Bun.file(join(dir, "github.md")).text();
    expect(html.match(/<figure class="plate">/g)).toHaveLength(6);
    expect(html).not.toMatch(/NaN|Infinity|<script\b/);
    expect(html).toContain('marker-end="url(#lesson-part-4-arrow)"');
    expect(html).toContain("n &lt; 2");
    for (const value of ["| -3 | 4 | 5 |", "注目点　(0, 7)", "行 0〜1、列 1〜2", "| equal | 2 | 2 |", "2. B → B　work", "3. B → A　reply", "n &lt; 2"])
      expect(md).toContain(value);
    const overflowingWindow = { ...data, m: { ...data.m, window: [1, 1, 2, 2] } };
    writeFileSync(join(dir, "parts.yaml"), JSON.stringify(overflowingWindow));
    const invalid = await Bun.$`${process.execPath} ${build} ${dir}`.quiet().nothrow();
    expect(invalid.exitCode).not.toBe(0);
    expect(invalid.stderr.toString()).toContain("must fit inside the matrix");
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test("flowcharts keep distinct nodes, conditions, loops and merges in SVG and Mermaid", async () => {
  const dir = mkdtempSync(join(tmpdir(), "lesson-flowchart-"));
  try {
    const graph = {
      type: "flowchart", figure: 1, title: "Flow", caption: "Choose then repeat",
      nodes: { begin: ["terminal", "開始"], req: "要求", response: ["decision", "x < 2?"], end: ["terminal", "終了"] },
      edges: [["begin", "req"], ["req", "response"], ["response", "req", 206], ["response", "end", 'a|"b'], ["req", "end"]],
    };
    writeFileSync(join(dir, "parts.yaml"), JSON.stringify({ graph }));
    writeFileSync(join(dir, "issue.md"), "# Flow\n\n<!-- part: graph -->\n\n<!-- part: graph -->\n");
    const build = join(import.meta.dir, "../scripts/build.ts");
    await Bun.$`${process.execPath} ${build} ${dir}`.quiet();
    const html = await Bun.file(join(dir, "artifact.html")).text();
    const md = await Bun.file(join(dir, "github.md")).text();
    expect(html.match(/class="node"/g)).toHaveLength(8);
    expect(html.match(/class="edge"/g)).toHaveLength(10);
    expect(html).toContain('aria-labelledby="lesson-part-1-title"');
    expect(html).toContain("x &lt; 2?");
    expect(md).toContain('n2{"x #60; 2?"}');
    expect(md).toContain('n2 -->|"206"| n1');
    expect(md).toContain('n2 -->|"a#124;#34;b"| n3');
    expect(md).toContain('n1 --> n3');
    graph.edges.push(["req", "missing"]);
    writeFileSync(join(dir, "parts.yaml"), JSON.stringify({ graph }));
    const failed = await Bun.$`${process.execPath} ${build} ${dir}`.nothrow().quiet();
    expect(failed.exitCode).not.toBe(0);
    expect(failed.stderr.toString()).toContain("Unknown flowchart node in req → missing");
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
