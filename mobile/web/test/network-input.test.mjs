import assert from "node:assert/strict";
import {test} from "node:test";
import {normalizeNetworkInput} from "../src/networkInput.ts";

test("规范化网段、IPv4 尾号范围和带端口地址", () => {
  assert.equal(normalizeNetworkInput("　１９２．１６８。０．１／２４　"), " 192.168.0.1/24 ");
  assert.equal(normalizeNetworkInput("１０．１０．２０．１－５０"), "10.10.20.1-50");
  assert.equal(normalizeNetworkInput("１９２．１６８．１．２０：３７９３１"), "192.168.1.20:37931");
});
