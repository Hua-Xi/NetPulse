import test from "node:test";
import assert from "node:assert/strict";
import {
  lastWorkflow,
  rememberWorkflow,
  markStep,
  normalizeService,
  stepsFor,
  summaryFor,
} from "../src/assistLogic.ts";

test("service keys are bound to a normalized HTTPS base, with credential-free loopback for local models", () => {
  assert.equal(
    normalizeService("https://Example.TEST/v1/"),
    "https://example.test/v1",
  );
  assert.equal(
    normalizeService("http://127.0.0.1:8000/v1"),
    "http://127.0.0.1:8000/v1",
  );
  for (const s of [
    "http://192.168.1.100/v1",
    "https://user:key@a.test/v1",
    "https://a.test/?key=aaa",
    "https://a.test/#a",
  ])
    assert.throws(() => normalizeService(s));
});
test("playbook results survive a tool visit while different sites and workflows stay isolated", () => {
  assert.deepEqual(stepsFor("first", 0, 2), ["", ""]);
  rememberWorkflow("first", 1);
  assert.equal(lastWorkflow("first"), 1);
  assert.equal(lastWorkflow("second"), 0);
  const rows = markStep("first", 0, 1, "异常", 2);
  assert.equal(stepsFor("first", 0, 2)[1], "异常");
  assert.equal(stepsFor("second", 0, 2)[1], "");
  assert.equal(stepsFor("first", 1, 2)[1], "");
  assert.match(
    summaryFor(
      {
        name: "现场",
        steps: [
          { text: "看状态", tool: "" },
          { text: "复测", tool: "" },
        ],
      },
      rows,
    ),
    /复测 · 异常/,
  );
});
