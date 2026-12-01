import assert from "node:assert/strict";
import test from "node:test";
import {
  cleanConsoleText,
  mergeConsoleText,
  vaultKey,
} from "../src/consoleLogic.ts";
test("终端合并分片、剥离颜色控制符并限制输出大小", () => {
  const merged = mergeConsoleText("sw\u001b[", "31m#\r\n");
  assert.equal(cleanConsoleText(merged), "sw#\n");
  assert.equal(mergeConsoleText("a".repeat(65536), "b").length, 65536);
});
test("加密账号按设备、端口和用户名隔离", () => {
  assert.equal(
    vaultKey("SW01 ", 22, "Engineer"),
    vaultKey("sw01", 22, "Engineer"),
  );
  assert.notEqual(
    vaultKey("sw01", 22, "Engineer"),
    vaultKey("sw01", 2222, "Engineer"),
  );
  assert.notEqual(
    vaultKey("sw01", 22, "Engineer"),
    vaultKey("sw01", 22, "engineer"),
  );
});
