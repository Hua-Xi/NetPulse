import { conflictingIPs, rowKey } from "./scanArrivals";
import { useState } from "react";
import { supportsVendorDesk } from "./vendorRecovery";
import type {CameraDetails} from "./CameraFields";

export type PickedDevice = { ip: string; mac?: string; name?: string; vendor?: string; hints?: string; conflict?: boolean; baseURL?: string; details?:CameraDetails };
type Destination = "camera" | "monitor" | "recovery" | "vendorRecovery";
const batches = new Map<string, PickedDevice[]>();
function key(dest: Destination) {
  return (typeof document === "undefined" ? "" : document.documentElement.dataset.siteID || "default") + "/" + dest;
}
export function readBatch(dest: Destination) {
  return batches.get(key(dest)) || [];
}
export function takeRecovery(){const rows=readBatch("recovery");batches.delete(key("recovery"));return rows[0]?.details}
export function takeVendorRecovery() { const rows=readBatch("vendorRecovery"); batches.delete(key("vendorRecovery")); return rows[0]?.details; }
export function forgetCamera(ip: string) {
  batches.set(key("camera"), readBatch("camera").filter(d => d.ip !== ip));
}
function pickedKey(row: PickedDevice) {return rowKey({ip:row.ip, mac:row.mac||row.details?.mac, serial:row.details?.serial})}
export function mergeDevices(rows: PickedDevice[]) {
  return [...new Map(rows.filter(d => d.ip).map(d => [pickedKey(d), d])).values()];
}
export function isCamera(d: PickedDevice) {
  return /摄像|监控|录像机|海康|大华|宇视|camera|onvif|dhip|rtsp|雄迈|xiongmai|\bTDP\b|hikvision|dahua|uniview|\b(?:nvr|ipc|sadp)\b/i.test([d.name,d.vendor,d.hints].join(" "));
}
// Choose a management driver only from the selected camera's identity. TDP,
// Uniview and DVRIP/Sofia are read-only discovery protocols in this application.
export function toBatchCamera(row: PickedDevice): PickedDevice {
  const details = row.details;
  const protocols = new Set(details?.protocols || []);
  const maker = (details?.vendor || row.vendor || "").trim().toLowerCase();
  let vendor = "onvif";
  if (!protocols.has("TDP") && !protocols.has("Uniview") && !protocols.has("Xiongmai")) {
    if (protocols.has("SADP") !== protocols.has("DHIP")) vendor = protocols.has("SADP") ? "hikvision" : "dahua";
    else if (!protocols.has("SADP")) {
      if (/^(海康(?:威视)?|(?:杭州)?海康威视数字技术股份有限公司|hikvision|(?:hangzhou )?hikvision digital technology co[., ]*ltd[.]?)$/.test(maker)) vendor = "hikvision";
      if (/^(大华(?:股份)?|浙江大华技术股份有限公司|dahua|(?:zhejiang )?dahua technology co[., ]*ltd[.]?)$/.test(maker)) vendor = "dahua";
    }
  }
  let origin: string | undefined;
  for (const value of details?.urls || []) {
    try {
      const url = new URL(value);
      if ((url.protocol !== "http:" && url.protocol !== "https:") || url.username || url.password || url.hostname !== row.ip) continue;
      if (!origin) origin = url.origin;
      if (vendor === "onvif" && /\/onvif\//i.test(url.pathname)) { origin = url.origin; break; }
    } catch { /* Ignore malformed device advertisements. */ }
  }
  const port = details?.httpPort;
  if (!origin && port && /^\d{1,5}$/.test(port) && +port > 0 && +port <= 65535) origin = "http://" + row.ip + ":" + port;
  return {ip:row.ip, mac:details?.mac || row.mac, name:details?.model || row.name, vendor, baseURL:origin};
}

export function lastBatchCameras(source: CameraDetails[]): PickedDevice[] {
  const cameras = source.filter(d => isCamera({ip:d.ip, name:d.model, vendor:d.vendor, hints:(d.protocols || []).join(" ")}));
  const identities = new Map<string,Set<string>>();
  for (const d of source) {
    if (!d.ip || !d.mac) continue;
    const macs = identities.get(d.ip) || new Set<string>();
    macs.add(d.mac.toLowerCase().replaceAll("-", ":"));
    identities.set(d.ip, macs);
  }
  return mergeDevices(cameras.filter(d => !d.conflictingSerials?.length && d.ip && !d.ip.includes(":") && (identities.get(d.ip)?.size || 0) <= 1)
    .map(d => toBatchCamera({ip:d.ip, details:d})));
}

function transfer(dest: Destination, rows: PickedDevice[]) {
  const devices = dest === "camera" ? rows.map(toBatchCamera) : rows.map(({ip,mac,name,vendor,details}) =>
    ({ip,mac,name,vendor,details:dest==="recovery"||dest==="vendorRecovery"?details:undefined}));
  batches.set(key(dest), dest === "camera" ? mergeDevices([...readBatch(dest),...devices]) : devices);
  window.dispatchEvent(new CustomEvent("netpulse-device-transfer", {detail: dest==="vendorRecovery"?"recovery":dest}));
}
export function useDevicePicker(source: PickedDevice[], knownConflicts?: Set<string>, scope = "") {
  const [cameraOnly, setCameraOnly] = useState(false);
  const [selection, saveSelection] = useState({scope, ids:new Set<string>()});
  const selected = selection.scope === scope ? selection.ids : new Set<string>();
  function setSelected(update: Set<string> | ((previous:Set<string>)=>Set<string>)) {
    saveSelection(current => ({
      scope, ids:typeof update==="function" ? update(current.scope===scope ? current.ids : new Set<string>()) : update
    }));
  }
  const visible = mergeDevices(cameraOnly ? source.filter(isCamera) : source);
  const allowed = new Set(visible.map(pickedKey));
  const rows = visible.filter(d => selected.has(pickedKey(d)));
  function checkbox(d: PickedDevice) {
    const id=pickedKey(d), label="选择设备 "+d.ip;
    return <input type="checkbox" aria-label={knownConflicts?.has(d.ip)?label+" "+(d.mac||d.details?.serial||"身份待核对"):label} disabled={!d.ip} checked={allowed.has(id) && selected.has(id)} onClick={e=>e.stopPropagation()} onChange={()=>setSelected(current=>{
      const next=new Set(current); if(!next.delete(id)) next.add(id); return next;
    })} />;
  }
  const full = rows.length > 0 && rows.length === visible.length;
  const batch=[...readBatch("camera"),...rows];
  const cameraLimit = mergeDevices(batch).length > 128;
  const hasIPv6 = rows.some(d => d.ip.includes(":"));
  const conflicts = knownConflicts || conflictingIPs(source);
  const conflict = rows.some(d=>d.conflict || d.details?.conflictingSerials?.length || conflicts.has(d.ip));
  const previousConflicts=conflictingIPs(batch);
  const batchConflict = rows.some(d=>previousConflicts.has(d.ip));
  const controls = <div className="rel-toolbar">
    <label><input type="checkbox" checked={cameraOnly} onChange={e => setCameraOnly(e.target.checked)} />仅筛选摄像头</label>
    <label><input type="checkbox" checked={full} disabled={!visible.length} onChange={() => setSelected(full ? new Set() : new Set(allowed))} />全选筛选结果</label>
    <span>已选 {rows.length} 台</span>
    <button disabled={!rows.length || cameraLimit || hasIPv6 || conflict || batchConflict} onClick={() => transfer("camera", rows)}>加入摄像头批量</button>
    <button disabled={rows.length!==1||conflict||!rows[0].details?.mac||!rows[0].details?.protocols?.some(p=>p==="SADP"||p==="DHIP")} onClick={()=>transfer("recovery",rows)}>找回设备密码</button>
    {rows.length===1 && supportsVendorDesk(rows[0].details) && <button disabled={conflict} onClick={()=>transfer("vendorRecovery",rows)}>打开厂商找回流程</button>}
    {rows.some(d=>!supportsVendorDesk(d.details) && !d.details?.protocols?.some(p=>p==="SADP"||p==="DHIP"))&&<small>仅支持海康 SADP / 大华 DHIP 设备</small>}
    {(conflict || batchConflict)&&<small>同一 IP 对应多个 MAC，请先核对设备再操作。</small>}
    <button disabled={!rows.length || rows.length > 24 || conflict} onClick={() => transfer("monitor", rows)}>加入批量长 Ping</button>
    {hasIPv6 && <small>摄像头批量配置使用 IPv4 地址</small>}
    {cameraLimit && <small>摄像头批量列表最多容纳 128 台</small>}
    {rows.length > 24 && <small>长 Ping 一次最多选 24 台</small>}
  </div>;
  return {cameraOnly,allowed,checkbox,controls,rows};
}
