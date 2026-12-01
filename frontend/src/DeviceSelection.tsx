import { useState } from "react";
import type {CameraDetails} from "./CameraFields";

export type PickedDevice = { ip: string; mac?: string; name?: string; vendor?: string; hints?: string; details?:CameraDetails };
type Destination = "camera" | "monitor" | "recovery";
const batches = new Map<string, PickedDevice[]>();
function key(dest: Destination) {
  return (typeof document === "undefined" ? "" : document.documentElement.dataset.siteID || "default") + "/" + dest;
}
export function readBatch(dest: Destination) {
  return batches.get(key(dest)) || [];
}
export function takeRecovery(){const rows=readBatch("recovery");batches.delete(key("recovery"));return rows[0]?.details}
export function forgetCamera(ip: string) {
  batches.set(key("camera"), readBatch("camera").filter(d => d.ip !== ip));
}
export function mergeDevices(rows: PickedDevice[]) {
  return [...new Map(rows.filter(d => d.ip).map(d => [d.ip, d])).values()];
}
export function isCamera(d: PickedDevice) {
  return /摄像|监控|录像机|海康|大华|宇视|camera|onvif|rtsp|hikvision|dahua|uniview|\b(?:nvr|ipc|sadp)\b/i.test([d.name,d.vendor,d.hints].join(" "));
}
function transfer(dest: Destination, rows: PickedDevice[]) {
  // Camera setup, including the password, belongs to the destination page.
  const devices = rows.map(({ip,mac,name,vendor,details}) => ({ip,mac,name,vendor,details:dest==="recovery"?details:undefined}));
  batches.set(key(dest), dest === "camera" ? mergeDevices([...readBatch(dest),...devices]) : devices);
  window.dispatchEvent(new CustomEvent("netpulse-device-transfer", {detail: dest}));
}
export function useDevicePicker(source: PickedDevice[]) {
  const [cameraOnly, setCameraOnly] = useState(false);
  const [selected, setSelected] = useState(new Set<string>());
  const visible = mergeDevices(cameraOnly ? source.filter(isCamera) : source);
  const allowed = new Set(visible.map(d => d.ip));
  const rows = visible.filter(d => selected.has(d.ip));
  function toggle(ip: string) {
    setSelected(current => { const next = new Set(current); if (!next.delete(ip)) next.add(ip); return next; });
  }
  function checkbox(ip: string) {
    return <input type="checkbox" aria-label={"选择设备 " + ip} disabled={!ip} checked={allowed.has(ip) && selected.has(ip)} onClick={e => e.stopPropagation()} onChange={() => toggle(ip)} />;
  }
  const full = rows.length > 0 && rows.length === visible.length;
  const cameraLimit = mergeDevices([...readBatch("camera"),...rows]).length > 128;
  const hasIPv6 = rows.some(d => d.ip.includes(":"));
  const selectedMACs = new Map<string,Set<string>>();
  for(const d of source){
    if(!selected.has(d.ip)||!d.mac)continue;
    const macs=selectedMACs.get(d.ip)||new Set<string>();
    macs.add(d.mac.toLowerCase());selectedMACs.set(d.ip,macs);
  }
  const conflict = [...selectedMACs.values()].some(m=>m.size>1);
  const controls = <div className="rel-toolbar">
    <label><input type="checkbox" checked={cameraOnly} onChange={e => setCameraOnly(e.target.checked)} />仅筛选摄像头</label>
    <label><input type="checkbox" checked={full} disabled={!visible.length} onChange={() => setSelected(full ? new Set() : new Set(allowed))} />全选筛选结果</label>
    <span>已选 {rows.length} 台</span>
    <button disabled={!rows.length || cameraLimit || hasIPv6 || conflict} onClick={() => transfer("camera", rows)}>加入摄像头批量</button>
    <button disabled={rows.length!==1||conflict||!rows[0].details?.mac||!rows[0].details?.protocols?.some(p=>p==="SADP"||p==="DHIP")} onClick={()=>transfer("recovery",rows)}>找回设备密码</button>
    {rows.some(d=>!d.details?.protocols?.some(p=>p==="SADP"||p==="DHIP"))&&<small>仅支持海康 SADP / 大华 DHIP 设备</small>}
    {conflict&&<small>同一 IP 对应多个 MAC，请先核对设备再操作。</small>}
    <button disabled={!rows.length || rows.length > 24} onClick={() => transfer("monitor", rows)}>加入批量长 Ping</button>
    {hasIPv6 && <small>摄像头批量配置使用 IPv4 地址</small>}
    {cameraLimit && <small>摄像头批量列表最多容纳 128 台</small>}
    {rows.length > 24 && <small>长 Ping 一次最多选 24 台</small>}
  </div>;
  return {cameraOnly,allowed,checkbox,controls};
}
