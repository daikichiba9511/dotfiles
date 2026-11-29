import katex from "katex@0.16.22";

import { figure, type Figure, type View } from "./figure";
import { lineChart, vector, matrix, comparison, sequence, decision, type Diagram } from "./diagrams";
import { flowchart, type Flowchart } from "./flowchart";

const escape = Bun.escapeHTML;
type Equation = { tex: string; why: string };
type Question = { title: string; ask: string; reveal?: string; answer: string };
type Choice = { label: string; result: string; values?: (number | number[])[]; selected?: [number, number]; code?: string };
type Sample = { label: string; bits: string };
type Part =
  | Diagram
  | Flowchart
  | { type: "equations"; rows: Equation[] }
  | { type: "quiz"; items: Question[] }
  | { type: "choices"; prompt: string; bars?: string[]; pixels?: string[]; cells?: string; options: Choice[] }
  | (Figure & { type: "flow"; steps: string[]; links: string[]; focus?: number })
  | (Figure & { type: "range"; cells: string; selected: [number, number]; unit: string })
  | (Figure & { type: "sampling"; height: number; stride: number; samples: Sample[] });

// One annotation syntax in both TeX and prose. GitHub uses the unadorned symbols.
function terms(text: string, format: (color: string, term: string) => string) {
  return text.replace(/\{(blue|orange)\|(.+?)\|\}/gs, (_, color, term) => format(color, term));
}
const plain = (text: string) => terms(text, (_, term) => term);

function equations(rows: Equation[]): View {
  const html: string[] = [], markdown: string[] = [];
  for (const { tex, why } of rows) {
    const raw = plain(tex);
    const marked = terms(tex, (color, term) => `\\textcolor{${color === "blue" ? "RoyalBlue" : "DarkOrange"}}{${term}}`);
    const rendered = katex.renderToString(marked, { output: "mathml", displayMode: true, throwOnError: true });
    const math = rendered.slice(rendered.indexOf("<math"), rendered.indexOf("</math>") + 7)
      .replaceAll('mathcolor="RoyalBlue"', 'class="term-blue"')
      .replaceAll('mathcolor="DarkOrange"', 'class="term-orange"')
      .replace(/<annotation encoding="application\/x-tex">.*?<\/annotation>/s, () => `<annotation encoding="application/x-tex">${escape(raw)}</annotation>`);
    const note = terms(escape(why), (color, term) => `<b class="term-${color}">${term}</b>`);
    html.push(`<div>${math}<span>${note}</span></div>`);
    markdown.push(`$$\n${raw}\n$$\n\n${plain(why)}`);
  }
  return { html: `<div class="equations">${html.join("")}</div>`, markdown: markdown.join("\n\n") };
}

function quiz(items: Question[]): View {
  const html: string[] = [], markdown: string[] = [];
  const prose = (s: string) => Bun.markdown.html(s, { noHtmlBlocks: true, noHtmlSpans: true });
  for (const [index, { title, ask, reveal, answer }] of items.entries()) {
    const heading = `${index + 1}　${title}`;
    const summary = `<details><summary>${escape(reveal ?? "解説を開く")}</summary>`;
    html.push(`<h3>${escape(heading)}</h3>\n${prose(ask)}${summary}\n${prose(answer)}</details>`);
    markdown.push(`### ${heading}\n\n${ask}\n\n${summary}\n\n${answer}\n\n</details>`);
  }
  return { html: html.join("\n"), markdown: markdown.join("\n\n") };
}

