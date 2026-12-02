import DxfParser from "dxf-parser";
import type {
  IEntity,
  ILineEntity,
  ILwpolylineEntity,
  ICircleEntity,
  IArcEntity,
  IInsertEntity,
  ITextEntity,
  IMtextEntity,
} from "dxf-parser";

export type Vertex = { x: number; y: number; bulge?: number };
export type Shape = {
  kind: "line" | "poly" | "arc" | "circle" | "text";
  layer: string;
  points: Vertex[];
  closed?: boolean;
  radius?: number;
  start?: number;
  end?: number;
  height?: number;
  text?: string;
};
export type Drawing = { shapes: Shape[]; hidden: string[] | null };
type RecordDXF = { name: string; fields: [number, string][] };
type Block = { origin: Vertex; source: RecordDXF[]; entities?: IEntity[] };
type Transform = {
  a: number;
  b: number;
  c: number;
  d: number;
  x: number;
  y: number;
};
const identity: Transform = { a: 1, b: 0, c: 0, d: 1, x: 0, y: 0 };
const tau = 2 * Math.PI;
const deg = Math.PI / 180;
const tooLarge = "图纸超出手机容量，请按楼层或图层拆分后再导入。";
function bad(): never {
  throw Error("DXF 结构或坐标无效，请重新导出文本格式的二维 DXF。");
}
function size(value: string) {
  // Count UTF-8 bytes without allocating a Blob for every layer and label on a large plan.
  let n = 0;
  for (let i = 0; i < value.length; i++) {
    const c = value.charCodeAt(i);
    if (c < 128) n++;
    else if (c < 2048) n += 2;
    else if (
      c >= 0xd800 &&
      c <= 0xdbff &&
      i + 1 < value.length &&
      value.charCodeAt(i + 1) >= 0xdc00 &&
      value.charCodeAt(i + 1) <= 0xdfff
    ) {
      n += 4;
      i++;
    } else n += 3;
  }
  return n;
}
function bounded(n: number) {
  if (!Number.isFinite(n) || Math.abs(n) > 1e10) bad();
  return n;
}
function field(rec: RecordDXF, code: number, fallback = "") {
  const pair = rec.fields.find((f) => f[0] === code);
  return pair ? pair[1] : fallback;
}
function numeric(raw: string) {
  if (!/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(raw)) bad();
  return bounded(Number(raw));
}
function decoded(value: string) {
  return value.replace(/\\U\+([0-9A-F]{4})/gi, (_, s: string) =>
    String.fromCharCode(parseInt(s, 16)),
  );
}
function records(text: string): RecordDXF[] {
  if (text.length > 4 * 1024 * 1024 || size(text) > 4 * 1024 * 1024)
    throw Error("DXF 最大支持 4 MiB。");
  if (text.indexOf("\0") >= 0 || text.indexOf("AutoCAD Binary DXF") === 0)
    throw Error("请导出 ASCII 文本 DXF，当前文件是二进制格式。");
  let end = text.length;
  while (
    end > 0 &&
    (text.charCodeAt(end - 1) === 10 || text.charCodeAt(end - 1) === 13)
  )
    end--;
  const lines = text
    .slice(text.charCodeAt(0) === 0xfeff ? 1 : 0, end)
    .split(/\r\n|\n|\r/, 500001);
  if (lines.length > 500000) throw Error(tooLarge);
  if (lines.length % 2) bad();
  const out: RecordDXF[] = [];
  for (let i = 0; i < lines.length; i += 2) {
    const raw = lines[i].trim(),
      value = lines[i + 1].trim();
    if (!/^\d{1,4}$/.test(raw) || value.length > 16384) bad();
    const code = Number(raw);
    if (code === 0) out.push({ name: value.toUpperCase(), fields: [] });
    else if (code !== 999) {
      if (!out.length) bad();
      out[out.length - 1].fields.push([code, value]);
    }
  }
  if (out[out.length - 1]?.name !== "EOF") bad();
  return out;
}
const accepted = new Set([
  "LINE",
  "LWPOLYLINE",
  "CIRCLE",
  "ARC",
  "INSERT",
  "TEXT",
  "MTEXT",
]);
// Feed the library bounded, known geometry groups. Classic POLYLINE sequences are validated
// before conversion, so a missing SEQEND or an oversized declared vertex count cannot stall it.
function entities(input: RecordDXF[], skip: (name: string) => void): IEntity[] {
  const body: string[] = [];
  const add = (code: number, value: string) => {
    body.push(String(code), value);
  };
  for (let i = 0; i < input.length; i++) {
    let r = input[i];
    if (r.name === "POLYLINE") {
      const verts: RecordDXF[] = [];
      while (input[i + 1]?.name === "VERTEX") verts.push(input[++i]);
      if (input[++i]?.name !== "SEQEND") bad();
      if (Number(field(r, 70, "0")) & (2 | 4 | 8 | 16 | 64)) {
        skip("三维或拟合 POLYLINE");
        continue;
      }
      const fields = r.fields.filter(
        (x) => [8, 60, 67, 70, 210, 220, 230].indexOf(x[0]) >= 0,
      );
      fields.push([90, String(verts.length)]);
      for (const v of verts)
        for (const key of [10, 20, 42]) {
          const value = field(v, key);
          if (value !== "") fields.push([key, value]);
        }
      r = { name: "LWPOLYLINE", fields };
    }
    if (!accepted.has(r.name)) {
      skip(/^[A-Z0-9_]{1,40}$/.test(r.name) ? r.name : "未知实体");
      continue;
    }
    if (field(r, 67, "0") !== "0" || field(r, 60, "0") !== "0") continue;
    if (
      numeric(field(r, 210, "0")) !== 0 ||
      numeric(field(r, 220, "0")) !== 0 ||
      numeric(field(r, 230, "1")) !== 1
    ) {
      skip("非平面挤出 " + r.name);
      continue;
    }
    add(0, r.name);
    const layer = decoded(field(r, 8, "0"));
    if (size(layer) > 200) throw Error(tooLarge);
    add(8, layer);
    if (r.name === "LWPOLYLINE") {
      const expected = numeric(field(r, 90));
      const vertices = r.fields.filter(
        ([k]) => k === 10 || k === 20 || k === 42,
      );
      const count = vertices.filter(([k]) => k === 10).length;
      if (expected !== count || count < 2) bad();
      if (count > 60000) throw Error(tooLarge);
      add(70, String(numeric(field(r, 70, "0"))));
      add(90, String(count));
      let state = 0;
      for (const [k, value] of vertices) {
        if (k === 10) {
          if (state === 1) bad();
          state = 1;
        }
        if (k === 20) {
          if (state !== 1) bad();
          state = 2;
        }
        if (k === 42 && state !== 2) bad();
        add(k, String(numeric(value)));
      }
      if (state !== 2) bad();
    } else {
      for (const [k, v] of r.fields) {
        if (k === 1 || k === 2 || k === 3) add(k, v);
        else if (
          [
            10, 20, 30, 11, 21, 31, 40, 41, 42, 44, 45, 50, 51, 70, 71, 72, 73,
          ].indexOf(k) >= 0
        )
          add(k, String(numeric(v)));
      }
    }
  }
  if (!body.length) return [];
  try {
    return (
      new DxfParser().parseSync(
        "0\nSECTION\n2\nENTITIES\n" + body.join("\n") + "\n0\nENDSEC\n0\nEOF",
      )?.entities || []
    );
  } catch {
    return bad();
  }
}
function pt(t: Transform, p: Vertex): Vertex {
  if (!p || !Number.isFinite(p.x) || !Number.isFinite(p.y)) bad();
  const out: Vertex = {
    x: bounded(t.a * p.x + t.c * p.y + t.x),
    y: bounded(t.b * p.x + t.d * p.y + t.y),
  };
  if (p.bulge)
    out.bulge = bounded(p.bulge) * (t.a * t.d - t.b * t.c < 0 ? -1 : 1);
  return out;
}
function compose(t: Transform, n: Transform): Transform {
  const origin = pt(t, n);
  return {
    a: t.a * n.a + t.c * n.b,
    b: t.b * n.a + t.d * n.b,
    c: t.a * n.c + t.c * n.d,
    d: t.b * n.c + t.d * n.d,
    x: origin.x,
    y: origin.y,
  };
}
function positive(value: number) {
  if (bounded(value) <= 0) bad();
  return value;
}
function mod(rad: number) {
  return ((rad % tau) + tau) % tau;
}

