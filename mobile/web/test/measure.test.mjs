import test from "node:test";
import assert from "node:assert/strict";
import { reading, jumpEvent, series } from "../src/measureModel.ts";

const frames = [
  [{ ok: true, rtt: 5 }, ""],
  [{ ok: false, rtt: 0, unknown: true }, ""],
  [{ ok: false, rtt: 0 }, "未回应"],
  [{ ok: true, rtt: 200, method: "TCP/443" }, "延迟升高"],
  [{ ok: true, rtt: 4 }, ""],
].map(([point, event], i) => ({
  at: 10000 + i * 500,
  elapsedMs: i * 500,
  points: [point],
  event,
}));

test("四点回放将无法测量、未回应和有效 TCP 延迟分开", () => {
  assert.equal(reading(frames[1].points[0]), "未测到");
  assert.equal(reading(frames[2].points[0]), "未收到回应");
  assert.match(reading(frames[3].points[0]), /200.0 ms · TCP\/443/);
  const path = series(frames, 0, 200);
  assert.equal(path.match(/M/g).length, 2);
  assert.equal(path.match(/L/g).length, 1);
  assert.equal(series(frames, 3, 100), "");
});
test("回放异常定位沿时间轴前后移动并停在边界", () => {
  assert.equal(jumpEvent(frames, 0, 1), 2);
  assert.equal(jumpEvent(frames, 2, 1), 3);
  assert.equal(jumpEvent(frames, 3, -1), 2);
  assert.equal(jumpEvent(frames, 3, 1), 3);
});

test("长时间记录压在同一横坐标的短暂尖峰仍能看到", () => {
  const dense = [0, 1, 2, 5000].map((elapsedMs, i) => ({
    at: elapsedMs,
    elapsedMs,
    points: [{ ok: true, rtt: i === 1 ? 200 : 1 }],
    event: "",
  }));
  assert.match(series(dense, 0, 200), /L4 4\.0 L4 93\.5/);
});
