import { scaleLinear } from "d3-scale@4.0.2";
import { figure, figurePanel, readingTable, widthOf, type Figure } from "./figure";

type Point = [number, number];
type Axes = [string, string];
type Line = Figure & { type: "line"; axes: Axes; points: Point[]; focus?: number };
type Vector = Figure & { type: "vector"; axes: Axes; components: Point; unit: string };
type Matrix = Figure & { type: "matrix"; values: number[][]; window?: [number, number, number, number] };
type Comparison = Figure & { type: "comparison"; axis: string; conditions: [string, string]; rows: [string, number, number][] };
type Sequence = Figure & { type: "sequence"; actors: string[]; messages: [string, string, string][] };
type Decision = Figure & { type: "decision"; subject: string; branches: [string, string][] };
export type Diagram = Line | Vector | Matrix | Comparison | Sequence | Decision;

const escape = Bun.escapeHTML;
const ink = "#2056a0", accent = "#b94c00", grid = "#cbd6e2";
function label(x: number, y: number, value: string | number, anchor: "start" | "middle" | "end" = "middle", size = 14) {
  return `<text x="${x}" y="${y}" text-anchor="${anchor}" font-size="${size}">${escape(String(value))}</text>`;
}
function rule(x1: number, y1: number, x2: number, y2: number, color = grid, extra = "") {
  return `<line x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}" stroke="${color}" ${extra}/>`;
}
function dot(x: number, y: number, color: string, filled: boolean) {
  return `<circle cx="${x}" cy="${y}" r="4" fill="${filled ? color : "white"}" stroke="${color}" stroke-width="2"/>`;
}
function numericScale(values: number[], range: Point) {
  if (!values.length || !values.every(Number.isFinite)) throw new Error("Expected finite numeric data");
  let low = Math.min(...values), high = Math.max(...values);
  if (low === high) {
    const margin = Math.abs(low) * 0.1 || 1;
    low -= margin;
    high += margin;
  }
  return scaleLinear().domain([low, high]).range(range).nice(4);
}
function checkIndex(i: number, length: number) {
  return Number.isInteger(i) && i >= 0 && i < length;
}

export function lineChart(part: Line, id: string) {
  const { points, axes, focus } = part;
  if (!points.length || points.some((p, i) => p.length !== 2 || (i > 0 && p[0] <= points[i - 1][0])))
    throw new Error("line needs [x,y] pairs in increasing x order");
  if (focus !== undefined && !checkIndex(focus, points.length)) throw new Error("focus must name a point");
  const x = numericScale(points.map(p => p[0]), [0, 1]);
  const y = numericScale(points.map(p => p[1]), [146, 28]);
  const xTicks = x.ticks(4), yTicks = y.ticks(4);
  const left = Math.max(53, ...yTicks.map(v => widthOf(y.tickFormat(4)(v), 12) + 10),
    ...xTicks.map(v => widthOf(x.tickFormat(4)(v), 12) / 2 + 6));
  const right = Math.max(25, ...xTicks.map(v => widthOf(x.tickFormat(4)(v), 12) / 2 + 6));
  const width = Math.max(left + 266 + right, widthOf(axes[0]) + 20, widthOf(axes[1]) + 20);
  const end = width - right;
  x.range([left, end]);
  const drawing = [label(8, 16, axes[1], "start"), label((left + end) / 2, 192, axes[0])];
  for (const v of yTicks) drawing.push(rule(left, y(v), end, y(v)), label(left - 7, y(v) + 4, y.tickFormat(4)(v), "end", 12));
  for (const v of xTicks) drawing.push(rule(x(v), 146, x(v), 151), label(x(v), 167, x.tickFormat(4)(v), "middle", 12));
  drawing.push(rule(left, 28, left, 146, ink), rule(left, 146, end, 146, ink));
  drawing.push(`<polyline points="${points.map(([a,b]) => `${x(a)},${y(b)}`).join(" ")}" class="curve"/>`);
  for (const [i, [a,b]] of points.entries()) {
    drawing.push(dot(x(a), y(b), i === focus ? accent : ink, i === focus));
  }
  let reading = readingTable(axes, points);
  if (focus !== undefined) reading += `\n\n注目点　(${points[focus].join(", ")})`;
  return figure(part, id, `0 0 ${width} 201`, drawing.join(""), reading, width > 370 ? Math.round(width * 0.86) : undefined);
}

