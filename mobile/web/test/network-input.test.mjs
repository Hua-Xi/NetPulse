import assert from "node:assert/strict";
import {test} from "node:test";
import {normalizeCIDRInput, normalizeNetworkInput, parseSplitPrefix} from "../src/networkInput.ts";

test("规范化网段、IPv4 尾号范围和带端口地址", () => {
  assert.equal(normalizeNetworkInput("　１９２．１６８。０．１／２４　"), " 192.168.0.1/24 ");
  assert.equal(normalizeNetworkInput("１０．１０．２０．１－５０"), "10.10.20.1-50");
  assert.equal(normalizeNetworkInput("１９２．１６８．１．２０：３７９３１"), "192.168.1.20:37931");
});

test("子网输入合并斜杠周围的空格，保留数字内的无效空格", () => {
  for (const value of ["192.168.10.5 / 26", "192.168.10.5／26", "　１９２．１６８。１０．５　／　２６　"]) {
    assert.equal(normalizeCIDRInput(value), "192.168.10.5/26");
  }
  assert.equal(normalizeCIDRInput("192.168.10.5 / 2 6"), "192.168.10.5/2 6");
});

test("细分前缀保留显式零，允许复制粘贴的空白，并拒绝无效输入", () => {
  for (const text of ["", " ", "　"]) assert.equal(parseSplitPrefix(text), undefined);
  for (const text of ["0", "00", "０", " 0 "]) assert.equal(parseSplitPrefix(text), 0);
  assert.equal(parseSplitPrefix("　２６ "), 26);
  for (const text of ["1.2", "2 6", "-1", "129", "9".repeat(400)]) {
    assert.throws(() => parseSplitPrefix(text));
  }
});
