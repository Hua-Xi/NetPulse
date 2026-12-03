export type Camera = {
  url: string;
  vendor: "onvif" | "hikvision" | "dahua";
  channel: number;
  user: string;
  password: string;
};
export type Slot = {
  id: number;
  device: Camera;
  position?: number;
  needsLogin?: boolean;
};
export type Frame = { image: string; at: number; problem: string };
export type EditField = "ip" | "name" | "osd" | "dhcp";
export type Edit = { id: number; field: EditField; value: string };
export type Evidence = { label: string; status: string; image: string };

export function cameraURL(input: string) {
  const text = input.trim();
  let url: URL;
  try {
    url = new URL(/^https?:\/\//i.test(text) ? text : "http://" + text);
  } catch {
    throw Error("请填写摄像机的局域网 IP，可带 HTTP(S) 和端口。");
  }
  if (
    url.username ||
    url.password ||
    url.pathname !== "/" ||
    url.search ||
    url.hash
  )
    throw Error("请输入设备的 HTTP(S) 地址，账号和密码请分开填写。");
  if (!/^https?:$/.test(url.protocol) || !localCameraHost(url.hostname))
    throw Error("请填写摄像机的局域网 IP，可带 HTTP(S) 和端口。");
  return url.origin;
}

function localCameraHost(host: string) {
  if (host.startsWith("["))
    return /^\[(?:f[cd][0-9a-f]{2}|fe[89ab][0-9a-f]):[0-9a-f:]+\]$/i.test(host);
  const parts = host.split(".").map(Number);
  if (
    parts.length !== 4 ||
    !/^\d+\.\d+\.\d+\.\d+$/.test(host) ||
    parts.some((n) => n < 0 || n > 255)
  )
    return false;
  return (
    parts[0] === 10 ||
    (parts[0] === 172 && parts[1] >= 16 && parts[1] <= 31) ||
    (parts[0] === 192 && parts[1] === 168) ||
    (parts[0] === 169 && parts[1] === 254)
  );
}

export function cameraProblem(problem: string) {
  if (locked(problem))
    return "账号或密码未通过，已暂停这台设备。核对凭据后点「恢复请求」。";
  if (/\b503\b/.test(problem))
    return "摄像机暂时无法提供服务（503）。检查设备是否正在重启或预览连接已满。";
  if (/\b404\b/.test(problem))
    return "设备找不到此接口（404）。请核对接入方式和通道号。";
  if (/\b403\b/.test(problem))
    return "设备拒绝访问（403）。请检查该账号是否有预览权限。";
  if (/\b429\b/.test(problem))
    return "请求过于频繁（429）。请调长刷新间隔，或减少同时预览的点位。";
  if (/\b50[024]\b/.test(problem))
    return "设备处理请求失败。请先在设备本机预览，再检查接入方式和通道。";
  if (/超时|连接设备失败/.test(problem))
    return "连不上摄像机或等待超时。请核对网络、地址和端口。";
  return problem;
}

export function discoveredOrigin(ip: string, advertised?: string) {
  const fallback = cameraURL(ip.includes(":") ? "[" + ip + "]" : ip);
  if (advertised) {
    try {
      const origin = cameraURL(advertised);
      if (new URL(origin).hostname === new URL(fallback).hostname)
        return origin;
    } catch {
      /* Fall back to manual HTTP when a device advertises an invalid origin. */
    }
  }
  return fallback;
}

export function vendorFor(method: string): Camera["vendor"] {
  if (method.includes("SADP")) return "hikvision";
  if (method.includes("DHIP")) return "dahua";
  return "onvif";
}

export function locked(problem: string) {
  return /401|423|locked|锁定|锁住|熔断|认证失败/i.test(problem);
}

export function validImage(image: unknown): image is string {
  return (
    typeof image === "string" &&
    /^data:image\/(?:jpeg|png);base64,[a-zA-Z0-9+/=]+$/.test(image)
  );
}

export function evidence(
  slot: Slot | undefined,
  frame: Frame | undefined,
  index: number,
  mask: boolean,
): Evidence {
  if (!slot) return { label: "空位", status: "", image: "" };
  const label = "点位 " + (index + 1);
  const status =
    frame?.at && !frame.problem
      ? "抓取于 " +
        new Date(frame.at).toLocaleTimeString("zh-CN", { hour12: false })
      : frame?.problem
        ? "抓图失败"
        : "等待抓图";
  return {
    label: mask
      ? label
      : label + " · " + slot.device.url + " / " + slot.device.channel,
    status,
    image: !mask && validImage(frame?.image) ? frame.image : "",
  };
}

export function buildChanges(edits: Edit[], slots: Slot[]) {
  if (!edits.length) throw Error("请至少添加一项变更。");
  return edits.map(({ id, field, value }) => {
    const slot = slots.find((s) => s.id === id);
    if (!slot || slot.device.vendor === "onvif")
      throw Error("请重新选择支持配置的设备。");
    if (field === "dhcp" && slot.device.vendor !== "hikvision") throw Error("请先选择海康 ISAPI 设备。");
    if (field === "ip" && !value.trim()) throw Error("新 IP 不能为空。");
    return { device: slot.device, field, value: value.trim() };
  });
}

export function drawMosaicTile(
  ctx: CanvasRenderingContext2D,
  index: number,
  columns: number,
  tile: Evidence,
  image?: HTMLImageElement,
) {
  const x = (index % columns) * 400,
    y = Math.floor(index / columns) * 280;
  ctx.fillStyle = "#152127";
  ctx.fillRect(x, y, 400, 280);
  if (tile.image && image) {
    const scale = Math.min(396 / image.naturalWidth, 218 / image.naturalHeight);
    const w = Math.round(image.naturalWidth * scale),
      h = Math.round(image.naturalHeight * scale);
    ctx.drawImage(image, x + (400 - w) / 2, y + (220 - h) / 2, w, h);
  }
  ctx.fillStyle = "#edf4f4";
  ctx.font = "17px sans-serif";
  ctx.fillText(tile.label, x + 10, y + 242, 378);
  ctx.font = "15px sans-serif";
  ctx.fillText(tile.status, x + 10, y + 267, 378);
}

export type WallSettings = {
  slots: Slot[];
  size: number;
  period: number;
  running: boolean;
  blocked: string[];
  filter: string;
};
type Preferences = {
  getPreference?(key: string): string;
  setPreference?(key: string, value: string): void | boolean;
};

function emptyWall(): WallSettings {
  return {
    slots: [],
    size: 4,
    period: 2,
    running: true,
    blocked: [],
    filter: "all",
  };
}

// This cache dies with the WebView. Only the allowlisted settings below reach disk.
const sessionWalls = new Map<string, WallSettings>();

export function encodeWall(s: WallSettings) {
  return JSON.stringify({
    slots: s.slots.map(({ id, device, needsLogin, position }, index) => ({
      position: position ?? index,
      id,
      url: cameraURL(device.url),
      vendor: device.vendor,
      channel: device.channel,
      requiresCredentials: !!(needsLogin || device.user || device.password),
    })),
    size: s.size,
    period: s.period,
    running: s.running,
    blocked: s.blocked.filter(localCameraHost),
    filter: s.filter,
  });
}

export function decodeWall(raw: string): WallSettings {
  const wall = emptyWall();
  if (!raw || raw.length > 32768) return wall;
  try {
    const x = JSON.parse(raw);
    const saved = Array.isArray(x.slots) ? x.slots.slice(0, 9) : [];
    for (const item of saved) {
      if (
        !item ||
        !Number.isSafeInteger(item.id) ||
        item.id <= 0 ||
        !Number.isInteger(item.channel) ||
        item.channel < 1 ||
        item.channel > 512 ||
        typeof item.url !== "string" ||
        !["onvif", "hikvision", "dahua"].includes(item.vendor) ||
        typeof item.requiresCredentials !== "boolean" ||
        wall.slots.some((s) => s.id === item.id)
      )
        continue;
      try {
        const url = cameraURL(item.url);
        const position = Number.isInteger(item.position)
          ? item.position
          : wall.slots.length;
        if (
          position >= 0 &&
          position < 9 &&
          !wall.slots.some(
            (s) =>
              s.position === position ||
              (s.device.url === url && s.device.channel === item.channel),
          )
        )
          wall.slots.push({
            id: item.id,
            position,
            needsLogin: item.requiresCredentials,
            device: {
              url,
              vendor: item.vendor,
              channel: item.channel,
              user: "",
              password: "",
            },
          });
      } catch {
        /* Ignore an invalid old point and retain the others. */
      }
    }
    wall.size = x.size === 9 ? 9 : 4;
    wall.period = [1, 2, 3].includes(x.period) ? x.period : 2;
    wall.running = x.running !== false;
    wall.blocked = Array.isArray(x.blocked)
      ? x.blocked.filter(
          (host: unknown) => typeof host === "string" && localCameraHost(host),
        )
      : [];
    wall.filter = ["all", "ONVIF", "SADP", "DHIP"].includes(x.filter)
      ? x.filter
      : "all";
  } catch {
    /* A malformed preference should not prevent opening the wall. */
  }
  return wall;
}

export function loadWall(site: string, bridge?: Preferences) {
  const cached = sessionWalls.get(site);
  if (cached) return cached;
  const key = "cctv-wall:" + site;
  try {
    return decodeWall(
      bridge?.getPreference
        ? bridge.getPreference(key)
        : localStorage.getItem(key) || "",
    );
  } catch {
    return emptyWall();
  }
}
export function rememberWall(
  site: string,
  settings: WallSettings,
  bridge?: Preferences,
) {
  sessionWalls.set(site, settings);
  const key = "cctv-wall:" + site,
    value = encodeWall(settings);
  if (bridge?.setPreference) {
    if (bridge.setPreference(key, value) === false)
      throw Error("本机无法保存设置。");
  } else localStorage.setItem(key, value);
}
