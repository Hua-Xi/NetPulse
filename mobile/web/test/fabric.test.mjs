import test from "node:test";
import assert from "node:assert/strict";
import { credentialScope, fitGraph, graphCaption, graphPage, moveView } from "../src/fabricView.ts";

test("拓扑分页保留父节点，切页能核对端口；只读和写团体名各自隔离", () => {
  const nodes = { root: { id: "root", parent: "" } };
  for (let i = 0; i < 120; i++)
    nodes["IP" + i] = { id: "IP" + i, parent: "root", ip: "192.168.4." + i };
  const p = graphPage({ nodes }, 1);
  assert.equal(p.pages, 3);
  assert.equal(
    p.points.some((x) => x.node.id === "root"),
    true,
  );
  assert.equal(new Set(p.points.map((v) => v.node.id)).size, p.points.length);
  assert.notEqual(
    credentialScope("A", "10.1.2.3", "2c"),
    credentialScope("B", "10.1.2.3", "2c"),
  );
  assert.notEqual(
    credentialScope("A", "10.1.2.3", "2c"),
    credentialScope("A", "10.1.2.3", "2c", true),
  );
});
test("双指缩放固定触点，拖动只改变位置", () => {
  assert.deepEqual(
    moveView({ x: 10, y: 5, scale: 1 }, { x: 50, y: 40 }, { x: 55, y: 45 }, 2),
    { x: -25, y: -25, scale: 2 },
  );
  assert.deepEqual(
    moveView({ x: 10, y: 5, scale: 1 }, { x: 50, y: 40 }, { x: 55, y: 45 }),
    { x: 15, y: 10, scale: 1 },
  );
  assert.equal(
    moveView({ x: 0, y: 0, scale: 1 }, { x: 0, y: 0 }, { x: 0, y: 0 }, 100)
      .scale,
    4,
  );
});

test("手机画布复位可容纳整页节点，密集图仍可逐步放大", () => {
  const nodes = { root: { id: "root", parent: "" } };
  for (let i = 1; i < 60; i++) {
    nodes["IP" + i] = { id: "IP" + i, parent: "root" };
  }
  const { bounds } = graphPage({ nodes }, 0);
  const viewport = { x: 310, y: 330 };
  const fit = fitGraph(viewport.x, viewport.y, bounds);
  assert.ok(fit.x >= 0 && fit.y >= 0);
  assert.ok(fit.x + bounds.x * fit.scale <= viewport.x + 0.01);
  assert.ok(fit.y + bounds.y * fit.scale <= viewport.y + 0.01);
  assert.ok(fit.scale < 0.15);
  assert.ok(Math.abs(moveView(fit, viewport, viewport, 1.3).scale - fit.scale * 1.3) < 1e-9);
});

test("小屏拓扑缩短较长的主机名并保留短标签", () => {
  assert.equal(graphCaption("交换机 · A01"), "交换机 · A01");
  assert.match(graphCaption("交换机 · warehouse-floor-03-switch.local"), /…$/);
  assert.match(graphCaption("交换机 · 北门监控机房接入交换机三号"), /…$/);
});
