import { useEffect, useRef, useState } from "react";
import { BrowserOpenURL } from "../wailsjs/runtime/runtime";
import { takeVendorRecovery } from "./DeviceSelection";
import { knownRecoveryVendor, localRecoveryURL, recoveryVendors, type RecoveryVendor } from "./vendorRecovery";

export function VendorRecoveryDesk() {
  const [incoming] = useState(takeVendorRecovery);
  const [vendor, setVendor] = useState<RecoveryVendor | "">(() => knownRecoveryVendor(incoming) || "");
  const [ip, setIP] = useState(incoming?.ip || "");
  const [port, setPort] = useState(incoming?.httpPort || "");
  const [https, setHTTPS] = useState(false);
  const box = useRef<HTMLDetailsElement>(null);
  const guide = vendor ? recoveryVendors[vendor] : undefined;
  const endpoint = localRecoveryURL(ip,port,https);
  useEffect(() => {
    if (incoming && box.current) { box.current.open = true; box.current.scrollIntoView({block:"start"}); }
  }, [incoming]);
  return <details ref={box} className="camera-recovery">
    <summary>大华、宇视、普联、水星及雄迈设备找回</summary>
    <fieldset className="recovery-steps"><section>
      <label>设备产品线 <select value={vendor} onChange={e=>{setVendor(e.target.value as RecoveryVendor);}}>
        <option value="">请选择机身标注的产品线</option>
        {Object.entries(recoveryVendors).map(([id,g])=><option key={id} value={id}>{g.label}</option>)}
      </select></label>
      {guide && <>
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
      </>}
    </section></fieldset>
  </details>;
}
