// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useRef, useState } from "react";
import type { AdvancedAPI } from "./Advanced";
import { Dialog } from "./Dialog";

type Adapter = Awaited<ReturnType<AdvancedAPI["NetcardInventory"]>>["adapters"][number];
type Action = "dhcp" | "camera";
type Pending = { action: Action; id: string; index: number; name: string };
export function APIPANotice({api,adapter,admin,openTree,refresh}: {
  api: AdvancedAPI; adapter?: Adapter; admin: boolean; openTree: (index: number) => void;
  refresh: () => Promise<void> | void;
}) {
  const [pending,setPending] = useState<Pending>();
  const [busy,setBusy] = useState(false);
  const [result,setResult] = useState("");
  const [error,setError] = useState("");
  const currentID = useRef(adapter?.id);
  useEffect(() => {
    currentID.current = adapter?.id;
    setPending(undefined); setError(""); setResult("");
    return () => { currentID.current = undefined; };
  },[adapter?.id]);
  const rows = (adapter?.ipv4Evidence || []).filter(r =>
    /^169\.254\./.test(r.ip) && r.classification !== "manual" && r.classification !== "engineering");
  const automatic = rows.some(r => r.classification === "automatic");
  const stage = (action: Action) => {
    if (busy || !admin || !adapter) return;
    setError(""); setResult("");
    setPending({action,index:adapter.index,id:adapter.id,name:adapter.name});
  };
  const execute = async (p: Pending) => {
    if (busy || !adapter || p.id!==adapter.id || p.index!==adapter.index) return;
    setPending(undefined); setBusy(true);
    try {
      let report: string;
      if (p.action === "dhcp") {
        report = await api.NetcardRefreshAPIPADHCP(p.index,p.id,true);
      } else {
        const profile = (await api.NetcardEngineeringProfiles()).find(v=>v.key==="camera");
        if (!profile || currentID.current!==p.id) throw Error("网卡或档案已变化，请重新核对");
        report = await api.NetcardApplyEngineeringProfile(p.index,p.id,profile,true);
      }
      if (currentID.current===p.id) setResult(report);
    } catch(e) {
      if (currentID.current===p.id) setError(String(e));
    } finally {
      try { await refresh(); } catch(e) { if (currentID.current===p.id) setError(v=>(v ? v+"。":"")+"刷新网卡失败："+String(e)); }
      setBusy(false);
    }
  };
  if (!adapter) return null;
  if (!rows.length) return <>{result && <p role="status" className="banner success">{result}</p>}
    {error && <p role="alert" className="banner warning">{error}</p>}</>;
  return <section className="panel alpha-panel" aria-label="169.254 地址提示">
    <h2 className="panel-title">{adapter.name} · 169.254 地址提示</h2>
    {rows.map(row => <p key={row.ip}><strong>当前地址为 {row.ip}</strong>
      {row.classification === "automatic" ? "（未收到路由器 DHCP 分配，系统自动生成的临时地址）" :
        "（地址来源未获取，DHCP 分配情况待核对）"}
    </p>)}
    {rows.length>0 && <details><summary>查看网卡证据</summary>
      {rows.map(row=><p key={row.ip}>{row.ip} · DHCP {adapter.dhcp ? "已启用":"未启用"} · 前缀来源 {row.prefixOrigin || "未获取"} · 后缀来源 {row.suffixOrigin || "未获取"} · 状态 {row.addressState || "未获取"}</p>)}
    </details>}
    {rows.length>0 && <div className="alpha-controls">
      <button disabled={!automatic || !admin || busy} title={!automatic ? "需要明确的 DHCP 自动临时地址证据" : undefined} onClick={()=>stage("dhcp")}>释放并重获 DHCP</button>
      <button disabled={!admin || busy || !adapter.ipv4} onClick={()=>stage("camera")}>切到 192.168.1.250 工程档案</button>
      <button disabled={busy} onClick={()=>openTree(adapter.index)}>进入 169.254 排障树</button>
    </div>}
    {!admin && <p className="subtle">修改网卡需要管理员权限。</p>}
    {result && <p role="status" className="banner success">{result}</p>}
    {error && <p role="alert" className="banner warning">{error}</p>}
    {pending && <Dialog title={pending.action==="dhcp" ? "释放并重获 DHCP" : "切换工程网卡档案"} close={()=>setPending(undefined)}>
      <p>目标网卡 <strong>{pending.name}</strong>。此操作可能中断该网口上的远程桌面和文件传输。</p>
      <p>{pending.action==="dhcp" ? "先释放当前租约，再向 DHCP 服务器重新申请，完成后将回读该接口的实际地址。" : "将切换为静态 192.168.1.250/24，保留原有手工地址，档案不写入默认网关或 DNS。"}</p>
      <footer><button data-initial-focus onClick={()=>setPending(undefined)}>取消</button>
        <button className="button primary" disabled={busy} onClick={()=>void execute(pending)}>确认执行</button></footer>
    </Dialog>}
  </section>;
}
