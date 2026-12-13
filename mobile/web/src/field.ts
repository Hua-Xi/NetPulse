import type { Adapter, AP, Network, Report } from "./types";
export const maxBytes = 16 * 1024 * 1024;
export const flappingLabel = "疑似休眠/抖动";
export const vendors: Record<string, string> = {
  huawei: "华为",
  h3c: "新华三",
  ruijie: "锐捷",
  zte: "中兴",
  cisco: "思科",
  tplink: "TP-Link",
};
// Both the Android bridge and the loopback fallback may be reconnecting.
// Never promote incomplete records to a connected field interface.
export function readFieldNetwork(value: unknown): Network {
  const data = value as Network | null;
  const validDNS = (items: unknown) => items == null ||
    (Array.isArray(items) && items.every(item => typeof item === "string" && !!item.trim()));
  function validAddress(ip: string) {
    if (!ip || typeof ip !== "string" || ip === "0.0.0.0" || ip === "::") return false;
    if (!ip.includes(":")) return !!subnet(ip);
    const host = ip.split("%")[0];
    if (!/^[a-f\d:.]+$/i.test(host)) return false;
    try { return new URL("http://[" + host + "]/").hostname !== "[::]"; }
    catch { return false; }
  }
  if (!data || !Array.isArray(data.interfaces) || !validDNS(data.dns) ||
      !data.interfaces.every(item => item && typeof item.name === "string" && !!item.name.trim()
        && validAddress(item.ip) && Number.isInteger(item.prefix)
        && item.prefix >= 0 && item.prefix <= (item.ip.includes(":") ? 128 : 32)
        && (item.gateway == null || typeof item.gateway === "string") && validDNS(item.dns))) {
    throw Error("网卡资料不完整，请重新读取网卡。");
  }
  const links: Network = {interfaces:data.interfaces, dns:data.dns || []};
  if (!links.interfaces.length && data.mobilePaused === true) links.mobilePaused = true;
  return links;
}

export function adapterKey(adapter: Adapter) {
  return adapter.name + "/" + adapter.ip;
}

export function selectFieldAdapter(adapters: Adapter[], chosen: string) {
  const selected = adapters.find(a => adapterKey(a) === chosen);
  if (selected) return selected;
  // A phone can switch its default route to cellular while camera Wi-Fi stays connected.
  const local = adapters.filter(a => a.transport === "wifi" || a.transport === "ethernet");
  const candidates = local.length ? local : adapters;
  return candidates.find(a => a.gateway && !a.ip.includes(":"))
    || candidates.find(a => !a.ip.includes(":"))
    || candidates.find(a => a.gateway)
    || candidates[0];
}

export function subnet(ip?: string) {
  const octets = (ip || "").split(".");
  return octets.length === 4 &&
    octets.every((x) => /^\d{1,3}$/.test(x) && Number(x) <= 255)
    ? octets.slice(0, 3).join(".") + ".0/24"
    : "";
}
export function channel(f: number) {
  if (f === 2484) return 14;
  if (f >= 2412 && f <= 2472 && (f - 2407) % 5 === 0) return (f - 2407) / 5;
  if (f >= 5000 && f <= 5895 && (f - 5000) % 5 === 0) return (f - 5000) / 5;
  return 0;
}
export function channelCounts(results: AP[], high: boolean) {
  const counts: Record<number, number> = {};
  const seen = new Set<string>();
  results.forEach((ap) => {
    const ch = channel(ap.frequency);
    if (!ch || ap.frequency >= 5000 !== high || seen.has(ap.bssid)) return;
    seen.add(ap.bssid);
    counts[ch] = (counts[ch] || 0) + 1;
  });
  const channels = high
    ? Object.keys(counts)
        .map(Number)
        .sort((a, b) => a - b)
    : [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14];
  return channels.map((ch) => ({ ch, count: counts[ch] || 0 }));
}
export function brief(name: string, masked: boolean, reports: Report[]) {
  return [
    "NetPulse 现场简报",
    "现场 · " + (masked ? "已打码" : name),
    "生成 · " + new Date().toLocaleString(),
    ...reports.map(
      (r) => r.at + " " + r.title + " · " + (masked ? r.publicText : r.text),
    ),
  ].join("\n");
}
export function encodedSize(text: string) {
  return new Blob([text]).size;
}
export function decodeSor(encoded: string) {
  if (encoded.length > 4 * Math.ceil(maxBytes / 3))
    throw Error("SOR 文件超过 16 MiB");
  const binary = atob(encoded);
  if (binary.length > maxBytes) throw Error("SOR 文件超过 16 MiB");
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < bytes.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes.buffer;
}

// Reports' publicText is authored at the point of measurement and excludes
// user input. Clipboard exports must never fall back to raw diagnostic text.
export function helpBrief(reports: Report[]) {
  const recent = reports.slice(-4);
  return [
    "NetPulse 现场求助",
    ...(recent.length
      ? recent.map(r => r.at + " " + r.title + " · " + r.publicText)
      : ["目前还没有诊断记录。"]),
    "请帮忙判断下一步应检查哪一项。",
  ].join("\n");
}
