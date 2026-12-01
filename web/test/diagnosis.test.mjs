import assert from "node:assert/strict";
import { test } from "node:test";
import {
  gatewayUrl,
  httpTargetHost,
  linkHelp,
  probeConclusion,
  stageEvidence,
} from "../src/diagnosis.ts";
import { helpBrief } from "../src/field.ts";

test("no IP and no gateway produce shareable next steps", () => {
  const noAddress = linkHelp(false),
    direct = linkHelp(true);
  assert.match(noAddress, /Wi-Fi/);
  assert.match(direct, /直连摄像头/);
  assert.match(
    helpBrief([
      { title: "轻体检", text: "", publicText: noAddress, at: "10:00" },
    ]),
    /重新读取网卡/,
  );
});

test("literal and scoped IPv6 gateways form valid targets without guessing any external URL", () => {
  for (const ip of ["192.168.0.1", "2001:db8::1", "fe80::1%wlan0"]) {
    assert.equal(httpTargetHost(gatewayUrl(ip)), ip);
  }
  assert.equal(gatewayUrl(""), "");
  assert.equal(httpTargetHost("http://user:secret@private.test"), "");
  assert.equal(httpTargetHost("file:///tmp/test"), "");
  assert.equal(httpTargetHost("请输入网址"), "");
});

test("old and new results do not report skipped stages as passed or expose a target", () => {
  const raw = {
    name: "DNS",
    ok: true,
    ms: 0,
    detail: "目标为 IP，跳过域名查询",
  };
  assert.equal(stageEvidence(raw).status, "skipped");
  assert.equal(
    stageEvidence({ ...raw, ok: false, detail: "未执行" }).status,
    "not_run",
  );
  assert.equal(stageEvidence({ ...raw, detail: "192.168.0.1" }).text, "通过");
  assert.match(
    stageEvidence({ ...raw, name: "TCP/TLS", detail: "TCP 已连接" }).text,
    /未使用 TLS/,
  );
  assert.match(
    stageEvidence({
      ...raw,
      name: "HTTP TTFB",
      ok: false,
      status: "failed",
      detail: "internal.camera",
      summary: "HTTP 503，已收到首字节",
    }).text,
    /^HTTP 503/,
  );
});

test("refused port and missing route stay distinguishable from a connected port", () => {
  assert.equal(
    probeConclusion({ online: true, detail: "主机回应，端口拒绝连接" }, false),
    "目标设备可达，端口拒绝连接",
  );
  assert.equal(
    probeConclusion({ online: true, detail: "端口已连接" }, true),
    "网关的 TCP 端口可连接",
  );
  assert.equal(
    probeConclusion({ online: false, unavailable: true }, false),
    "探测未完成",
  );
});
