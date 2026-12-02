import { ambiguousIdentity, deviceKey, hasIPConflict } from "./deviceIdentity";
import type { Adapter, Device, Discovery } from "./types";

export type ObservedDevice = Device & { managementCheck?: string };
export type ScanReport = Omit<Discovery, "devices"> & {
  devices: ObservedDevice[];
  adapter?: string; ip?: string; scope?: string; completed?: boolean;
  changes?: { added: number; missing: number };
};
export type Observation = {
  link: string; site: string; adapter: string; ip: string; target: string; multicast: boolean;
  at: number; devices: ObservedDevice[]; warnings: string[]; completed: boolean;
  changes?: { added: number; missing: number };
};
export const online = (d: Device) => ["up", "online", "alive", "在线"].indexOf(d.state) >= 0;
export const flapping = (d: Device) => d.state === "flapping";

export function interfaceSubnet(adapter?: Adapter): string {
  if (!adapter || !/^\d{1,3}(\.\d{1,3}){3}$/.test(adapter.ip) ||
      !Number.isInteger(adapter.prefix) || adapter.prefix < 0 || adapter.prefix > 32) return "";
  const octets = adapter.ip.split(".").map(Number);
  if (octets.some(n => n > 255)) return "";
  const network = octets.map((octet, i) => {
    const bits = Math.min(8, Math.max(0, adapter.prefix - i * 8));
    return octet & (256 - Math.pow(2, 8 - bits));
  });
  return network.join(".") + "/" + adapter.prefix;
}

export function canonicalScope(raw: string) {
  const parts = raw.trim().split("/");
  if (parts.length !== 2 || !/^\d{1,2}$/.test(parts[1])) return raw.trim();
  return interfaceSubnet({ip:parts[0], prefix:Number(parts[1]), name:"", gateway:""}) || raw.trim();
}

export function linkKey(site: string, adapter?: Adapter) {
  return JSON.stringify([site, adapter?.name, adapter?.ip, adapter?.prefix, adapter?.networkId, adapter?.gateway]);
}

// Keep the last displayed observation for each open-site session. Never save camera credentials.
const history = new Map<string, Observation>();
const currentEvidence = new Set<Observation>();
export function expireObservation(site: string) {
  const last = history.get(site);
  if (last) currentEvidence.delete(last);
}
const media = new Map<string, {at: number; text: string}>();
export function lastObservation(site: string) { return history.get(site); }

export function rememberObservation(observation: Observation) {
  expireObservation(observation.site);
  history.delete(observation.site);
  history.set(observation.site, observation);
  if (observation.completed) currentEvidence.add(observation);
  if (history.size > 8) {
    const oldest = history.keys().next().value!;
    expireObservation(oldest);
    history.delete(oldest);
  }
}

export function compareObservations(before: Observation | undefined, after: Observation) {
  if (!before?.completed || !after.completed || before.link !== after.link ||
      before.target !== after.target || before.multicast !== after.multicast) return;
  // An unknown or flapping grid address does not establish that a device is present.
  const previous = new Set(before.devices.filter(online).map(deviceKey));
  const current = new Set(after.devices.filter(online).map(deviceKey));
  let added = 0, missing = 0;
  current.forEach(k => { if (!previous.has(k)) added++; });
  previous.forEach(k => { if (!current.has(k)) missing++; });
  return {added, missing};
}

export function sampleCandidate(site: string, adapter: Adapter | undefined, ip: string) {
  const snapshot = history.get(site);
  if (!adapter || !snapshot?.completed || !currentEvidence.has(snapshot) || snapshot.link !== linkKey(site, adapter)) return;
  const d = snapshot.devices.find(row => row.ip === ip);
  if (!d || !online(d) || ambiguousIdentity(d, snapshot.devices) || hasIPConflict(d, snapshot.devices)) return;
  return {snapshot, device: d};
}

export function recordMedia(candidate: ReturnType<typeof sampleCandidate>, sourceIP: string, text: string) {
  if (!candidate || !currentEvidence.has(candidate.snapshot) || candidate.snapshot.ip !== sourceIP || history.get(candidate.snapshot.site) !== candidate.snapshot) return;
  const key = JSON.stringify([candidate.snapshot.link, deviceKey(candidate.device), candidate.device.serial || ""]);
  media.delete(key);
  media.set(key, {at: Date.now(), text});
  if (media.size > 128) media.delete(media.keys().next().value!);
}

export function deviceChecks(snapshot: Observation, d: ObservedDevice) {
  const discovery = snapshot.multicast ? (online(d) ? "收到 " + (d.method || "设备") + " 应答" : "未收到应答") : "未测";
  const checked = media.get(JSON.stringify([snapshot.link, deviceKey(d), d.serial || ""]));
  const attributable = !ambiguousIdentity(d, snapshot.devices) && !hasIPConflict(d, snapshot.devices);
  const rtsp = attributable && checked
    ? checked.text + "（取样于 " + new Date(checked.at).toLocaleString() + "）" : "未测";
  return [
    ["发现应答", discovery], ["管理端口", d.managementCheck || "未测"], ["RTSP 媒体帧", rtsp]
  ];
}

export function deviceSummary(snapshot: Observation, d: ObservedDevice, historical: boolean) {
  return [["检测时间", new Date(snapshot.at).toLocaleString() + (historical ? "（上次结果）" : "")],
    ["检测网卡", snapshot.adapter + " · " + snapshot.ip], ["IP", d.ip], ["型号", d.name || "未提供"],
    ["MAC", d.mac || "未提供"], ["序列号", d.serial || "未提供"], ...deviceChecks(snapshot, d)]
    .map(([key, value]) => key + "：" + value).join("\n");
}
