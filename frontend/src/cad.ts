export type Vertex = { x: number; y: number; bulge?: number };
export type Shape = {
  kind: "line" | "poly" | "circle" | "arc" | "text";
  layer: string;
  points: Vertex[];
  closed?: boolean;
  radius?: number;
  start?: number;
  end?: number;
  height?: number;
  text?: string;
};
export type Drawing = { shapes: Shape[]; hidden: string[] };
type Pair = [number, string];
export function parseDXF(raw: string): Drawing {
  if (raw.length > 4 * 1024 * 1024 || raw.includes("\0"))
    throw Error("仅支持 4 MiB 以内的文本 DXF");
  const lines = raw.replace(/^\uFEFF/, "").split(/\r\n|\n|\r/);
  if (lines.length > 650000) throw Error("DXF 数据项过多");
  const shapes: Shape[] = [];
  let layerNames = new Set<string>(),
    pointCount = 0,
    section = "",
    kind = "",
    pairs: Pair[] = [],
    sequence: Shape | undefined;
  const add = (s: Shape) => {
    pointCount += s.points.length;
    layerNames.add(s.layer);
    if (shapes.length >= 12000 || pointCount > 60000 || layerNames.size > 256)
      throw Error("CAD 图元、图层或顶点超过上限");
    shapes.push(s);
  };
  const flush = () => {
    const val = (k: number) => pairs.find(([n]) => n === k)?.[1];
    const num = (k: number, d?: number) => {
      const v = val(k);
      return v === undefined ? (d ?? NaN) : Number(v);
    };
    if (kind === "SECTION") {
      section = val(2) || "";
      return;
    }
    if (kind === "ENDSEC") {
      section = "";
      sequence = undefined;
      return;
    }
    if (section !== "ENTITIES") return;
    const pt = { x: num(10), y: num(20) },
      layer = val(8) || "0",
      valid = (n: number) => Number.isFinite(n) && Math.abs(n) <= 1e10;
    const good = (p: Vertex) => valid(p.x) && valid(p.y) && valid(p.bulge ?? 0);
    if (layer.length > 160) throw Error("CAD 图层名过长");
    if (kind === "POLYLINE") {
      sequence = {
        kind: "poly",
        layer,
        points: [],
        closed: !!(num(70, 0) & 1),
      };
      return;
    }
    if (kind === "VERTEX") {
      if (sequence && good(pt)) {
        if (sequence.points.length >= 60000) throw Error("多段线顶点过多");
        sequence.points.push({ ...pt, bulge: num(42, 0) });
      }
      return;
    }
    if (kind === "SEQEND") {
      if (sequence && sequence.points.length >= 2) add(sequence);
      sequence = undefined;
      return;
    }
    if (kind === "LWPOLYLINE") {
      const points: Vertex[] = [];
      let p: Vertex | undefined;
      for (const [k, v] of pairs) {
        if (k === 10) {
          p = { x: +v, y: NaN };
          points.push(p);
        } else if (p && k === 20) p.y = +v;
        else if (p && k === 42) p.bulge = +v;
      }
      if (points.length >= 2 && points.every(good))
        add({ kind: "poly", layer, points, closed: !!(num(70, 0) & 1) });
      return;
    }
    if (!good(pt)) return;
    if (kind === "LINE") {
      const last = { x: num(11), y: num(21) };
      if (good(last)) add({ kind: "line", layer, points: [pt, last] });
    }
    if (kind === "CIRCLE" || kind === "ARC") {
      const radius = num(40),
        start = num(50, 0),
        end = num(51, 360);
      if (valid(radius) && radius > 0 && valid(start) && valid(end))
        add({
          kind: kind === "ARC" ? "arc" : "circle",
          layer,
          points: [pt],
          radius,
          start,
          end,
        });
    }
    if (kind === "TEXT" || kind === "MTEXT") {
      const text = pairs
        .filter(([k]) => k === 1 || k === 3)
        .map((x) => x[1])
        .join("")
        .replace(/\\P/g, "\n")
        .replace(/\\[A-Za-z][^;{}]*;/g, "")
        .replace(/[{}]/g, "")
        .slice(0, 2048);
      const height = num(40, 1),
        start = num(50, 0);
      if (text && valid(height) && height > 0 && valid(start))
        add({ kind: "text", layer, points: [pt], height, text, start });
    }
  };
  for (let i = 0; i + 1 < lines.length; i += 2) {
    const key = lines[i].trim();
    if (!/^\d{1,4}$/.test(key)) throw Error("DXF 组码无效");
    const k = +key,
      v = lines[i + 1].trim();
    if (k === 0) {
      flush();
      kind = v;
      pairs = [];
    } else pairs.push([k, v]);
  }
  flush();
  if (!shapes.length) throw Error("图纸中没有支持的二维图元");
  return { shapes, hidden: [] };
}
const esc = (s: string) =>
  s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/[\x00-\x08\x0b\x0c\x0e-\x1f]/g, "");
