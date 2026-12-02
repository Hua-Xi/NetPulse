import { drawingBounds, paintDrawing } from "./dxf";
import type { Drawing } from "./dxf";

export type Point = { x: number; y: number };
export type Size = { width: number; height: number };
export type View = { zoom: number; x: number; y: number };
export type Pin = Point & { ip: string; label: string };
export type MapData = { photo: string; cad?: Drawing; pins: Pin[] };
export type AssetState = {
  ip: string;
  label: string;
  state: "online" | "offline" | "unknown";
  seen: string;
};
export const home = { zoom: 1, x: 0, y: 0 };
export const states = { online: "在线", offline: "离线", unknown: "未知" };
const swatch = { online: "#288453", offline: "#b63939", unknown: "#596675" };

export function backgroundSize(
  map: MapData,
  image: HTMLImageElement | null,
): Size {
  if (map.cad) {
    const b = drawingBounds(map.cad);
    return {
      width: Math.max(1e-8, b.maxX - b.minX),
      height: Math.max(1e-8, b.maxY - b.minY),
    };
  }
  return image
    ? { width: image.naturalWidth, height: image.naturalHeight }
    : { width: 4, height: 3 };
}

export function placement(box: Size, source: Size, view: View) {
  const fit = Math.min(box.width / source.width, box.height / source.height);
  const width = source.width * fit * view.zoom,
    height = source.height * fit * view.zoom;
  return {
    width,
    height,
    x: (box.width - width) / 2 + view.x,
    y: (box.height - height) / 2 + view.y,
  };
}
export function boundView(box: Size, source: Size, v: View): View {
  const rect = placement(box, source, v);
  const limit = (d: number, viewport: number, n: number) =>
    Math.max(
      -Math.max(0, (d - viewport) / 2),
      Math.min(Math.max(0, (d - viewport) / 2), n),
    );
  return {
    zoom: v.zoom,
    x: limit(rect.width, box.width, v.x),
    y: limit(rect.height, box.height, v.y),
  };
}
export function zoomAt(
  box: Size,
  source: Size,
  view: View,
  factor: number,
  from: Point,
  to: Point,
) {
  const z = Math.max(1, Math.min(12, view.zoom * factor)),
    k = z / view.zoom;
  return boundView(box, source, {
    zoom: z,
    x: to.x - box.width / 2 - (from.x - box.width / 2 - view.x) * k,
    y: to.y - box.height / 2 - (from.y - box.height / 2 - view.y) * k,
  });
}
export function normalize(
  box: Size,
  source: Size,
  view: View,
  p: Point,
): Point {
  const r = placement(box, source, view);
  return { x: (p.x - r.x) / r.width, y: (p.y - r.y) / r.height };
}
export function findPin(
  map: MapData,
  box: Size,
  source: Size,
  view: View,
  p: Point,
): number {
  let best = -1,
    min = 24;
  const r = placement(box, source, view);
  map.pins.forEach((pin, i) => {
    const dist = Math.hypot(
      p.x - (r.x + r.width * pin.x),
      p.y - (r.y + r.height * pin.y),
    );
    if (dist < min) {
      min = dist;
      best = i;
    }
  });
  return best;
}
export function labelOf(pin: Pin, index: number, masked: boolean) {
  return masked ? "点位 " + (index + 1) : pin.label || pin.ip;
}

export function paintScene(
  ctx: CanvasRenderingContext2D,
  map: MapData,
  devices: Map<string, AssetState>,
  image: HTMLImageElement | null,
  box: Size,
  source: Size,
  view: View,
  masked: boolean,
  dark: boolean,
  selected: string,
  links: Array<[string,string]> = [],
) {
  ctx.save();
  ctx.beginPath();
  ctx.rect(0, 0, box.width, box.height);
  ctx.clip();
  const rect = placement(box, source, view);
  ctx.fillStyle = dark ? "#121c20" : "#dae2de";
  ctx.fillRect(0, 0, box.width, box.height);
  ctx.fillStyle = dark ? "#243238" : "#f5f7f2";
  ctx.fillRect(rect.x, rect.y, rect.width, rect.height);
  if (!masked) {
    if (map.cad) {
      ctx.save();
      ctx.translate(rect.x, rect.y);
      paintDrawing(ctx, map.cad, rect.width, rect.height, {
        dark,
        masked: false,
      });
      ctx.restore();
    } else if (image)
      ctx.drawImage(image, rect.x, rect.y, rect.width, rect.height);
  }
  if (!masked) {
    const at = new Map(map.pins.map(p=>[p.ip,p]));
    ctx.strokeStyle = dark ? "#8de6cd" : "#246b58";
    ctx.lineWidth = 2;
    for (const [from,to] of links) {
      const a=at.get(from), b=at.get(to);
      if(!a||!b) continue;
      ctx.beginPath();
      ctx.moveTo(rect.x+a.x*rect.width,rect.y+a.y*rect.height);
      ctx.lineTo(rect.x+b.x*rect.width,rect.y+b.y*rect.height);
      ctx.stroke();
    }
  }
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.font = "bold 13px sans-serif";
  map.pins.forEach((pin, i) => {
    const x = rect.x + pin.x * rect.width,
      y = rect.y + pin.y * rect.height;
    ctx.beginPath();
    ctx.arc(x, y, 12, 0, Math.PI * 2);
    ctx.fillStyle = swatch[devices.get(pin.ip)?.state || "unknown"];
    ctx.fill();
    ctx.lineWidth = selected === pin.ip && !masked ? 4 : 2;
    ctx.strokeStyle = selected === pin.ip && !masked ? "#ffec76" : "#fff";
    ctx.stroke();
    ctx.fillStyle = "#fff";
    ctx.fillText(String(i + 1), x, y + 0.6);
  });
  ctx.restore();
}

export function createMapPng(
  map: MapData,
  devices: Map<string, AssetState>,
  image: HTMLImageElement | null,
  source: Size,
  masked: boolean,
) {
  const canvas = document.createElement("canvas");
  const width = 1024,
    height = Math.max(
      230,
      Math.min(960, Math.round((width * source.height) / source.width)),
    );
  canvas.width = width;
  canvas.height = height + 52 + 32 * map.pins.length;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw Error("无法生成巡检图。");
  paintScene(
    ctx,
    map,
    devices,
    image,
    { width, height },
    source,
    home,
    masked,
    false,
    "",
  );
  ctx.fillStyle = "#fff";
  ctx.fillRect(0, height, width, canvas.height - height);
  ctx.fillStyle = "#1b3029";
  ctx.font = "bold 21px sans-serif";
  ctx.fillText(masked ? "现场巡检（外发打码）" : "现场巡检", 16, height + 32);
  map.pins.forEach((pin, i) => {
    const state = devices.get(pin.ip)?.state || "unknown";
    ctx.fillStyle = swatch[state];
    ctx.fillRect(16, height + 51 + i * 32, 14, 14);
    ctx.fillStyle = "#1b3029";
    ctx.font = "18px sans-serif";
    const who = masked
      ? "点位 " + (i + 1)
      : i + 1 + " · " + (pin.label ? pin.label + " · " : "") + pin.ip;
    ctx.fillText(
      who + " · " + states[state],
      42,
      height + 64 + i * 32,
      width - 55,
    );
  });
  return canvas.toDataURL("image/png");
}