export function vector(part: Vector, id: string) {
  const [a, b] = part.components;
  if (part.components.length !== 2 || !Number.isFinite(a) || !Number.isFinite(b)) throw new Error("vector needs two finite components");
  const unit = part.unit, origin = [167, 100];
  const scale = 69 / (Math.max(Math.abs(a), Math.abs(b)) || 1);
  const [ox, oy] = origin, x = ox + a * scale, y = oy - b * scale;
  const length = Number(Math.hypot(a, b).toPrecision(8));
  const drawing = [rule(20, oy, 314, oy), rule(ox, 14, ox, 181), label(322, oy + 5, part.axes[0], "start"), label(ox - 7, 17, part.axes[1], "end"), label(ox - 7, oy + 16, 0, "end", 12)];
  drawing.push(rule(ox, oy, x, oy, accent, 'stroke-width="3"'), rule(x, oy, x, y, accent, 'stroke-width="2" stroke-dasharray="4 3"'));
  if (a || b) {
    drawing.push(`<defs><marker id="${id}-head" viewBox="0 0 10 8" refX="9" refY="4" markerWidth="5" markerHeight="5" orient="auto"><path d="M0 0L10 4L0 8Z" fill="${ink}"/></marker></defs>`);
    drawing.push(rule(ox, oy, x, y, ink, `stroke-width="3" marker-end="url(#${id}-head)"`));
  } else drawing.push(dot(ox, oy, ink, true));
  const tip = `(${a}, ${b})`, tipX = x + (a < 0 ? -9 : 9);
  drawing.push(label(tipX, y + (b < 0 ? 16 : -7), tip, a < 0 ? "end" : "start"));
  const legend = `${part.axes[0]} = ${a}　　${part.axes[1]} = ${b}　　大きさ = ${length} ${unit}`;
  const left = Math.min(0, ox - 15 - widthOf(part.axes[1]), tipX - (a < 0 ? widthOf(tip) : 0) - 8);
  const right = Math.max(350, 330 + widthOf(part.axes[0]), tipX + (a < 0 ? 0 : widthOf(tip)) + 8);
  const width = Math.max(right - left, widthOf(legend) + 20);
  drawing.push(label(left + width/2, 205, legend));
  const reading = readingTable([...part.axes.map(axis => `${axis} (${unit})`), `大きさ (${unit})`], [[a, b, length]]);
  return figure(part, id, `${left} 0 ${width} 218`, drawing.join(""), reading, width > 370 ? Math.round(width * 0.86) : undefined);
}

export function matrix(part: Matrix, id: string) {
  const values = part.values, rows = values.length, cols = values[0]?.length;
  if (!cols || values.some(row => row.length !== cols || !row.every(Number.isFinite))) throw new Error("matrix needs a rectangular numeric grid");
  const window = part.window;
  if (window) {
    const [r, c, h, w] = window;
    if (window.length !== 4 || !checkIndex(r, rows) || !checkIndex(c, cols) || !Number.isInteger(h) || !Number.isInteger(w) || h < 1 || w < 1 || r + h > rows || c + w > cols)
      throw new Error("window [row,column,height,width] must fit inside the matrix");
  }
  const data = values.flat(), lo = Math.min(...data), hi = Math.max(...data);
  const color = scaleLinear<string>().domain([lo, hi]).range(["#fff", "#a8c8ed"]);
  const cell = Math.max(40, ...data.map(v => widthOf(String(v)) + 14));
  const left = 40, top = 34, height = 30;
  const drawing = [label(24, 20, "列", "end", 12), label(24, 39, "行", "end", 12)];
  for (let col = 0; col < cols; col++) drawing.push(label(left + (col + 0.5) * cell, 23, col, "middle", 12));
  for (const [r, row] of values.entries()) {
    drawing.push(label(26, top + (r+0.5)*height + 5, r, "end", 12));
    for (const [c,v] of row.entries()) {
      const x = left + c * cell, y = top + r * height;
      drawing.push(`<rect x="${x}" y="${y}" width="${cell}" height="${height}" fill="${color(v)}" stroke="${grid}"/>`, label(x + cell/2, y + height/2 + 5, v));
    }
  }
  let reading = readingTable(["行 / 列", ...Array.from({length:cols}, (_, c) => String(c))], values.map((row,r) => [r,...row]));
  if (window) {
    const [r,c,h,w] = window;
    drawing.push(`<rect x="${left+c*cell+1}" y="${top+r*height+1}" width="${w*cell-2}" height="${h*height-2}" fill="none" stroke="${accent}" stroke-width="3" stroke-dasharray="7 3"/>`);
    reading += `\n\n選択範囲　行 ${r}〜${r+h-1}、列 ${c}〜${c+w-1}`;
  }
  const width = left + cell * cols + 18;
  return figure(part, id, `0 0 ${width} ${top + height * rows + 9}`, drawing.join(""), reading, width > 370 ? Math.round(width * 0.86) : undefined);
}

