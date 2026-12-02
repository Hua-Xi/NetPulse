// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useState } from "react";
import type { AdvancedAPI } from "./Advanced";
import { Dialog } from "./Dialog";
import { rescueAddresses, type EngineeringProfile } from "./netcardRescue";

type Adapter = Awaited<ReturnType<AdvancedAPI["NetcardInventory"]>>["adapters"][number];
const cidrs = (p: EngineeringProfile) => (p.addresses || []).map(a => a.ip + "/" + a.prefix);
type Pending = { profile: EngineeringProfile; save: boolean; id: string; index: number; adapter: string };

export function EngineeringProfiles({api, adapters, selected, onSelect, admin, busy, run, refresh}: {
  api: AdvancedAPI; adapters: Adapter[]; selected?: Adapter; onSelect: (index: number) => void;
  admin: boolean; busy: boolean; run: (f: () => Promise<void>) => Promise<void>; refresh: () => Promise<void>;
}) {
  const [profiles, setProfiles] = useState<EngineeringProfile[]>([]);
  const [revision, reload] = useState(0);
  const [slot, setSlot] = useState("site-1");
  const [name, setName] = useState("");
  const [addresses, setAddresses] = useState("");
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState<Pending>();
  useEffect(() => {
    let live = true;
    api.NetcardEngineeringProfiles().then(ps => { if (live) setProfiles(ps || []); })
      .catch(e => { if (live) setError(String(e)); });
    return () => { live = false; };
  }, [api, revision]);
  useEffect(() => {
    const p = profiles.find(v => v.key === slot);
    setName(p?.name || "");
    setAddresses(p ? cidrs(p).join("\n") : "");
  }, [profiles, slot]);
  useEffect(() => { setPending(undefined); setNote(""); setError(""); }, [selected?.id]);
  function stage(profile: EngineeringProfile, save: boolean) {
    setNote(""); setError("");
    setPending({ profile, save, id: selected?.id || "", index: selected?.index || 0, adapter: selected?.name || "" });
  }
  function saveDraft() {
    try {
      stage({ key: slot, name: name.trim(), dhcp: false, addresses: rescueAddresses(addresses).map(a => ({...a, skip: false})) }, true);
    } catch (e) { setError(String(e)); }
  }
  function execute(p: Pending) {
    setPending(undefined);
    void run(async () => {
      try {
        if (p.save) {
          await api.NetcardSaveEngineeringProfile(p.profile, true);
          reload(n => n + 1);
          setNote("已保存档案「" + p.profile.name + "」");
        } else {
          setNote(await api.NetcardApplyEngineeringProfile(p.index, p.id, p.profile, true));
        }
      } catch (e) { setError(String(e)); }
      finally { if (!p.save) await refresh(); }
    });
  }
  return <section className="panel alpha-panel" aria-label="工程网卡档案">
    <h2 className="panel-title">工程网卡档案</h2>
    <div className="alpha-controls">
      <label>档案目标网卡 <select aria-label="档案目标网卡" disabled={busy} value={selected?.index ?? ""} onChange={e => onSelect(Number(e.target.value))}>
        {!selected && <option value="">请选择网卡</option>}
        {adapters.map(a => <option key={a.id} value={a.index}>{a.name}</option>)}
      </select></label>
      {selected && <span className="subtle">{selected.dhcp ? "DHCP 自动获取" : "静态 IPv4"} · {(selected.liveAddresses || []).join("、") || "地址未获取"}</span>}
    </div>
    {!!selected?.ipv4Evidence?.length && <details><summary>当前网卡 IPv4 地址来源</summary>
      {selected.ipv4Evidence.map(r => <p key={r.ip}>{r.ip} ·
        {r.classification === "engineering" ? " 工程档案静态地址" : r.classification === "manual" ? " 手工设置" :
          r.classification === "automatic" ? " 系统自动临时地址" : r.classification === "unknown" ? " 来源待核对" : ""}
        {" · 前缀来源 " + (r.prefixOrigin || "未获取") + " · 后缀来源 " + (r.suffixOrigin || "未获取")}
      </p>)}
    </details>}
    <div className="alpha-controls" aria-label="工程档案快捷栏">
      {profiles.map(p => <button key={p.key} disabled={!admin || !selected?.id || !selected.ipv4 || busy}
        title={p.dhcp ? "启用 IPv4 DHCP" : cidrs(p).join("、")} onClick={() => stage(p, false)}>{p.name}</button>)}
    </div>
    {!admin && <p className="subtle">应用档案需要管理员权限。</p>}
    <details><summary>编辑自定义客户档案</summary>
      <div className="alpha-controls">
        <label>档案位 <select aria-label="档案位" value={slot} disabled={busy} onChange={e => setSlot(e.target.value)}>
          {[1,2,3].map(n => <option key={n} value={"site-"+n}>{n} · {profiles.find(p => p.key === "site-"+n)?.name || "空档案"}</option>)}
        </select></label>
        <label>档案名称 <input maxLength={60} value={name} disabled={busy} onChange={e => setName(e.target.value)} /></label>
      </div>
      <label className="alpha-block">主 IPv4 和辅助 IP（每行一个地址/前缀）
        <textarea rows={3} value={addresses} disabled={busy} onChange={e => setAddresses(e.target.value)} placeholder={"192.168.1.250/24\n192.168.0.250/24"} />
      </label>
      <button disabled={busy || !name.trim() || !addresses.trim()} onClick={saveDraft}>保存到此档案位</button>
    </details>
    {note && <p className="banner success" role="status">{note}</p>}
    {error && <p className="banner warning" role="alert">{error}</p>}
    {pending && <Dialog title={pending.save ? "保存工程档案" : "切换工程网卡档案"} close={() => setPending(undefined)}>
      {pending.save ? <p>将「{pending.profile.name}」保存到档案位 {slot.slice(-1)}，覆盖该位置已有的内容。</p> :
        <p>将「{pending.adapter}」切换至「{pending.profile.name}」。此接口的远程连接可能中断。</p>}
      <p>{pending.profile.dhcp ? "启用 IPv4 DHCP。" : "静态 IPv4 · " + cidrs(pending.profile).join("、")}</p>
      {!pending.save && <p>保留原有手工地址，移除上个工程档案自行添加且本次不需要的地址。档案不写入默认网关或 DNS。</p>}
      <footer><button data-initial-focus onClick={() => setPending(undefined)}>取消</button>
        <button className="button primary" disabled={busy || (!pending.save && (selected?.id !== pending.id || selected?.index !== pending.index))} onClick={() => execute(pending)}>
          {pending.save ? "确认保存" : "确认切换"}</button></footer>
    </Dialog>}
  </section>;
}
