export type Figure = { figure: number; title: string; caption: string };
export type View = { html: string; markdown: string };

export function figurePanel(part: Figure, content: string, reading: string): View {
  const number = Bun.escapeHTML(String(part.figure));
  return {
    html: `<figure class="plate">${content}<figcaption><b>図${number}</b>　${Bun.escapeHTML(part.caption)}</figcaption></figure>`,
    markdown: `**${part.title}**\n\n${reading}\n\n図${part.figure}　${part.caption}`,
  };
}

export function figure(part: Figure, id: string, box: string, drawing: string, reading: string, minWidth?: number): View {
  const svg = `<svg viewBox="${box}" role="img" aria-labelledby="${id}" aria-describedby="${id}-desc"${minWidth ? ` style="min-width:${minWidth}px"` : ""}><title id="${id}">${Bun.escapeHTML(part.title)}</title><desc id="${id}-desc">${Bun.escapeHTML(reading)}</desc>${drawing}</svg>`;
  const content = minWidth ? `<div class="figure-scroll" tabindex="0" aria-label="${Bun.escapeHTML(part.title)}">${svg}</div>` : svg;
  return figurePanel(part, content, reading);
}

export function widthOf(text: string, size = 14) {
  return Array.from(text).reduce((w, c) => w + (c.codePointAt(0)! > 255 ? size : size * 0.62), 0);
}

export function readingTable(headings: string[], rows: (string | number)[][]) {
  const line = (cells: (string | number)[]) => "| " + cells.map(cell => Bun.escapeHTML(String(cell)).replaceAll("\\", "\\\\").replaceAll("|", "\\|").replace(/\r?\n/g, " ")).join(" | ") + " |";
  return [line(headings), line(headings.map(() => "---")), ...rows.map(line)].join("\n");
}