export function parseDxf(text: string): {
  drawing: Drawing;
  warnings: string[];
} {
  const omissions = new Map<string, number>(),
    hidden = new Set<string>(),
    blocks = new Map<string, Block>();
  const skip = (name: string) => {
    const key = name.slice(0, 60);
    if (!omissions.has(key) && omissions.size >= 32) {
      omissions.set("其他实体", 1);
      return;
    }
    omissions.set(key, (omissions.get(key) || 0) + 1);
  };
  const model: RecordDXF[] = [];
  let section = "",
    blockName = "",
    origin: Vertex = { x: 0, y: 0 },
    insideBlock = false,
    blockRecords: RecordDXF[] = [];
  for (const r of records(text)) {
    if (r.name === "SECTION") {
      if (section) bad();
      section = field(r, 2);
      continue;
    }
    if (r.name === "ENDSEC") {
      if (!section || insideBlock) bad();
      section = "";
      continue;
    }
    if (r.name === "EOF") {
      if (section) bad();
      break;
    }
    if (section === "TABLES" && r.name === "LAYER") {
      if (numeric(field(r, 62, "7")) < 0 || numeric(field(r, 70, "0")) & 1)
        hidden.add(decoded(field(r, 2, "0")));
    } else if (section === "BLOCKS") {
      if (r.name === "BLOCK") {
        if (insideBlock || blocks.size >= 512) throw Error(tooLarge);
        insideBlock = true;
        blockName = field(r, 2).toUpperCase();
        origin = {
          x: numeric(field(r, 10, "0")),
          y: numeric(field(r, 20, "0")),
        };
        blockRecords = [];
      } else if (r.name === "ENDBLK") {
        if (!insideBlock) bad();
        blocks.set(blockName, {
          origin,
          source: blockRecords,
        });
        insideBlock = false;
      } else if (insideBlock) blockRecords.push(r);
    } else if (section === "ENTITIES") model.push(r);
  }
  const shapes: Shape[] = [],
    layers = new Set<string>();
  let points = 0,
    totalText = 0,
    visits = 0;
  function push(s: Shape) {
    points += s.points.length;
    layers.add(s.layer);
    totalText += size(s.layer) + size(s.text || "");
    if (
      shapes.length >= 12000 ||
      points > 60000 ||
      totalText > 1048576 ||
      layers.size > 256 ||
      size(s.text || "") > 4096
    )
      throw Error(tooLarge);
    shapes.push(s);
  }
  function visit(
    items: IEntity[],
    t: Transform,
    parent: string,
    path: Set<string>,
  ) {
    const scale = Math.sqrt(t.a * t.a + t.b * t.b);
    for (const e of items) {
      if (++visits > 65000) throw Error(tooLarge);
      const layer =
        e.layer && e.layer !== "0" && !hidden.has(parent) ? e.layer : parent;
      if (e.type === "INSERT") {
        const ins = e as IInsertEntity,
          key = ins.name?.toUpperCase(),
          blk = blocks.get(key);
        if (!blk) {
          skip("未附图块 INSERT");
          continue;
        }
        const sx = ins.xScale ?? 1,
          sy = ins.yScale ?? 1;
        if (!sx || Math.abs(sx) !== Math.abs(sy)) {
          skip("非等比 INSERT");
          continue;
        }
        if (path.size >= 12 || path.has(key))
          throw Error("图块嵌套过深或循环引用，请先在 CAD 中分解图块。");
        const rows = ins.rowCount ?? 1,
          cols = ins.columnCount ?? 1;
        if (
          !Number.isInteger(rows) ||
          !Number.isInteger(cols) ||
          rows <= 0 ||
          cols <= 0 ||
          rows * cols > 1024 ||
          visits + rows * cols > 65000
        )
          throw Error(tooLarge);
        const a = (ins.rotation || 0) * deg,
          cos = Math.cos(a),
          sin = Math.sin(a);
        if (!ins.position) bad();
        const local = {
          a: cos * sx,
          b: sin * sx,
          c: -sin * sy,
          d: cos * sy,
          x: 0,
          y: 0,
        };
        // Real CAD files carry unused model/paper definitions and symbol libraries.
        // Parse only blocks reached by a visible insertion, once per block.
        const children =
          blk.entities || (blk.entities = entities(blk.source, skip));
        path.add(key);
        for (let j = 0; j < rows; j++)
          for (let i = 0; i < cols; i++) {
            visits++;
            const dx = i * (ins.columnSpacing || 0),
              dy = j * (ins.rowSpacing || 0);
            local.x =
              ins.position.x +
              cos * dx -
              sin * dy -
              local.a * blk.origin.x -
              local.c * blk.origin.y;
            local.y =
              ins.position.y +
              sin * dx +
              cos * dy -
              local.b * blk.origin.x -
              local.d * blk.origin.y;
            visit(children, compose(t, local), layer, path);
          }
        path.delete(key);
        continue;
      }
      if (e.type === "LINE" || e.type === "LWPOLYLINE") {
        const geom = e as ILineEntity | ILwpolylineEntity;
        if (geom.vertices.length < 2) bad();
        push({
          kind: e.type === "LINE" ? "line" : "poly",
          layer,
          points: geom.vertices.map((p) => pt(t, p)),
          closed: !!(geom as ILwpolylineEntity).shape,
        });
        continue;
      }
      if (e.type === "CIRCLE" || e.type === "ARC") {
        const g = e as IArcEntity | ICircleEntity,
          center = g.center,
          r = positive(g.radius);
        if (!center) bad();
        if (e.type === "CIRCLE") {
          push({
            kind: "circle",
            layer,
            points: [pt(t, center)],
            radius: positive(r * scale),
          });
          continue;
        }
        const a = bounded(g.startAngle),
          delta = mod(bounded(g.endAngle) - a);
        if (!delta) {
          skip("零长度 ARC");
          continue;
        }
        // Carry an imported arc as exact bulges; desktop readers need no start/end angle convention.
        const steps = Math.ceil(delta / Math.PI),
          vertices: Vertex[] = [];
        for (let i = 0; i <= steps; i++) {
          const ang = a + (delta * i) / steps;
          vertices.push(
            pt(t, {
              x: center.x + r * Math.cos(ang),
              y: center.y + r * Math.sin(ang),
              bulge: i < steps ? Math.tan(delta / steps / 4) : 0,
            }),
          );
        }
        push({ kind: "poly", layer, points: vertices });
        continue;
      }
      const isM = e.type === "MTEXT",
        g = e as IMtextEntity & ITextEntity;
      if (g.rotation || t.b || t.c) skip("文字旋转（已转水平标注）");
      const plain = decoded(g.text || "");
      const label = isM
        ? plain
            .replace(/\\P/g, "\n")
            .replace(/\\[ACFHQTWacfhtqw][^;]*;/g, "")
            .replace(/[{}]/g, "")
        : plain;
      push({
        kind: "text",
        layer,
        points: [pt(t, isM ? g.position : g.startPoint)],
        height: positive((isM ? g.height : g.textHeight) * scale),
        text: label,
      });
    }
  }
  visit(entities(model, skip), identity, "0", new Set());
  const warnings: string[] = [];
  if (omissions.size) {
    const parts: string[] = [];
    omissions.forEach((n, k) => parts.push(k + " × " + n));
    warnings.push("下列实体已跳过或简化：" + parts.join("、"));
  }
  if (!shapes.length)
    throw Error("图纸没有可显示的二维实体。" + warnings.join(" "));
  return {
    drawing: {
      shapes,
      hidden: Array.from(hidden).filter((k) => layers.has(k)),
    },
    warnings,
  };
}