const rad = (x: number) => (x * Math.PI) / 180;
export function drawingImage(d: Drawing, light: boolean) {
  let x0 = Infinity,
    y0 = Infinity,
    x1 = -Infinity,
    y1 = -Infinity;
  const bound = (x: number, y: number) => {
    x0 = Math.min(x, x0);
    y0 = Math.min(-y, y0);
    x1 = Math.max(x, x1);
    y1 = Math.max(-y, y1);
  };
  const hidden = new Set(d.hidden),
    items: string[] = [];
  for (const s of d.shapes) {
    const { x, y } = s.points[0];
    for (const p of s.points) bound(p.x, p.y);
    let tag = "";
    if (s.kind === "poly" || s.kind === "line") {
      let path = "M" + x + " " + -y;
      const n = s.points.length;
      for (let i = 1; i < n + (s.closed ? 1 : 0); i++) {
        const prev = s.points[i - 1],
          next = s.points[i % n],
          b = prev.bulge || 0,
          dx = next.x - prev.x,
          dy = next.y - prev.y;
        if (Math.abs(b) > 1e-8 && (dx || dy)) {
          const radius = (Math.hypot(dx, dy) * (1 + b * b)) / (4 * Math.abs(b));
          const cx = (prev.x + next.x) / 2 - (dy * (1 - b * b)) / (4 * b),
            cy = (prev.y + next.y) / 2 + (dx * (1 - b * b)) / (4 * b);
          // Include the midpoint on the arc without stretching the view for shallow curves.
          bound(
            (prev.x + next.x) / 2 + (dy * b) / 2,
            (prev.y + next.y) / 2 - (dx * b) / 2,
          );
          if (Math.abs(b) >= 1) {
            bound(cx - radius, cy - radius);
            bound(cx + radius, cy + radius);
          }
          path +=
            " A" +
            radius +
            " " +
            radius +
            " 0 " +
            (Math.abs(b) > 1 ? 1 : 0) +
            " " +
            (b > 0 ? 0 : 1) +
            " " +
            next.x +
            " " +
            -next.y;
        } else path += " L" + next.x + " " + -next.y;
      }
      tag = '<path d="' + path + '"/>';
    } else if (s.kind === "arc" || s.kind === "circle") {
      const r = s.radius!;
      bound(x - r, y - r);
      bound(x + r, y + r);
      if (s.kind === "circle")
        tag = '<circle cx="' + x + '" cy="' + -y + '" r="' + r + '"/>';
      else {
        const a = rad(s.start!),
          b = rad(s.end!),
          large = (((s.end! - s.start!) % 360) + 360) % 360 > 180 ? 1 : 0;
        tag =
          '<path d="M' +
          (x + r * Math.cos(a)) +
          " " +
          (-y - r * Math.sin(a)) +
          " A" +
          r +
          " " +
          r +
          " 0 " +
          large +
          " 0 " +
          (x + r * Math.cos(b)) +
          " " +
          (-y - r * Math.sin(b)) +
          '"/>';
      }
    } else {
      const h = s.height!,
        lines = (s.text || "").split("\n");
      bound(x + Math.max(...lines.map((l) => l.length)) * h * 0.7, y + h);
      bound(x, y - lines.length * h);
      tag =
        '<text transform="translate(' +
        x +
        " " +
        -y +
        ") rotate(" +
        -(s.start || 0) +
        ')" font-size="' +
        h +
        '" fill="currentColor" stroke="none">' +
        lines
          .map(
            (l, i) =>
              '<tspan x="0" dy="' +
              (i ? 1.2 * h : 0) +
              '">' +
              esc(l) +
              "</tspan>",
          )
          .join("") +
        "</text>";
    }
    if (!hidden.has(s.layer)) items.push(tag);
  }
  const edge = Math.max(x1 - x0, y1 - y0, 1),
    pad = edge * 0.025,
    w = x1 - x0 + 2 * pad,
    h = y1 - y0 + 2 * pad,
    ink = light ? "#173c48" : "#c9e3e9",
    bg = light ? "#f8fbfc" : "#131d24";
  const svg =
    '<svg xmlns="http://www.w3.org/2000/svg" width="' +
    Math.max(1, Math.round((2400 * w) / Math.max(w, h))) +
    '" height="' +
    Math.max(1, Math.round((2400 * h) / Math.max(w, h))) +
    '" viewBox="' +
    [x0 - pad, y0 - pad, w, h].join(" ") +
    '"><rect x="' +
    (x0 - pad) +
    '" y="' +
    (y0 - pad) +
    '" width="' +
    w +
    '" height="' +
    h +
    '" fill="' +
    bg +
    '"/><g color="' +
    ink +
    '" fill="none" stroke="' +
    ink +
    '" stroke-width="' +
    edge / 1200 +
    '">' +
    items.join("") +
    "</g></svg>";
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}