export function comparison(part: Comparison, id: string) {
  if (!part.rows.length || part.conditions.length !== 2 || part.rows.some(row => row.length !== 3))
    throw new Error("comparison needs two condition labels and rows of [label, first, second]");
  const [before, after] = part.conditions;
  const legend = `○ ${before}　　 ◆ ${after}`;
  const width = Math.max(336, widthOf(legend) + 20, widthOf(part.axis) + 20,
    ...part.rows.map(([name, a, b]) => widthOf(name) + widthOf(`${a} → ${b}`) + 40));
  const pad = 29, end = width - pad;
  const scale = numericScale(part.rows.flatMap(([,a,b]) => [a,b]), [pad, end]);
  const axisY = 39 + 51 * part.rows.length;
  const drawing = [label(width / 2, 17, legend)];
  for (const v of scale.ticks(4)) {
    drawing.push(rule(scale(v), 39, scale(v), axisY), label(scale(v), axisY + 17, scale.tickFormat(4)(v), "middle", 12));
  }
  for (const [i, [name, a, b]] of part.rows.entries()) {
    const y = 60 + i * 51, ax = scale(a), bx = scale(b);
    drawing.push(label(pad, y - 9, name, "start"), label(end, y - 9, `${a} → ${b}`, "end"),
      rule(ax, y, bx, y, ink, 'stroke-width="2"'), dot(ax, y, ink, false),
      `<path d="M${bx} ${y-3.5}l3.5 3.5 -3.5 3.5 -3.5 -3.5Z" fill="${accent}"/>`);
  }
  drawing.push(rule(pad, axisY, end, axisY, ink), label(width/2, axisY + 38, part.axis));
  return figure(part, id, `0 0 ${width} ${axisY+46}`, drawing.join(""), `${part.axis}\n\n${readingTable(["対象", before, after], part.rows)}`, width > 370 ? Math.round(width * 0.86) : undefined);
}

function wrap(value: string, width: number) {
  const lines: string[] = [];
  for (const paragraph of value.split("\n")) {
    let line = "";
    for (const ch of paragraph) {
      if (line && widthOf(line + ch, 13) > width) {
        lines.push(line);
        line = "";
      }
      line += ch;
    }
    lines.push(line);
  }
  return lines;
}

export function sequence(part: Sequence, id: string) {
  const { actors, messages } = part;
  if (!actors.length || !messages.length || new Set(actors).size !== actors.length)
    throw new Error("sequence needs distinct actors and at least one message");
  const gap = Math.max(120, ...actors.map(a => widthOf(a) + 18));
  const margin = Math.max(43, ...actors.map(a => widthOf(a) / 2 + 8));
  const lane = (i: number) => margin + i * gap;
  const events: string[] = [], readings: string[] = [];
  let y = 39, width = lane(actors.length - 1) + margin;
  for (const [i, [from, to, message]] of messages.entries()) {
    const sender = actors.indexOf(from), receiver = actors.indexOf(to);
    if (sender < 0 || receiver < 0) throw new Error(`Unknown sequence actor in ${from} → ${to}`);
    const a = lane(sender), b = lane(receiver), loop = sender === receiver;
    const lines = wrap(message, loop ? gap - 12 : Math.abs(b - a) - 12);
    const center = loop ? a + gap / 2 : (a + b) / 2;
    for (const line of lines) {
      events.push(`<g class="message-label">${label(center, y, line, "middle", 13)}</g>`);
      y += 16;
    }
    const top = y - 9;
    const path = loop ? `M${a} ${top}h${gap/2}v13H${b+2}` : `M${a} ${top}H${b - Math.sign(b-a)*2}`;
    events.push(`<path d="${path}" stroke="${ink}" stroke-width="1.8" fill="none" marker-end="url(#${id}-arrow)"/>`);
    if (loop) width = Math.max(width, a + gap + 6);
    y += loop ? 35 : 21;
    readings.push(`${i + 1}. ${from} → ${to}　${message}`);
  }
  const drawing = [`<defs><marker id="${id}-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="5" markerHeight="5" orient="auto"><path d="M0 0L8 4L0 8Z" fill="${ink}"/></marker></defs>`];
  for (const [i, actor] of actors.entries()) {
    drawing.push(rule(lane(i), 23, lane(i), y-17, "#74889f", 'stroke-dasharray="3 4"'), label(lane(i), 16, actor));
  }
  return figure(part, id, `0 0 ${width} ${y-10}`, drawing.concat(events).join(""), readings.join("\n"), width > 370 ? Math.round(width * 0.86) : undefined);
}

export function decision(part: Decision) {
  if (!part.branches.length || part.branches.some(pair => pair.length !== 2))
    throw new Error("decision needs [condition, outcome] branches");
  const branches = part.branches.map(([condition, outcome]) =>
    `<li><span class="case-condition">${escape(condition)}</span><span aria-hidden="true">→</span><strong>${escape(outcome)}</strong></li>`);
  const panel = `<div class="decision-tree" role="group" aria-label="${escape(part.title)}"><b>${escape(part.subject)}</b><ul>${branches.join("")}</ul></div>`;
  return figurePanel(part, panel, `${part.subject}\n\n${readingTable(["条件", "結果"], part.branches)}`);
}