type Arc = { x: number; y: number; r: number; a: number; sweep: number };
function bulgeArc(p: Vertex, q: Vertex): Arc | undefined {
  const b = p.bulge || 0,
    dx = q.x - p.x,
    dy = q.y - p.y;
  if (Math.abs(b) < 1e-12 || (!dx && !dy)) return;
  const offset = (1 / b - b) / 4,
    x = (p.x + q.x) / 2 - dy * offset,
    y = (p.y + q.y) / 2 + dx * offset;
  return {
    x,
    y,
    r: (Math.sqrt(dx * dx + dy * dy) * (Math.abs(b) + 1 / Math.abs(b))) / 4,
    a: Math.atan2(p.y - y, p.x - x),
    sweep: 4 * Math.atan(b),
  };
}
function shapeArc(s: Shape): Arc {
  const full =
    s.kind === "circle" || Math.abs((s.end || 0) - (s.start || 0)) >= 360;
  // Incoming desktop ARC start/end are interpreted in DXF degrees, CCW around +Z.
  const a = s.kind === "circle" ? 0 : (s.start || 0) * deg;
  return {
    x: s.points[0].x,
    y: s.points[0].y,
    r: s.radius || 0,
    a,
    sweep: full ? tau : mod((s.end || 0) * deg - a),
  };
}
function segments(s: Shape, fn: (a: Vertex, b: Vertex, arc?: Arc) => void) {
  const p = s.points;
  for (let i = 1; i < p.length; i++)
    fn(p[i - 1], p[i], bulgeArc(p[i - 1], p[i]));
  if (s.closed && p.length > 1)
    fn(p[p.length - 1], p[0], bulgeArc(p[p.length - 1], p[0]));
}
export type Bounds = { minX: number; minY: number; maxX: number; maxY: number };
export function drawingBounds(drawing: Drawing): Bounds {
  let minX = Infinity,
    minY = Infinity,
    maxX = -Infinity,
    maxY = -Infinity;
  const add = (x: number, y: number) => {
    minX = Math.min(minX, x);
    minY = Math.min(minY, y);
    maxX = Math.max(maxX, x);
    maxY = Math.max(maxY, y);
  };
  function arc(g: Arc) {
    const at = (rad: number) =>
      add(g.x + g.r * Math.cos(rad), g.y + g.r * Math.sin(rad));
    at(g.a);
    at(g.a + g.sweep);
    for (let i = 0; i < 4; i++) {
      const angle = (Math.PI * i) / 2;
      if (
        mod(g.sweep >= 0 ? angle - g.a : g.a - angle) <=
        Math.abs(g.sweep) + 1e-12
      )
        at(angle);
    }
  }
  for (const s of drawing.shapes) {
    if (s.kind === "circle" || s.kind === "arc") {
      arc(shapeArc(s));
      continue;
    }
    for (const p of s.points) add(p.x, p.y);
    if (s.kind === "poly")
      segments(s, (_a, _b, g) => {
        if (g) arc(g);
      });
    if (s.kind === "text") {
      const p = s.points[0],
        h = s.height || 1,
        lines = (s.text || "").split("\n");
      let longest = 1;
      for (const line of lines) longest = Math.max(longest, line.length);
      add(p.x + h * longest, p.y + h);
      add(p.x, p.y - (lines.length - 1) * h * 1.2);
    }
  }
  if (!Number.isFinite(minX)) return { minX: 0, minY: 0, maxX: 1, maxY: 1 };
  const span = Math.max(maxX - minX, maxY - minY) || 1;
  const pad = span * 0.015;
  return {
    minX: minX - pad,
    minY: minY - pad,
    maxX: maxX + pad,
    maxY: maxY + pad,
  };
}
export function paintDrawing(
  ctx: CanvasRenderingContext2D,
  drawing: Drawing,
  width: number,
  height: number,
  options: { dark?: boolean; masked?: boolean } = {},
): void {
  if (width <= 0 || height <= 0) return;
  const b = drawingBounds(drawing),
    bw = b.maxX - b.minX,
    bh = b.maxY - b.minY;
  const scale = Math.min(width / bw, height / bh);
  if (!Number.isFinite(scale) || scale <= 0) return;
  const x = (v: number) => (v - b.minX) * scale + (width - bw * scale) / 2;
  const y = (v: number) => (b.maxY - v) * scale + (height - bh * scale) / 2;
  const arc = (g: Arc) =>
    ctx.arc(x(g.x), y(g.y), g.r * scale, -g.a, -g.a - g.sweep, g.sweep > 0);
  const hidden = new Set(drawing.hidden || []);
  ctx.save();
  ctx.beginPath();
  ctx.rect(0, 0, width, height);
  ctx.clip();
  ctx.fillStyle = options.dark === false ? "#fffef8" : "#162426";
  ctx.fillRect(0, 0, width, height);
  ctx.strokeStyle = ctx.fillStyle =
    options.dark === false ? "#273f49" : "#c2e2df";
  ctx.lineWidth = 1.4;
  ctx.lineJoin = "round";
  for (const s of drawing.shapes) {
    if (hidden.has(s.layer)) continue;
    const p = s.points[0];
    if (!p) continue;
    if (s.kind === "text") {
      if (options.masked) continue;
      const h = (s.height || 1) * scale;
      ctx.font = Math.max(1, Math.min(2048, h)) + "px sans-serif";
      ctx.textBaseline = "alphabetic";
      (s.text || "")
        .split("\n")
        .forEach((line, i) => ctx.fillText(line, x(p.x), y(p.y) + h * 1.2 * i));
      continue;
    }
    ctx.beginPath();
    if (s.kind === "circle" || s.kind === "arc") arc(shapeArc(s));
    else {
      ctx.moveTo(x(p.x), y(p.y));
      segments(s, (_a, q, g) => {
        if (g) arc(g);
        else ctx.lineTo(x(q.x), y(q.y));
      });
      if (s.closed) ctx.closePath();
    }
    ctx.stroke();
  }
  ctx.restore();
}
