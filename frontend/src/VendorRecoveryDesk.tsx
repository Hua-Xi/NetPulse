import { useState } from "react";
import { BrowserOpenURL } from "../wailsjs/runtime/runtime";
import { localRecoveryURL, recoveryVendors, type RecoveryVendor } from "./vendorRecovery";
import type { CameraDetails } from "./CameraFields";

export function VendorRecoveryDesk({vendor, device}: {vendor: RecoveryVendor; device?: CameraDetails}) {
  const [ip, setIP] = useState(device?.ip || "");
  const [port, setPort] = useState(device?.httpPort || "");
  const [https, setHTTPS] = useState(false);
  const guide = recoveryVendors[vendor];
  const endpoint = localRecoveryURL(ip,port,https);
  return <section aria-label={guide.label + "找回步骤"}>
    <h3>2 · {guide.label}找回指南</h3>
    <ol>{guide.steps.map(s=><li key={s}>{s}</li>)}</ol>
    <div className="rel-toolbar">
      <button onClick={()=>BrowserOpenURL(guide.url)}>查看此产品线官方说明</button>
    </div>
    <div className="rel-toolbar">
      <label>设备 IPv4 <input value={ip} onChange={e=>setIP(e.target.value.trim())} placeholder="192.168.1.20"/></label>
      <label>管理端口 <input value={port} onChange={e=>setPort(e.target.value.trim())} placeholder={https?"443":"80"} inputMode="numeric"/></label>
      <label><input type="checkbox" checked={https} onChange={e=>setHTTPS(e.target.checked)}/> HTTPS</label>
      <button disabled={!endpoint} onClick={()=>BrowserOpenURL(endpoint)}>打开设备登录页</button>
    </div>
  </section>;
}
