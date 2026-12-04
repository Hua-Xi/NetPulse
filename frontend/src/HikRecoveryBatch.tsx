import { AskAIButton, recoveryOutcomeSummary } from "./aiHandoff";
import { recoveryQRText, type Saved400 } from "./recoveryGuides";
// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { cctvprov, type main } from "../wailsjs/go/models";
import { activation } from "./CameraFields";
import { useDecision } from "./Dialog";
import { dedupeRecoveryCandidates, hasRecoveryIPConflict, matchHikReceipts, recoveryRowKey, validHikCode, validHikResetPassword } from "./HikReceiptList";

type Device = main.RecoveryCandidate;
type Props = {
  candidates: Device[];
  nic: number;
  observedAt: string;
  busy: boolean;
  setBusy: (value: boolean) => void;
  stored: Saved400[];
  invalidate: (device: Device) => void;
  store: (request: Saved400) => void;
  showQR: (serial: string, raw: string) => void;
};

export function HikRecoveryBatch({ candidates, nic, observedAt, busy, setBusy, stored, invalidate, store, showQR }: Props) {
  const rows = dedupeRecoveryCandidates(candidates, nic).filter(d => d.protocol === "SADP");
  const [checked, setChecked] = useState<Record<string, boolean>>({});
  const [codes, setCodes] = useState<Record<string, string>>({});
  const [progress, setProgress] = useState<Record<string, string>>({});
  const [qrOnly, setQrOnly] = useState<Record<string, string>>({});
  const [paste, setPaste] = useState("");
  const [password, setPassword] = useState(""), [repeat, setRepeat] = useState("");
  const [note, setNote] = useState("");
  const [fresh,setFresh]=useState<Record<string,Device>>({});
  const [spots,setSpots]=useState<Record<string,string>>({});
  const [filed,setFiled]=useState<Record<string,boolean>>({});
  const mounted = useRef(true);
  const locked = useRef(false);
  const activeJob = useRef("");
  const decide = useDecision();
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      if (activeJob.current) void api.StopFieldAudit(activeJob.current).catch(() => {});
    };
  }, []);
  const selected = rows.filter(d => checked[recoveryRowKey(d)]);
  const ready = selected.length > 0 && selected.length <= 64 && selected.every(d =>
    !!d.serial && !!d.mac && !!d.ip && (nic || d.index) > 0 &&
    rows.filter(other => other.serial === d.serial).length === 1);
  const activated = (d: Device) => fresh[recoveryRowKey(d)] ? "已激活" : activation(d.details?.activation);
  const allInactive=ready&&selected.every(d=>activated(d)==="未激活");
  const allActive = ready && selected.every(d => activated(d) === "已激活");
  const resetReady = allActive && validHikResetPassword(password) && password === repeat &&
    selected.every(d => validHikCode(codes[recoveryRowKey(d)] || ""));
  const putProgress = (d: Device, message: string) => {
    if (mounted.current) setProgress(s => ({...s, [recoveryRowKey(d)]:message}));
  };
  function matchCodes() {
    const result = matchHikReceipts(paste, rows);
    if (result.errors.length) { setNote(result.errors.join(" ")); return; }
    const matched: Record<string, string> = {};
    for (const {device, code} of result.matches) {
      const id = recoveryRowKey(device);
      if (!checked[id]) { setNote("清单含未勾选的设备，请核对后再匹配。"); return; }
      matched[id] = code;
    }
    setCodes(s => ({...s, ...matched}));
    setNote("已匹配 " + result.matches.length + " 台。");
    setPaste("");
  }
  async function execute(kind: "materials" | "reset" | "activate") {
    if (busy || locked.current || !ready) return;
    if (kind === "reset" && !resetReady || kind === "materials" && !allActive ||
      kind === "activate" && (!allInactive || !validHikResetPassword(password) || password !== repeat)) return;
    const allRequests = new Set([...stored.map(r => r.serial), ...selected.map(d => d.serial)]);
    if (kind === "materials" && allRequests.size > 64) {
      setNote("本轮最多保留 64 份申请，请先保存并移除已处理的材料。");
      return;
    }
    const prompt = kind === "reset" ? "逐台向所选设备提交官方安全码和同一新密码？设备受理后，请用新密码登录核对。"
      : kind === "materials" ? "逐台获取新的 400 申请并保存 ZIP？这些设备先前的申请可能失效。"
      : "逐台核对此次所选设备的未激活状态并设置初始密码？";
    locked.current = true;
    try {
      if (!await decide(prompt + "\n" + selected.map(d => d.ip + " · " + d.mac + " · " + d.serial).join("\n")) || !mounted.current) return;
      setBusy(true);
      setNote("");
      const files: cctvprov.Request400[] = [];
      if (kind !== "materials") { setCodes({}); setPaste(""); setPassword(""); setRepeat(""); }
      for (const d of selected) {
        if (!mounted.current) return;
        const key = recoveryRowKey(d);
        const index = d.index || nic;
        putProgress(d, kind === "materials" ? "核对设备并读取申请…" : "核对并提交中…");
        try {
          if (kind === "activate") {
            activeJob.current="camera-sadp-reset";
            const audit=await api.CameraSADPActivate(index,d.mac,d.ip,d.serial,password,true);
            if(!mounted.current)return;
            setFresh(rows=>({...rows,[key]:d}));
            setChecked(rows=>({...rows,[key]:false}));
            putProgress(d,"设备已受理激活。"+(audit||""));
          } else if (kind === "reset") {
            activeJob.current = "camera-sadp-reset";
            invalidate(d);
            const audit = await api.CameraSADPResetActivated(index, d.mac, d.ip, d.serial, codes[key], password);
            if (!mounted.current) return;
            setQrOnly(s => ({...s, [key]:""}));
            putProgress(d, "已受理，请用新密码登录核对。" + (audit || ""));
          } else {
            activeJob.current = "camera-sadp-inquiry";
            const live = await api.InspectCameraSADP(index, d.mac, d.ip);
            if (!mounted.current) return;
            if (!live.serial || live.serial !== d.serial) throw Error("本轮序列号与所选设备不匹配，请重新扫描。");
            invalidate(d);
            setQrOnly(s => ({...s, [key]:""}));
            activeJob.current = "camera-sadp-request";
            const result = await api.CameraSADPRequest(index, d.mac, d.ip, d.serial);
            if (!mounted.current) return;
            if (!result.qrText) throw Error("设备未返回申请串。");
            if (result.filename400) {
              const request = new cctvprov.Request400({serial:d.serial, challenge:result.challenge || result.qrText});
              files.push(request);
              store({...request, qrText:recoveryQRText(result, d.model, d.serial)});
              putProgress(d, "已取得二维码与 400 申请");
            } else {
              setQrOnly(s => ({...s, [key]:recoveryQRText(result, d.model, d.serial)}));
              putProgress(d, "已取得二维码，暂不能导出 XML。" + (result.note400 || ""));
            }
          }
        } catch (error) {
          let message = String(error);
          if (kind === "reset" && (message.includes(codes[key]) || message.includes(password))) message = "请现场核对本次请求。";
          putProgress(d, message);
        } finally {
          activeJob.current = "";
        }
      }
      if (kind === "materials" && files.length && mounted.current) {
        const path = await api.SaveHik400Requests(files, true);
        if (mounted.current) setNote(path ? "本次成功获取的 " + files.length + " 份申请已保存为 ZIP。" : "已保留本次申请，可在本页继续导出。");
      }
    } catch (error) {
      if (mounted.current) setNote(String(error));
    } finally {
      locked.current = false;
      if (mounted.current) setBusy(false);
    }
  }
  async function filePoint(id:string,d:Device) {
    if(locked.current||busy)return;
    locked.current=true;
    try {
      if(!await decide("将 "+d.ip+" · "+d.serial+" 和点位备注写入当前现场台账？")||!mounted.current)return;
      setBusy(true);
      const ledger=window.go?.main?.App as unknown as {SavePointLedger(entries:unknown[],observed:string):Promise<void>};
      await ledger.SavePointLedger([{ip:d.ip,mac:d.mac,serial:d.serial,model:d.model,spot:spots[id]||""}],observedAt);
      if(mounted.current)setFiled(rows=>({...rows,[id]:true}));
    }catch(e){putProgress(d,String(e));}
    finally{locked.current=false;if(mounted.current)setBusy(false);}
  }
  if (!rows.length) return null;
  return <details className="recovery-batch"><summary>海康批量激活 / 重置</summary>
    {!busy && <AskAIButton moduleName="批量激活与找回结果" summaryText={recoveryOutcomeSummary(Object.values(progress))}/>}
    <p>按铭牌核对 MAC 和完整序列号，勾选本轮设备。每次最多 64 台。</p>
    {rows.map(d => {
      const id = recoveryRowKey(d);
      const saved = stored.find(r => r.serial === d.serial);
      const raw = saved?.qrText || saved?.challenge || qrOnly[id];
      return <div className="rel-toolbar" key={id}>
        <label><input type="checkbox" checked={!!checked[id]} onChange={e => {
          setChecked(s => ({...s, [id]:e.target.checked}));
          setCodes(s => ({...s, [id]:""}));
        }}/> {d.model || "型号未获取"} · {d.ip} · {d.mac} · {d.serial || "序列号未获取"} · {activated(d)}</label>
        {hasRecoveryIPConflict(d, candidates) && <strong>地址冲突</strong>}
        {checked[id] && activated(d) === "已激活" && <label>本机安全码或长口令
          <input type="password" maxLength={2048} aria-label={d.serial + " 安全码"} autoComplete="off" value={codes[id] || ""}
            onChange={e => setCodes(s => ({...s, [id]:e.target.value}))}/></label>}
        {raw && <button type="button" onClick={() => showQR(d.serial, raw)}>查看此设备二维码</button>}
        {progress[id] && <span role="status">{progress[id]}</span>}
        {fresh[id] && (filed[id]?<small>已入现场台账</small>:<>
          <label>点位备注 <input maxLength={128} value={spots[id]||""} onChange={e=>setSpots(rows=>({...rows,[id]:e.target.value}))}/></label>
          <button type="button" disabled={busy} onClick={()=>void filePoint(id,d)}>写入现场台账</button>
        </>)}
      </div>;
    })}
    <div className="rel-toolbar">
      {allInactive&&<>
        <label>本批初始密码（8–16 位字母/数字/符号）<input type="password" autoComplete="new-password" value={password} onChange={e=>setPassword(e.target.value)}/></label>
        <label>确认本批初始密码<input type="password" autoComplete="new-password" value={repeat} onChange={e=>setRepeat(e.target.value)}/></label>
        <button type="button" disabled={!validHikResetPassword(password)||password!==repeat} onClick={()=>void execute("activate")}>激活所选未激活设备</button>
      </>}
      <button type="button" disabled={!allActive} onClick={() => void execute("materials")}>获取所选设备二维码并导出 ZIP</button>
    </div>
    {selected.length > 0 && !ready && <p>请核对网卡、MAC、唯一完整序列号及数量。</p>}
    {allActive && <>
      <label>粘贴安全码清单（每行「完整序列号或 IP 安全码」）
        <textarea rows={3} autoComplete="off" spellCheck={false} value={paste} onChange={e => setPaste(e.target.value)} /></label>
      <button type="button" disabled={!paste.trim()} onClick={matchCodes}>填入已勾选设备</button>
      <div className="rel-toolbar">
        <label>本批新密码（8–16 位字母/数字/符号）<input type="password" autoComplete="new-password" value={password} onChange={e => setPassword(e.target.value)}/></label>
        <label>再次输入本批新密码<input type="password" autoComplete="new-password" value={repeat} onChange={e => setRepeat(e.target.value)}/></label>
        <button type="button" className="primary" disabled={!resetReady} onClick={() => void execute("reset")}>提交所选设备重置</button>
      </div>
    </>}
    {note && <p role="status">{note}</p>}
  </details>;
}
