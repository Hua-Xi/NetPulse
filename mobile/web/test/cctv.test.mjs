import test from "node:test";
import assert from "node:assert/strict";
import {
  buildChanges,
  cameraURL,
  drawMosaicTile,
  evidence,
  locked,
  validImage,
  vendorFor,
} from "../src/cctvWall.ts";
const image = "data:image/jpeg;base64,/9j/4AAQ";
const device = {
  url: "http://192.168.1.7",
  user: "private-user",
  password: "private-key",
  channel: 1,
  vendor: "hikvision",
};
const slot = { id: 20, device },
  frame = { image, at: 1770000000000, problem: "" };

test("外发拼图完全移除原图像素和身份，保留抓取状态", () => {
  const tile = evidence(slot, frame, 0, true);
  assert.equal(tile.image, "");
  assert.match(tile.status, /抓取于/);
  assert.doesNotMatch(JSON.stringify(tile), /192\.168|private|base64/);
  const written = [];
  const ctx = {
    fillRect() {},
    fillText(s) {
      written.push(s);
    },
    drawImage() {
      assert.fail("不能渲染原始 OSD");
    },
  };
  drawMosaicTile(ctx, 0, 2, tile, { naturalWidth: 1920, naturalHeight: 1080 });
  assert.equal(written[0], "点位 1");
  assert.equal(evidence(undefined, undefined, 1, true).label, "空位");
});
test("内部验收拼图用原始快照和地址，保持画面长宽比", () => {
  const tile = evidence(slot, frame, 0, false);
  assert.equal(tile.image, image);
  assert.match(tile.label, /192.168.1.7/);
  let box;
  drawMosaicTile(
    {
      fillRect() {},
      fillText() {},
      drawImage(...args) {
        box = args.slice(1);
      },
    },
    4,
    3,
    tile,
    { naturalWidth: 640, naturalHeight: 320 },
  );
  assert.deepEqual(box, [402, 291, 396, 198]);
  assert.equal(validImage("http://192.168.1.7/picture"), false);
});
test("设备地址和发现协议可规范化，阻止 URL 内夹带凭据", () => {
  assert.equal(cameraURL("192.168.1.7:81"), "http://192.168.1.7:81");
  for (const url of [
    "http://x:y@192.168.1.7",
    "https://192.168.1.7/?token=x",
    "ftp://192.168.1.7/file",
  ])
    assert.throws(() => cameraURL(url));
  assert.deepEqual(["ONVIF", "ONVIF / SADP", "DHIP"].map(vendorFor), [
    "onvif",
    "hikvision",
    "dahua",
  ]);
  for (const problem of [
    "401 Unauthorized",
    "设备拒绝认证或已锁定",
    "设备已熔断",
  ])
    assert.equal(locked(problem), true);
  assert.equal(locked("读取超时"), false);
});
test("批量操作保留每个点位独立的新值；已移除点位不能继续预览", () => {
  const second = { id: 21, device: { ...device, url: "http://192.168.1.8" } };
  const edits = [
    { id: 20, field: "name", value: " 入口 " },
    { id: 21, field: "osd", value: "走廊" },
  ];
  assert.deepEqual(
    buildChanges(edits, [slot, second]).map(({ device, field, value }) => [
      device.url,
      field,
      value,
    ]),
    [
      [device.url, "name", "入口"],
      [second.device.url, "osd", "走廊"],
    ],
  );
  assert.throws(() => buildChanges(edits, [slot]));
  assert.throws(() =>
    buildChanges([{ id: 20, field: "ip", value: " " }], [slot]),
  );
});

test("按现场恢复固定格位、暂停和间隔，重启从白名单设置恢复并等待补填凭据", async () => {
  const { encodeWall, decodeWall, loadWall, rememberWall } = await import(
    "../src/cctvWall.ts"
  );
  const disk = new Map();
  const bridge = {
    getPreference: (k) => disk.get(k) || "",
    setPreference: (k, v) => disk.set(k, v),
  };
  const s = {
    slots: [{ ...slot, position: 6 }],
    size: 9,
    period: 3,
    running: false,
    blocked: ["192.168.1.7"],
    filter: "SADP",
  };
  rememberWall("field-a", s, bridge);
  assert.equal(
    loadWall("field-a", bridge).slots[0].device.password,
    "private-key",
  );
  assert.equal(loadWall("field-b", bridge).slots.length, 0);
  const publicData = disk.get("cctv-wall:field-a");
  assert.doesNotMatch(
    publicData,
    /private-user|private-key|"password"|"user"|"image"/,
  );
  const restored = decodeWall(publicData);
  assert.deepEqual(restored.slots[0], {
    id: 20,
    position: 6,
    needsLogin: true,
    device: { ...device, user: "", password: "" },
  });
  assert.deepEqual(
    [
      restored.size,
      restored.period,
      restored.running,
      restored.filter,
      restored.blocked,
    ],
    [9, 3, false, "SADP", ["192.168.1.7"]],
  );
  // Merely viewing the recovered layout must not re-enable unauthenticated polling.
  assert.equal(decodeWall(encodeWall(restored)).slots[0].needsLogin, true);
});
test("无凭据点位冷启动可抓图；损坏设置和 URL 内的凭据都不会被恢复", async () => {
  const { encodeWall, decodeWall, cameraProblem } = await import(
    "../src/cctvWall.ts"
  );
  assert.deepEqual(decodeWall("not json").slots, []);
  const good = {
    id: 6,
    url: device.url,
    vendor: "hikvision",
    channel: 2,
    requiresCredentials: false,
    position: 2,
  };
  const raw = JSON.stringify({
    slots: [{ ...good, url: "http://user:password@192.168.3.2" }, good],
  });
  const wall = decodeWall(raw);
  assert.equal(wall.slots.length, 1);
  assert.equal(wall.slots[0].needsLogin, false);
  assert.throws(() =>
    encodeWall({
      ...wall,
      slots: [
        {
          id: 1,
          device: { ...device, url: "http://192.168.1.7/?password=foo" },
        },
      ],
    }),
  );
  assert.match(cameraProblem("设备返回 HTTP 503"), /503.*重启/);
  assert.match(cameraProblem("HTTP 401 Unauthorized"), /核对凭据/);
});
test("ONVIF 广播仅采用同机管理地址的协议和端口，拒绝凭据或跨机地址", async () => {
  const { discoveredOrigin } = await import("../src/cctvWall.ts");
  assert.equal(
    discoveredOrigin("192.168.1.7", "https://192.168.1.7:9443"),
    "https://192.168.1.7:9443",
  );
  for (const other of [
    "http://u:p@192.168.1.7",
    "http://192.168.1.9",
    "https://192.168.1.7:9443/?pin=123456",
  ]) {
    assert.equal(discoveredOrigin("192.168.1.7", other), "http://192.168.1.7");
  }
});
