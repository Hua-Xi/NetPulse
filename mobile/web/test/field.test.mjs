import test from "node:test";
import assert from "node:assert/strict";
import {
  adapterKey,
  selectFieldAdapter,
  readFieldNetwork,
  brief,
  helpBrief,
  channel,
  channelCounts,
  decodeSor,
  encodedSize,
  maxBytes,
  subnet,
} from "../src/field.ts";

test("IPv4 接口推导 /24，排除 IPv6 或无效接口", () => {
  assert.equal(subnet("192.0.2.128"), "192.0.2.0/24");
  for (const ip of ["2001:db8::1", "10.0.0.256", "", "abc.0.0.1"])
    assert.equal(subnet(ip), "");
});
test("频率映射含信道 14，忽略相邻频段", () => {
  for (const [mhz, ch] of [
    [2412, 1],
    [2437, 6],
    [2484, 14],
    [5180, 36],
    [5745, 149],
    [2475, 0],
    [5955, 0],
  ])
    assert.equal(channel(mhz), ch);
});
test("同名的不同 BSSID 分别计数，相同 BSSID 只计一次", () => {
  const ap = (bssid, frequency) => ({
    ssid: "Field",
    bssid,
    frequency,
    rssi: -55,
  });
  const aps = [
    ap("a", 2412),
    ap("a", 2412),
    ap("b", 2412),
    ap("c", 5180),
    ap("d", 5955),
  ];
  assert.equal(channelCounts(aps, false).length, 14);
  assert.deepEqual(channelCounts(aps, false)[0], { ch: 1, count: 2 });
  assert.deepEqual(channelCounts(aps, true), [{ ch: 36, count: 1 }]);
});
test("外发简报只包含打码后的结果", () => {
  const records = [
    {
      title: "设备扫描",
      text: "192.0.2.7 演播楼",
      publicText: "在线 1 台",
      at: "12:00",
    },
  ];
  const masked = brief("东区", true, records),
    raw = brief("东区", false, records);
  assert.doesNotMatch(masked, /东区|192\.0\.2\.7|演播楼/);
  assert.match(masked, /在线 1 台/);
  assert.match(raw, /东区/);
  assert.match(raw, /演播楼/);
});
test("交接大小按 UTF-8 字节计算", () => assert.equal(encodedSize("现场"), 6));
test("SOR 损坏或超限拒绝，小文件二进制无损", () => {
  assert.deepEqual([...new Uint8Array(decodeSor("AP+A"))], [0, 255, 128]);
  assert.throws(() => decodeSor("?"));
  assert.throws(
    () => decodeSor("A".repeat(4 * Math.ceil(maxBytes / 3) + 1)),
    /16 MiB/,
  );
});

test("求助摘要仅复制最近四次的公开结果", () => {
  const rows = Array.from({length: 5}, (_, i) => ({
    title: "轻体检", at: "08:00", text: "camera.local 门口 SSID 192.168.1.7",
    publicText: "第" + i + "次可达",
  }));
  assert.doesNotMatch(helpBrief(rows), /camera|门口|SSID|192\.168|第0次/);
  assert.match(helpBrief(rows), /第4次可达/);
  assert.match(helpBrief([]), /没有诊断记录/);
});

test("摄像头 Wi-Fi 没有默认网关时仍优先选现场链路，手动选卡优先", () => {
  const mobile = { name: "rmnet0", ip: "192.0.2.9", gateway: "192.0.2.1", transport: "cellular" };
  const camera = { name: "wlan0", ip: "192.0.2.9", gateway: "", transport: "wifi" };
  const links = [mobile, camera];
  assert.equal(selectFieldAdapter(links, ""), camera);
  assert.equal(selectFieldAdapter(links, adapterKey(mobile)), mobile);
  assert.equal(selectFieldAdapter([mobile], adapterKey(camera)), mobile);
  assert.equal(selectFieldAdapter([], ""), undefined);
});

test("网卡快照在渲染前验证，兼容离线状态和带接口区号的 IPv6", () => {
  const link = {name:"wlan0",ip:"192.0.2.60",prefix:24,gateway:"192.0.2.1"};
  for (const interfaces of [null,[null],[{...link,ip:""}],[{...link,ip:"192.0.2.556"}],[{...link,prefix:33}]]) {
    assert.throws(()=>readFieldNetwork({interfaces,dns:[]}),/重新读取网卡/);
  }
  assert.deepEqual(readFieldNetwork({interfaces:[],dns:null}),{interfaces:[],dns:[]});
  const links={interfaces:[{...link,ip:"fe80::1%wlan0",prefix:64,gateway:""}],dns:[]};
  assert.deepEqual(readFieldNetwork(links),links);
});
