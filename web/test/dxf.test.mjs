import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseDxf, drawingBounds, paintDrawing } from "../src/dxf.ts";
const read = (name) => readFileSync(new URL(name, import.meta.url), "utf8");
const real = read("./fixtures/field-floor.dxf");
const golden = JSON.parse(
  read("../../core/internal/site/testdata/mobile-dxf.netpulse.json"),
);
const document = (...pairs) =>
  ["0", "SECTION", "2", "ENTITIES", ...pairs, "0", "ENDSEC", "0", "EOF"].join(
    "\n",
  );
function ctx() {
  const calls = [];
  const canvas = {};
  for (const method of [
    "save",
    "restore",
    "fillRect",
    "clip",
    "arc",
    "rect",
    "moveTo",
    "lineTo",
    "closePath",
    "beginPath",
    "stroke",
    "fillText",
  ])
    canvas[method] = (...args) => calls.push([method, ...args]);
  return { canvas, calls };
}

test("ezdxf R2010 平面图与桌面交接字段一致，图块基点、缩放、圆弧和隐藏图层保留", () => {
  const { drawing, warnings } = parseDxf(real);
  assert.deepEqual(drawing, golden.map.cad);
  assert.match(warnings.join(" "), /POINT/);
  assert.equal(golden.map.pins.length, 1);
  assert.equal(drawing.shapes.find((s) => s.layer === "Devices").radius, 4);
  assert.deepEqual(drawing.hidden, ["Unused"]);
});
test("较早的桌面交接包直接绘制，隐藏图层切换不改变标点的坐标系", () => {
  const drawing = JSON.parse(
    read("../../core/internal/site/testdata/desktop.netpulse.json"),
  ).map.cad;
  const { canvas, calls } = ctx();
  const box = drawingBounds(drawing);
  paintDrawing(canvas, drawing, 400, 200);
  assert.equal(calls.filter((c) => c[0] === "arc").length, 0);
  drawing.hidden = [];
  assert.deepEqual(drawingBounds(drawing), box);
  paintDrawing(canvas, drawing, 400, 200, { dark: false });
  assert.equal(calls.filter((c) => c[0] === "arc").length, 1);
});
test("CAD 导出的文字在打码下隐藏，桌面 DXF 角度制和 bulge 方向正确", () => {
  const drawing = golden.map.cad,
    masked = ctx(),
    normal = ctx();
  paintDrawing(masked.canvas, drawing, 500, 200, { masked: true });
  assert.equal(masked.calls.filter((c) => c[0] === "fillText").length, 0);
  paintDrawing(normal.canvas, drawing, 500, 200, { dark: false });
  assert.ok(normal.calls.some((c) => c[0] === "fillText" && c[1] === "MDF 01"));
  const obj = {
    shapes: [
      {
        kind: "arc",
        layer: "0",
        points: [{ x: 0, y: 0 }],
        radius: 5,
        start: 0,
        end: 90,
      },
    ],
    hidden: [],
  };
  const b = drawingBounds(obj);
  assert.ok(b.maxX > 5 && b.maxY > 5 && b.minX > -0.1 && b.minY > -0.1);
  const out = ctx();
  paintDrawing(out.canvas, obj, 100, 100);
  const a = out.calls.find((c) => c[0] === "arc");
  assert.ok(Math.abs(a[5] + Math.PI / 2) < 1e-10);
  assert.equal(a[6], true);
  const bow = {
    shapes: [
      {
        kind: "poly",
        layer: "0",
        points: [
          { x: 0, y: 0, bulge: 1 },
          { x: 10, y: 0 },
        ],
      },
    ],
    hidden: null,
  };
  assert.ok(drawingBounds(bow).minY < -5);
});
test("经典 POLYLINE 和转义的中文图层名", () => {
  const d = document(
    "0",
    "POLYLINE",
    "8",
    "\\U+4E00",
    "70",
    "1",
    "0",
    "VERTEX",
    "10",
    "0",
    "20",
    "0",
    "42",
    "-1",
    "0",
    "VERTEX",
    "10",
    "5",
    "20",
    "0",
    "0",
    "SEQEND",
  );
  const shape = parseDxf(d).drawing.shapes[0];
  assert.deepEqual(shape, {
    kind: "poly",
    layer: "一",
    closed: true,
    points: [
      { x: 0, y: 0, bulge: -1 },
      { x: 5, y: 0 },
    ],
  });
});
test("不完整、多义或超过容量的输入在解析阶段返回中文提示", () => {
  assert.throws(
    () =>
      parseDxf(document("0", "POLYLINE", "0", "VERTEX", "10", "0", "20", "0")),
    /DXF 结构/,
  );
  assert.throws(
    () =>
      parseDxf(
        document("0", "LWPOLYLINE", "90", "10000000000", "10", "1", "20", "2"),
      ),
    /DXF 结构/,
  );
  assert.throws(
    () =>
      parseDxf(document("0", "CIRCLE", "10", "0", "20", "0", "40", "3oops")),
    /DXF 结构/,
  );
  assert.throws(
    () =>
      parseDxf(
        document("0", "LINE", "10", "0", "20", "0", "11", "1e99", "21", "0"),
      ),
    /DXF 结构/,
  );
  assert.throws(() => parseDxf(document("0", "SOLID")), /SOLID/);
  assert.throws(() => parseDxf("AutoCAD Binary DXF\0"), /二进制/);
  assert.throws(() => parseDxf(" ".repeat(4 * 1024 * 1024 + 1)), /4 MiB/);
});

test("图块引用支持旋转、镜像，循环引用与过大阵列均有上限", () => {
  const make = (child, more = []) =>
    [
      0,
      "SECTION",
      2,
      "BLOCKS",
      0,
      "BLOCK",
      2,
      "DEVICE",
      10,
      0,
      20,
      0,
      ...child,
      0,
      "ENDBLK",
      0,
      "ENDSEC",
      0,
      "SECTION",
      2,
      "ENTITIES",
      0,
      "INSERT",
      2,
      "DEVICE",
      10,
      10,
      20,
      10,
      ...more,
      0,
      "ENDSEC",
      0,
      "EOF",
    ].join("\n");
  const line = [0, "LINE", 10, 0, 20, 0, 11, 4, 21, 0];
  const d = parseDxf(make(line, [41, -1, 42, 1, 50, 90])).drawing.shapes;
  assert.equal(d.length, 1);
  assert.ok(Math.abs(d[0].points[1].x - 10) < 1e-8);
  assert.ok(Math.abs(d[0].points[1].y - 6) < 1e-8);
  assert.throws(
    () => parseDxf(make([0, "INSERT", 2, "DEVICE", 10, 0, 20, 0])),
    /循环引用/,
  );
  assert.throws(() => parseDxf(make(line, [70, 1025, 71, 1])), /容量/);
});
