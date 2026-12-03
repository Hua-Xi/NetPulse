import test from "node:test";
import assert from "node:assert/strict";
import { liveReconnect, reconnectDelay } from "../src/liveReconnect.ts";

function fixture() {
  let id = 0;
  const timers = new Map();
  const reconnect = liveReconnect((callback, delay) => {
    assert.equal(delay, 3000);
    timers.set(++id, callback);
    return id;
  }, token => timers.delete(token));
  return {
    reconnect, timers,
    tick() {
      const timeout = timers.entries().next().value;
      if (!timeout) return;
      timers.delete(timeout[0]);
      timeout[1]();
    }
  };
}

test("断流时等三秒，同次断流最多自动重连三次", () => {
  assert.equal(reconnectDelay, 3000);
  const { reconnect, timers, tick } = fixture();
  let starts = 0;
  const start = () => starts++;
  for (let attempt = 1; attempt <= 3; attempt++) {
    assert.equal(reconnect.schedule(start), attempt);
    assert.equal(reconnect.schedule(start), attempt);
    assert.equal(timers.size, 1);
    assert.equal(starts, attempt - 1);
    tick();
  }
  assert.equal(reconnect.schedule(start), 0);
  tick();
  assert.equal(starts, 3);
});

test("手动停止取消待执行重连，下次预览重新计数", () => {
  const { reconnect, timers, tick } = fixture();
  let starts = 0;
  const start = () => starts++;
  reconnect.schedule(start);
  reconnect.reset();
  assert.equal(timers.size, 0);
  tick();
  assert.equal(starts, 0);
  assert.equal(reconnect.schedule(start), 1);
  tick();
  assert.equal(starts, 1);
});