function choices(part: Extract<Part, { type: "choices" }>, id: string): View {
  const { prompt, options } = part;
  const labels = part.bars ?? part.pixels ?? [];
  const html: string[] = [], markdown: string[] = [];
  if (!options.length) throw new Error("choices needs at least one option");
  for (const [i, { label, result, values = [], selected, code }] of options.entries()) {
    if (values.length !== labels.length) throw new Error("Provide one reading per label");
    const notes: string[] = [];
    const readings = labels.map((name, j) => {
      const value = values[j];
      let graphic: string;
      if (part.pixels && Array.isArray(value) && value.length) {
        graphic = `<span class="pixels" style="grid-template-columns:repeat(${value.length},1fr)">${value.map(pixel).join("")}</span>`;
      } else if (part.bars && typeof value === "number" && Number.isFinite(value) && value >= 0 && value <= 1) {
        graphic = `<span class="track"><i style="width:${100 * value}%"></i></span><b>${value}</b>`;
      } else {
        throw new Error("Use ratios between 0 and 1 for bars or a row of intensities for pixels");
      }
      notes.push(`${name} = ${Array.isArray(value) ? "[" + value.join(", ") + "]" : value}`);
      return `<div><dt>${escape(name)}</dt><dd>${graphic}</dd></div>`;
    }).join("");
    let display = readings && `<dl class="readings">${readings}</dl>`;
    if (part.cells) {
      const cells = Array.from(part.cells);
      if (selected) checkRange(selected, cells.length);
      const row = cells.map((v, j) => selected && selected[0] <= j && j <= selected[1]
        ? `<strong>${escape(v)}</strong>` : `<span>${escape(v)}</span>`).join("");
      display += `<div class="byte-map" aria-label="選択範囲" style="grid-template-columns:repeat(${cells.length},minmax(0,1fr))">${row}</div>`;
      notes.push(selected ? `${selected[0]}〜${selected[1]} → ${cells.slice(selected[0], selected[1] + 1).join("")}` : "該当なし");
    }
    if (code) { display += `<p><code>${escape(code)}</code></p>`; notes.push(code); }
    html.push(`<label><input type="radio" name="${id}" value="${i}"${i === 0 ? " checked" : ""}> ${escape(label)}</label><div class="outcome"><p>${escape(result)}</p>${display}</div>`);
    markdown.push(`- **${label}**　${result}　${notes.join("、")}`.trimEnd());
  }
  return { html: `<fieldset class="explore"><legend>${escape(prompt)}</legend><div class="choice-set">${html.join("")}</div></fieldset>`, markdown: `**${prompt}**\n\n${markdown.join("\n")}` };
}

function pixel(value: number) {
  if (!Number.isFinite(value) || value < 0 || value > 1) throw new Error("Pixel intensity must be between 0 and 1");
  // Interpolate along the five grayscale swatches used in the printed example.
  const stops = [[24,35,50], [65,76,89], [129,135,141], [191,196,202], [255,255,255]];
  const t = value * 4, i = Math.min(Math.floor(t), 3);
  const rgb = stops[i].map((v, channel) => Math.round(v + (stops[i+1][channel] - v) * (t-i)));
  return `<b style="background:rgb(${rgb.join(",")});color:${value < 0.5 ? "#fff" : "#132033"}">${value}</b>`;
}

function checkRange([first, last]: [number, number], length: number) {
  if (!Number.isInteger(first) || !Number.isInteger(last) || first < 0 || last < first || last >= length)
    throw new Error("selected must be an inclusive interval inside cells");
}

function sampling(part: Extract<Part, { type: "sampling" }>, id: string): View {
  const { height, stride, samples } = part;
  if (!Number.isSafeInteger(height) || height < 1 || !Number.isSafeInteger(stride) || stride < 1 ||
      !samples.length || samples.some(s => typeof s.bits !== "string" || !/^[01]+$/.test(s.bits)))
    throw new Error("sampling needs positive height and stride, and quoted binary rows");
  const cell = 13, inputX = 12;
  const maxColumns = Math.max(...samples.map(s => s.bits.length));
  const afterInput = inputX + cell * maxColumns;
  const outputX = afterInput + 105;
  const labelX = outputX + cell * Math.ceil(maxColumns / stride) + 9;
  const blockHeight = cell * height + 43;
  function grid(x: number, y: number, bits: string) {
    return Array.from({ length: height }, (_, row) => Array.from(bits, (bit, col) =>
      `<rect x="${x + col * cell}" y="${y + row * cell}" width="13" height="13" fill="${bit === "0" ? "#263244" : "#fff"}" stroke="#74889f" stroke-width=".6"/>`,
    ).join("")).join("");
  }
  const drawings: string[] = [], readings: string[] = [];
  for (const [index, { label, bits }] of samples.entries()) {
    const y = 28 + index * blockHeight;
    const sampled = Array.from(bits).filter((_, col) => col % stride === 0).join("");
    const markers = Array.from(sampled, (_, i) => `<path d="M${inputX + 6 + cell * i * stride},${y + height * cell + 1} l-4,6 h8 z" fill="#b94c00"/>`).join("");
    const summary = new Set(sampled).size === 1 ? "全て" + sampled[0] : "";
    drawings.push(`<text x="8" y="${y - 8}" font-size="14">${escape(label)}</text>${grid(inputX, y, bits)}${grid(outputX, y, sampled)}<path class="curve" d="M${afterInput + 16} ${y + height * cell / 2 - 2}h67m-8 -5 8 5 -8 5"/>${markers}<text x="${labelX}" y="${y + height * cell / 2 + 4}" font-size="14" class="selected">${summary}</text>`);
    readings.push(`- ${label}　${bits} → ${sampled}`);
  }
  return figure(part, id, `0 0 ${labelX + 53} ${samples.length * blockHeight + 2}`, drawings.join(""), readings.join("\n"));
}

