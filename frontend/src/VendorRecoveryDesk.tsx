import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { BrowserOpenURL } from "../wailsjs/runtime/runtime";
import { takeVendorRecovery } from "./DeviceSelection";
import { useDecision } from "./Dialog";
import { knownRecoveryVendor, localRecoveryURL, recoveryVendors, type RecoveryVendor } from "./vendorRecovery";

export function VendorRecoveryDesk() {
  const [incoming] = useState(takeVendorRecovery);
  const [vendor, setVendor] = useState<RecoveryVendor | "">(() => knownRecoveryVendor(incoming) || "");
  const [ip, setIP] = useState(incoming?.ip || "");
  const [serial, setSerial] = useState(incoming?.serial || "");
  const [port, setPort] = useState(incoming?.httpPort || "");
  const [https, setHTTPS] = useState(false);
  const [material, setMaterial] = useState<Awaited<ReturnType<typeof api.ImportVendorRecoveryMaterial>>>();
  const [busy, setBusy] = useState(false), [message, say] = useState("");
  const [shared, setShared] = useState(false);
  const box = useRef<HTMLDetailsElement>(null);
  const decide = useDecision();
  const guide = vendor ? recoveryVendors[vendor] : undefined;
  const endpoint = localRecoveryURL(ip,port,https);
  const kind = material?.mime === "application/xml" ? "xml" : "qr";
  useEffect(() => {
    if (incoming && box.current) { box.current.open = true; box.current.scrollIntoView({block:"start"}); }
  }, [incoming]);
  async function run(job: () => Promise<void>) {
    setBusy(true); say("");
    try { await job(); } catch (e) { say(String(e)); } finally { setBusy(false); }
  }
  async function load(kind: string) {
    if (!vendor) return;
    const item = await api.ImportVendorRecoveryMaterial(vendor,kind);
    if (item?.name) {
      setMaterial(item);
      say(kind === "qr" ? "已在本机识别出二维码。请核对截图来源、设备和生成时间。" : "XML 结构校验通过。请核对原厂工具、设备和申请批次。");
    }
  }
  async function share() {
    if (!material || !vendor) return;
    const session = (await api.LANLinkStatus()).session;
    if (!session?.peer) throw Error("请先在手机直连中配对工程宝。");
    if (!await decide(`将 ${guide?.label} 的 ${material.name} 共享给已配对的 ${session.peer}？同一局域网使用明文 HTTP。该工程宝在配对到期前可下载材料。`)) return;
    const selection = {kind, ip, serial, vendor: vendor === "xm" ? "xiongmai" : vendor, vendorLabel: recoveryVendors[vendor].label, source: "operator-selected", payload: material.payload};
    await api.ShareRecoveryLANLink(selection,session.origin,session.peer,session.pin);
    setShared(true); say("已共享，可在工程宝的手机直连页读取。");
  }
  return <details ref={box} className="camera-recovery" onToggle={e=>{
    if (e.target===e.currentTarget && !e.currentTarget.open) {setMaterial(undefined);say("");}
  }}>
    <summary>大华、宇视、普联、水星及雄迈设备找回</summary>
    <fieldset disabled={busy} className="recovery-steps"><section>
      <label>设备产品线 <select value={vendor} onChange={e=>{setVendor(e.target.value as RecoveryVendor);setMaterial(undefined);say("");}}>
        <option value="">请选择机身标注的产品线</option>
        {Object.entries(recoveryVendors).map(([id,g])=><option key={id} value={id}>{g.label}</option>)}
      </select></label>
      {guide && <>
        <ol>{guide.steps.map(s=><li key={s}>{s}</li>)}</ol>
        <div className="rel-toolbar">
          <button onClick={()=>BrowserOpenURL(guide.url)}>查看此产品线官方说明</button>
          {vendor==="mercury" && <button onClick={()=>BrowserOpenURL("https://service.mercurycom.com.cn/article-1643.html")}>核对水星安全码类型</button>}
          {vendor==="xm" && <button onClick={()=>BrowserOpenURL("https://www.xiongmaitech.com/about/contact/3")}>联系雄迈技术支持</button>}
        </div>
        <div className="rel-toolbar">
          <label>设备 IPv4 <input value={ip} onChange={e=>setIP(e.target.value.trim())} placeholder="192.168.1.20"/></label>
          <label>管理端口 <input value={port} onChange={e=>setPort(e.target.value.trim())} placeholder={https?"443":"80"} inputMode="numeric"/></label>
          <label><input type="checkbox" checked={https} onChange={e=>setHTTPS(e.target.checked)}/> HTTPS</label>
          <button disabled={!endpoint} onClick={()=>BrowserOpenURL(endpoint)}>打开设备登录页</button>
        </div>
        {(guide.qr || vendor==="dahua") && <>
          <p>从设备登录页、录像机本机屏幕或官方工具取得本次申请的材料。导入后只在本机预览和校验。</p>
          <div className="rel-toolbar">
            {guide.qr && <button onClick={()=>void run(()=>load("qr"))}>读取原厂二维码截图</button>}
            {vendor==="dahua" && <button onClick={()=>void run(()=>load("xml"))}>读取 ConfigTool 申请或回件 XML</button>}
          </div>
        </>}
        {material && <>
          {kind==="qr" && <img width="240" style={{maxWidth:"100%",objectFit:"contain"}} alt="导入的设备找回二维码" src={`data:${material.mime};base64,${material.payload}`}/>}
          <p>材料与设备由操作员关联。设备归属和申请有效性需在原厂流程中核验。</p>
          <p>{material.name} · SHA-256 <code style={{overflowWrap:"anywhere"}}>{material.digest}</code></p>
          <div className="rel-toolbar">
            <button onClick={()=>void run(async()=>{const path=await api.SaveVendorRecoveryMaterial(vendor,kind,material);if(path)say("已原样保存到 "+path);})}>原样另存</button>
            {kind==="xml" && <label>原设备序列号 <input value={serial} onChange={e=>setSerial(e.target.value.trim())}/></label>}
            <button disabled={kind==="xml" && (!endpoint || !serial)} onClick={()=>void run(share)}>共享给配对工程宝</button>
            <button onClick={()=>{setMaterial(undefined);say("");}}>清除本机预览</button>
          </div>
        </>}
      </>}
      {shared && <button onClick={()=>void run(async()=>{await api.RevokeRecoveryLANLink();setShared(false);say("后续下载已撤销。");})}>撤销材料共享</button>}
      {message && <p role="status">{message}</p>}
    </section></fieldset>
  </details>;
}
