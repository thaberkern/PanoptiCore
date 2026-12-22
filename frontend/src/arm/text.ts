export const NODE_FONT_SIZE = 13;
export const NODE_LINE_HEIGHT = 18;
export const EDGE_FONT_SIZE = 11;

let context: CanvasRenderingContext2D | null | undefined;

/** Width in px in the UI font; estimated where no canvas exists (unit tests). */
export function measureText(text: string, fontSize: number): number {
  if (context === undefined) {
    context = typeof document === "undefined" ? null : document.createElement("canvas").getContext("2d");
  }
  if (!context) return text.length * fontSize * 0.6;
  const family = getComputedStyle(document.documentElement).getPropertyValue("--font") || "sans-serif";
  context.font = `${fontSize}px ${family}`;
  return context.measureText(text).width;
}

/** Breaks text at spaces; a single word that is too long is shortened with an ellipsis. */
export function wrapText(text: string, maxWidth: number, fontSize: number): string[] {
  const lines: string[] = [];
  let line = "";
  for (const word of text.split(/\s+/).filter(Boolean)) {
    const next = line ? `${line} ${word}` : word;
    if (measureText(next, fontSize) <= maxWidth) {
      line = next;
      continue;
    }
    if (line) lines.push(line);
    line = word;
    if (measureText(line, fontSize) > maxWidth) {
      while (line.length > 1 && measureText(`${line}…`, fontSize) > maxWidth) line = line.slice(0, -1);
      line += "…";
    }
  }
  if (line) lines.push(line);
  return lines;
}