export function render(part: Part, id: string): View | Promise<View> {
  switch (part.type) {
    case "equations": return equations(part.rows);
    case "quiz": return quiz(part.items);
    case "choices": return choices(part, id);
    case "sampling": return sampling(part, id);
    case "range": return range(part, id);
    case "flow": return flow(part, id);
    case "flowchart": return flowchart(part, id);
    case "line": return lineChart(part, id);
    case "vector": return vector(part, id);
    case "matrix": return matrix(part, id);
    case "comparison": return comparison(part, id);
    case "sequence": return sequence(part, id);
    case "decision": return decision(part);
    default: throw new Error(`Unknown component type: ${(part as { type: string }).type}`);
  }
}

function range(part: Extract<Part, { type: "range" }>, id: string): View {
  const cells = Array.from(part.cells), [first, last] = part.selected;
  checkRange(part.selected, cells.length);
  const x = (i: number) => 16 + i * 20.4;
  const row = cells.map((value, i) => {
    const active = first <= i && i <= last;
    return `<text text-anchor="middle" x="${x(i)}" y="25" font-size="11">${i}</text><rect x="${x(i)-9}" y="36" width="19" height="28" fill="${active ? "#fff0df" : "#fff"}" stroke="${active ? "#b94c00" : "#74889f"}"/><text text-anchor="middle" x="${x(i)}" y="55" font-size="14">${escape(value)}</text>`;
  }).join("");
  const count = `${last - first + 1}${part.unit}`;
  const bracket = `<path class="guide" d="M${x(first)-8} 70v8H${x(last)+9}V70"/><text x="${(x(last)+x(first))/2}" y="103" text-anchor="middle" class="selected" font-size="14">${escape(count)}</text>`;
  const reading = `${part.cells} の位置 ${first}〜${last} → ${cells.slice(first, last + 1).join("")}（${count}）`;
  return figure(part, id, `0 0 ${Math.ceil(x(cells.length - 1) + 20)} 113`, row + bracket, reading);
}

function flow(part: Extract<Part, { type: "flow" }>, id: string): View {
  if (!part.steps.length || part.links.length !== part.steps.length - 1)
    throw new Error("Provide one link label between each pair of steps");
  // Japanese full-width characters occupy about twice the width of Latin letters.
  const textWidth = (s: string) => Array.from(s).reduce((n, c) => n + (c.codePointAt(0)! > 255 ? 14 : 8), 0);
  const drawing: string[] = [], reading: string[] = [];
  let x = 4;
  for (const [i, label] of part.steps.entries()) {
    const width = Math.max(82, textWidth(label) + 20);
    drawing.push(`<rect x="${x}" y="27" width="${width}" height="40" rx="4" fill="#fdfdfe" stroke="#74889f"/><text x="${x + width/2}" y="52" font-size="14" text-anchor="middle">${escape(label)}</text>`);
    reading.push(label);
    x += width;
    if (i < part.links.length) {
      const link = part.links[i], gap = Math.max(38, textWidth(link) - 6);
      drawing.push(`<path class="curve" d="M${x + 3} 47h${gap - 10}m-6 -4 6 4 -6 4"/><text x="${x + gap/2}" y="90" font-size="14" text-anchor="middle"${i === part.focus ? ' class="selected"' : ''}>${escape(link)}</text>`);
      reading.push(` →（${link}）→ `);
      x += gap;
    }
  }
  return figure(part, id, `0 0 ${x + 4} 104`, drawing.join(""), reading.join(""));
}
