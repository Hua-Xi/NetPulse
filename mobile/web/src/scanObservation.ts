import { ambiguousIdentity, deviceKey, hasIPConflict, normalizedMAC } from "./deviceIdentity";
import { identityFields } from "./DeviceIdentityView";
import type { Adapter, Device, Discovery } from "./types";

export type ObservedDevice = Device & { managementCheck?: string };
export type ScanReport = Omit<Discovery, "devices"> & {
  devices: ObservedDevice[];
  adapter?: string; ip?: string; scope?: string; completed?: boolean;
  receipt?:string; baselineAt?:string; arrivalLabels?:Record<string,string>;
  changes?: { added: number; missing: number };
};
export type Observation = {
  receipt?:string; baselineAt?:string; arrivalLabels?:Record<string,string>;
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
export function currentObservation(v:Observation) {
  return currentEvidence.has(v) && history.get(v.site)===v;
}
const media = new Map<string, {at: number; text: string; snapshot:Observation; frames:number}>();
export function resetFieldObservations() {
  history.clear();
  currentEvidence.clear();
  media.clear();
}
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
  function seen(rows: Device[]) {
    const macs=new Map<string, string>(), serials=new Map<string, string>();
    const weak=new Set<string>(), ambiguous=new Set<string>();
    for(const d of rows.filter(online)) {
      const mac=d.macFromNeighbor ? "" : normalizedMAC(d.mac), sn=(d.serial || "").trim();
      if(!mac && !sn) {weak.add(d.ip);continue}
      if(mac) {
        const old=macs.get(mac);
        if(d.identityAmbiguous || old && sn && old!==sn) ambiguous.add("m/"+mac);
        if(!old || sn) macs.set(mac,sn);
      }
      if(sn) {
        const old=serials.get(sn);
        if(mac && d.identityAmbiguous || old && mac && old!==mac) ambiguous.add("s/"+sn);
        if(!old || mac) serials.set(sn,mac);
      }
    }
    return {macs,serials,weak,ambiguous};
  }
  function countNew(rows: Device[], prior: ReturnType<typeof seen>, now: ReturnType<typeof seen>) {
    const added=new Set<string>();
    for(const d of rows.filter(online)) {
      const mac=d.macFromNeighbor ? "" : normalizedMAC(d.mac), sn=(d.serial || "").trim();
      if(!mac && !sn || mac && d.identityAmbiguous || prior.weak.has(d.ip)) continue;
      if([prior,now].some(s=>s.ambiguous.has("m/"+mac) || s.ambiguous.has("s/"+sn))) continue;
      if(mac && prior.macs.has(mac) || sn && prior.serials.has(sn)) continue;
      added.add(mac?"m/"+mac:"s/"+sn);
    }
    return added.size;
  }
  const previous=seen(before.devices), current=seen(after.devices);
  return {added:countNew(after.devices,previous,current), missing:countNew(before.devices,current,previous)};
}

export function sampleCandidate(site: string, adapter: Adapter | undefined, ip: string) {
  const snapshot = history.get(site);
  if (!adapter || !snapshot?.completed || !currentEvidence.has(snapshot) || snapshot.link !== linkKey(site, adapter)) return;
  const d = snapshot.devices.find(row => row.ip === ip);
  if (!d || !online(d) || ambiguousIdentity(d, snapshot.devices) || hasIPConflict(d, snapshot.devices)) return;
  return {snapshot, device: d};
}

export function recordMedia(candidate: ReturnType<typeof sampleCandidate>, sourceIP: string, text: string, frames=0) {
  if (!candidate || !currentEvidence.has(candidate.snapshot) || candidate.snapshot.ip !== sourceIP || history.get(candidate.snapshot.site) !== candidate.snapshot) return;
  const key = JSON.stringify([candidate.snapshot.link, deviceKey(candidate.device), candidate.device.serial || ""]);
  media.delete(key);
  media.set(key, {at: Date.now(), text, snapshot:candidate.snapshot, frames});
  if (media.size > 128) media.delete(media.keys().next().value!);
}

export function confirmedMedia(snapshot: Observation, d: ObservedDevice) {
  const m=media.get(JSON.stringify([snapshot.link,deviceKey(d),d.serial||""]));
  return !!m && m.snapshot===snapshot && m.frames>0 && currentObservation(snapshot) &&
    !ambiguousIdentity(d,snapshot.devices) && !hasIPConflict(d,snapshot.devices);
}

export function deviceChecks(snapshot: Observation, d: ObservedDevice) {
  const discovery = snapshot.multicast ? (online(d) ? "收到 " + (d.method || "设备") + " 应答" : "未收到应答") : "未测";
  const checked = media.get(JSON.stringify([snapshot.link, deviceKey(d), d.serial || ""]));
  const attributable = !ambiguousIdentity(d, snapshot.devices) && !hasIPConflict(d, snapshot.devices);
  const rtsp = attributable && checked && checked.snapshot === snapshot && currentObservation(snapshot)
    ? checked.text + "（取样于 " + new Date(checked.at).toLocaleString() + "）" : "未测";
  return [
    ["发现应答", discovery], ["管理端口", d.managementCheck || "未测"], ["RTSP 媒体帧", rtsp]
  ];
}

export function deviceSummary(snapshot: Observation, d: ObservedDevice, historical: boolean) {
  return [["检测时间", new Date(snapshot.at).toLocaleString() + (historical ? "（上次结果）" : "")],
    ["检测网卡", snapshot.adapter + " · " + snapshot.ip], ["IP", d.ip], ...identityFields(d).map(([key,value,empty]) => [key,value || empty]), ...deviceChecks(snapshot, d)]
    .map(([key, value]) => key + "：" + value).join("\n");
}
