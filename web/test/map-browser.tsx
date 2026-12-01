// Browser fixture for the map editor. Simulates the local API and Android result delivery.
import { useState } from "react";
import { createRoot } from "react-dom/client";
import SiteMap from "../src/SiteMap";
import type { MapData } from "../src/mapView";
import "../src/tokens.css";
import "../src/layout.css";
const doc = {
  revision: "r0",
  map: { photo: "", pins: [] } as MapData,
  devices: [
    {
      ip: "10.2.1.7",
      label: "private-host",
      state: "online",
      seen: "2026-11-29T12:00:00Z",
    },
  ],
};
let failSave = false,
  savedPng = "",
  probeCount = 0,
  revision = 0,
  resumes = 0;
const uploads: MapData[] = [],
  textWrites: string[] = [];
const text = CanvasRenderingContext2D.prototype.fillText;
CanvasRenderingContext2D.prototype.fillText = function (str, ...args) {
  textWrites.push(str);
  text.call(this, str, ...args);
};
class FakeXHR {
  path = "";
  method = "";
  responseText = "";
  status = 200;
  onload = () => {};
  open(method: string, path: string) {
    this.path = path;
    this.method = method;
  }
  setRequestHeader() {}
  send(body?: string) {
    Promise.resolve().then(() => {
      let value: unknown = doc;
      if (this.path === "/api/map/probe") {
        probeCount++;
        doc.devices[0].state = "offline";
        value = { revision: doc.revision, devices: doc.devices };
      }
      if (this.path === "/api/map" && this.method === "POST") {
        const req = JSON.parse(body!);
        if (failSave || doc.revision !== req.revision) {
          this.status = 409;
          value = { error: "现场已更新，请重新读取。" };
        } else {
          doc.map = req.map;
          uploads.push(req.map);
          doc.revision = "r" + ++revision;
        }
      }
      this.responseText = JSON.stringify(value);
      this.onload();
    });
  }
}
window.XMLHttpRequest = FakeXHR as unknown as typeof XMLHttpRequest;
const photoCanvas = document.createElement("canvas");
photoCanvas.width = 160;
photoCanvas.height = 90;
const cp = photoCanvas.getContext("2d")!;
cp.fillStyle = "#ff0000";
cp.fillRect(0, 0, 160, 90);
const photo = photoCanvas.toDataURL("image/png");
const dxf = [
  "0",
  "SECTION",
  "2",
  "ENTITIES",
  "0",
  "LINE",
  "8",
  "private-layer",
  "10",
  "0",
  "20",
  "0",
  "11",
  "100",
  "21",
  "25",
  "0",
  "TEXT",
  "8",
  "private-layer",
  "10",
  "10",
  "20",
  "2",
  "40",
  "3",
  "1",
  "private-host",
  "0",
  "ENDSEC",
  "0",
  "EOF",
].join("\n");
window.NetPulseNative = {
  getConnection: () =>
    JSON.stringify({ token: "local-test", port: location.port }),
  capturePhoto: () =>
    window.dispatchEvent(
      new CustomEvent("netpulse-base-photo", { detail: photo }),
    ),
  pickDxf: () =>
    window.dispatchEvent(new CustomEvent("netpulse-dxf", { detail: dxf })),
  resumeFieldPick: () => {
    resumes++;
  },
  pauseFieldPick: () => {},
  exportPng: (data: string) => {
    savedPng = data;
    return '{"ok":true}';
  },
} as unknown as typeof window.NetPulseNative;
function App() {
  const [mask, toggle] = useState(false);
  return (
    <main>
      <button onClick={() => toggle(!mask)}>test mask</button>
      <SiteMap masked={mask} />
    </main>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
const delay = () => new Promise<void>((r) => setTimeout(r, 10));
const button = (name: string) =>
  Array.from(document.querySelectorAll("button")).find(
    (b) => b.textContent === name,
  );
const expect = (ok: unknown, text: string) => {
  if (!ok) throw Error(text);
};
async function until(f: () => unknown, reason: string) {
  for (let i = 0; i < 500; i++) {
    if (f()) return;
    await delay();
  }
  throw Error("timeout " + reason);
}
async function click(name: string) {
  await until(() => button(name) && !button(name)!.disabled, name);
  button(name)!.click();
  await delay();
}
function input(label: string, value: string) {
  const el = Array.from(document.querySelectorAll("label"))
    .find((l) => l.textContent === label)!
    .querySelector("input")!;
  Object.getOwnPropertyDescriptor(
    HTMLInputElement.prototype,
    "value",
  )!.set!.call(el, value);
  el.dispatchEvent(new Event("input", { bubbles: true }));
}
async function run() {
  await until(() => resumes, "native listener handshake");
  await click("拍照作底图");
  await until(() => uploads[0]?.photo === photo, "save photo");
  await until(
    () => button("导出巡检 PNG") && !button("导出巡检 PNG")!.disabled,
    "decode photo",
  );
  input("设备 IP", "10.2.1.7");
  input("标点名称", "private-host");
  await delay();
  await click("在图上放置");
  const canvas = document.querySelector(".map-board") as HTMLCanvasElement;
  const rect = canvas.getBoundingClientRect(),
    mid = { x: rect.width / 2, y: rect.height / 2 };
  const mouse = (name: string, x: number, y: number) =>
    canvas.dispatchEvent(
      new MouseEvent(name, {
        bubbles: true,
        button: 0,
        clientX: canvas.getBoundingClientRect().left + x,
        clientY: canvas.getBoundingClientRect().top + y,
      }),
    );
  mouse("mousedown", mid.x, mid.y);
  mouse("mouseup", mid.x, mid.y);
  await until(() => doc.map.pins.length === 1, "place pin");
  expect(Math.abs(doc.map.pins[0].x - 0.5) < 0.01, "normalized placement");
  const touch = (
    name: string,
    coords: number[][],
    ended: number[][] = coords,
  ) => {
    const points = (pts: number[][]) =>
      pts.map(
        ([x, y], i) =>
          new Touch({
            target: canvas,
            identifier: i,
            clientX: canvas.getBoundingClientRect().left + x,
            clientY: canvas.getBoundingClientRect().top + y,
          }),
      );
    canvas.dispatchEvent(
      new TouchEvent(name, {
        bubbles: true,
        cancelable: true,
        touches: points(coords),
        changedTouches: points(ended),
      }),
    );
  };
  touch("touchstart", [[mid.x, mid.y]]);
  touch("touchmove", [[mid.x + 25, mid.y + 12]]);
  touch("touchend", [], [[mid.x + 25, mid.y + 12]]);
  await until(() => doc.map.pins[0]?.x > 0.55, "drag via TouchEvent");
  const before = JSON.stringify(doc.map.pins);
  const shot = () => canvas.toDataURL("image/png");
  touch("touchstart", [
    [mid.x - 20, mid.y],
    [mid.x + 20, mid.y],
  ]);
  touch("touchmove", [
    [mid.x - 40, mid.y],
    [mid.x + 40, mid.y],
  ]);
  touch("touchend", []);
  await until(() => document.body.innerText.includes("200%"), "pinch zoom");
  const zoomed = shot();
  touch("touchstart", [[10, 10]]);
  touch("touchmove", [[45, 40]]);
  touch("touchend", [], [[45, 40]]);
  await delay();
  expect(zoomed !== shot(), "pan changes canvas");
  expect(
    JSON.stringify(doc.map.pins) === before,
    "navigation preserves coordinates",
  );
  await click("适合屏幕");
  await click("检测已保存标点");
  expect(
    probeCount === 1 && document.body.innerText.includes("离线 / 未响应"),
    "observed state",
  );
  await click("导出巡检 PNG");
  async function pixel(url: string) {
    const img = new Image();
    img.src = url;
    await img.decode();
    const cv = document.createElement("canvas");
    cv.width = img.width;
    cv.height = img.height;
    const g = cv.getContext("2d")!;
    g.drawImage(img, 0, 0);
    return g.getImageData(80, 80, 1, 1).data;
  }
  let color = await pixel(savedPng);
  expect(color[0] > 240 && color[1] < 20, "unmasked photo");
  await click("test mask");
  textWrites.length = 0;
  await click("导出打码巡检 PNG");
  color = await pixel(savedPng);
  expect(color[1] > 80, "raw photo removed");
  expect(
    !/private-host|10\.2\.1\.7/.test(
      textWrites.join(" ") + document.body.innerText,
    ),
    "export and DOM hide identity",
  );
  await click("test mask");
  await click("打开 DXF");
  await click("保留位置并替换");
  await until(
    () => doc.map.cad?.shapes.length && doc.map.pins.length === 1,
    "parse cad through Android bridge, preserve pin",
  );
  await click("test mask");
  textWrites.length = 0;
  await click("导出打码巡检 PNG");
  expect(
    !/private-host|private-layer|10\.2\.1\.7/.test(
      textWrites.join(" ") + document.body.innerText,
    ),
    "redact imported CAD",
  );
  await click("test mask");
  await click("编辑标点 1");
  input("标点名称", "changed");
  await delay();
  failSave = true;
  await click("保存标点名称和 IP");
  await until(
    () => document.body.innerText.includes("草稿尚未保存"),
    "conflict",
  );
  expect(
    doc.map.pins[0].label === "private-host" &&
      document.body.innerText.includes("changed"),
    "conflict leaves draft visible",
  );
  await click("重新读取现场图");
  await click("放弃草稿并读取");
  await until(() => document.body.innerText.includes("已同步"), "reload");
  failSave = false;
  await click("删除标点 1");
  await click("确认删除");
  await until(() => !doc.map.pins.length, "delete");
  expect(
    document.documentElement.scrollWidth === innerWidth,
    "layout overflow",
  );
  expect(
    Array.from(document.querySelectorAll("button")).every(
      (b) => b.getBoundingClientRect().height >= 44,
    ),
    "button height",
  );
}
void run()
  .then(() => {
    document.body.dataset.result = "MAP_PASS";
  })
  .catch((e) => {
    document.body.dataset.result = "MAP_FAIL " + (e?.message || e);
  });
