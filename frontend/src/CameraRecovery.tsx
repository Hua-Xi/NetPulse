import { AskAIButton, recoveryOutcomeSummary } from "./aiHandoff";
import { consumeDropCode } from "./dropCode";
import { passwordHint } from "./passwordHint";
import qrCode from "qrcode-generator";
import { useEffect, useRef, useState } from "react";
import { BrowserOpenURL, ClipboardSetText } from "../wailsjs/runtime/runtime";
import * as api from "../wailsjs/go/main/App";
import {
  cctvprov,
  main,
  type cameradesk,
  type discovery,
} from "../wailsjs/go/models";
import { Dialog, useDecision } from "./Dialog";
import { cameraColumns, type CameraDetails } from "./CameraFields";
import { knownRecoveryVendor, recoveryVendors, type RecoveryVendor } from "./vendorRecovery";
import { takeRecovery, takeVendorRecovery } from "./DeviceSelection";
import { HikRecoveryBatch } from "./HikRecoveryBatch";
import { RosterPanel } from "./RosterPanel";
import { HikReceiptList, dedupeRecoveryCandidates, hasRecoveryIPConflict, normalizeRecoveryIP, normalizeRecoveryMAC, recoveryRowKey as rowKey, validHikCode, validHikResetPassword } from "./HikReceiptList";
import { recoveryQRText, type Saved400 } from "./recoveryGuides";


import { VendorRecoveryDesk } from "./VendorRecoveryDesk";
import "./v050.css";

const hikHelp = "https://www.hikvision.com/cn/password-reset/";
type Brand = "hikvision" | RecoveryVendor | "";
function matchesBrand(row: Candidate, brand: Brand) {
  return (brand === "hikvision" && row.protocol === "SADP") || (brand === "dahua" && row.protocol === "DHIP");
}
type Candidate = main.RecoveryCandidate;
function base64Bytes(bytes: Uint8Array) {
  let raw = "";
  for (let i = 0; i < bytes.length; i += 8192)
    raw += String.fromCharCode(...bytes.subarray(i, i + 8192));
  return btoa(raw);
}
function fromSelection(d: CameraDetails) {
  return new main.RecoveryCandidate({
    ip: d.ip,
    mac: d.mac,
    serial: d.serial || "",
    firmware: d.firmware || "",
    model: d.model || "",
    protocol: d.protocols?.includes("SADP") ? "SADP" : "DHIP",
    index: d.interface || 0,
    details: d,
  });
}
function pngFor(code: string) {
  if (!code || code.length > 2048 || /[^\x20-\x7e]/.test(code))
    throw Error("请核对官方工具给出的单行重置串。");
  const qr = qrCode(0, "M");
  qr.addData(code, "Byte");
  qr.make();
  const width = qr.getModuleCount(),
    cell = Math.min(12, Math.floor(1500 / (width + 8)));
  const canvas = document.createElement("canvas");
  canvas.height = canvas.width = (width + 8) * cell;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw Error("无法绘制二维码");
  ctx.fillStyle = "white";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.fillStyle = "black";
  for (let y = 0; y < width; y++)
    for (let x = 0; x < width; x++)
      if (qr.isDark(y, x))
        ctx.fillRect((x + 4) * cell, (y + 4) * cell, cell, cell);
  return canvas.toDataURL("image/png");
}
function LocalRecoveryPreview() {
  const [raw, setRaw] = useState("");
  const [file, setFile] = useState<cctvprov.RecoveryPreview>();
  const [image, setImage] = useState(""), [status, setStatus] = useState("");
  const generation = useRef(0);
  async function inspect(input: File) {
    const revision = ++generation.current;
    setFile(undefined); setRaw(""); setImage(""); setStatus("正在检查 XML…");
    try {
      if (!input.size || input.size > 128 * 1024) throw Error("请选择 不超过 128 KiB 的非空 XML 文件。");
      const payload = base64Bytes(new Uint8Array(await input.arrayBuffer()));
      const result = await api.CheckRecoveryXML(new main.CameraRecoveryFile({ip:"", serial:"", payload, source:"operator-selected"}));
      if (revision !== generation.current) return;
      setFile(result); setRaw(result.challenge || ""); setStatus("");
    } catch (error) {
      if (revision === generation.current) setStatus(String(error));
    }
  }
  return <details className="local-recovery-materials"><summary>已有材料 · 导入 XML 或粘贴申请原文</summary>
    <label>导入本地 XML<input type="file" accept=".xml" onChange={e => {
      const input = e.target.files?.[0]; e.target.value = ""; if (input) void inspect(input);
    }}/></label>
    {file && <p>{file.format === "hikvision-400" ? "海康 400 申请文件 · "+file.serial :
      file.format === "hikvision-receipt" ? "海康官方回执" : "XML 根元素 "+file.root} · {file.size} 字节</p>}
    <label>粘贴申请原文<textarea autoComplete="off" spellCheck={false} value={raw} onChange={e => {
      generation.current++; setRaw(e.target.value); setFile(undefined); setImage(""); setStatus("");
    }}/></label>
    <button disabled={!raw} onClick={() => {
      try {setImage(pngFor(raw)); setStatus("");}
      catch (error) {setImage(""); setStatus(String(error));}
    }}>将原文绘制为二维码</button>
    {image && <div className="recovery-qr"><img alt="本地材料二维码" width={320} src={image}/>
      <button onClick={async () => {
        const revision = generation.current;
        try {
          const path = await api.SaveCameraRecoveryPNG(image.split(",")[1], "manual");
          if (revision === generation.current) setStatus(path ? "已保存 PNG。" : "已取消保存。");
        } catch (error) {if (revision === generation.current) setStatus(String(error));}
      }}>另存本地材料二维码</button></div>}
    {status && <p role="status">{status}</p>}
  </details>;
}
export type RecoveryOrigin = {
  device: cctvprov.Device;
  login: Pick<cameradesk.Login, "user" | "password">;
};
function recoveryCandidates(list: Candidate[], nic: number) {
  return dedupeRecoveryCandidates(list, nic).filter(d => !nic || !d.index || d.index === nic);
}

export function CameraRecovery({ origin }: { origin?: RecoveryOrigin }) {
  const { device } = origin || {};
  const [transferCode, setTransferCode] = useState(consumeDropCode);
  const [incoming] = useState(() => takeRecovery());
  const [vendorDevice] = useState(takeVendorRecovery);
  const vendorOfIncoming = knownRecoveryVendor(vendorDevice || incoming);
  const [brand, setBrand] = useState<Brand>(vendorOfIncoming || (vendorDevice ? "" : "hikvision"));
  const [adapters, setAdapters] = useState<discovery.Adapter[]>([]);
  const [nic, chooseNIC] = useState(incoming?.interface || 0);
  const [adapterError, setAdapterError] = useState("");
  const [list, setList] = useState<Candidate[]>(() =>
    incoming ? [fromSelection(incoming)] : [],
  );
  const [key, setKey] = useState(
    incoming ? rowKey(fromSelection(incoming)) : "",
  );
  const [discoveredAt, setDiscoveredAt] = useState("");
  const candidates = recoveryCandidates(list, nic);
  const brandCandidates = candidates.filter(d => matchesBrand(d,brand));
  const target = brandCandidates.find(d => rowKey(d) === key);
  const requestNIC = target?.index || nic;
  const [busy,setBusy] = useState(false), [note,setNote] = useState("");
  const [qr,setQR] = useState("");
  const [receipt,setReceipt] = useState<{name:string; payload:string; format:string}>();
  const receiptRevision = useRef(0);
  const     [code, setCode] = useState(""),
    [password, setPassword] = useState(""),
    [repeatPassword, setRepeatPassword] = useState(""),
    [resetStatus, setResetStatus] = useState("");
  const resetting = useRef(false);
  const [resetResults, setResetResults] = useState<Record<string, {
    ip: string; serial: string; status: string;
  }>>({});
  const [qrText, setQRText] = useState("");
  const [formatNote, setFormatNote] = useState("");
  const [batch400, setBatch400] = useState<Saved400[]>([]);
  const [savedQR, setSavedQR] = useState<{serial: string; image: string} | null>(null);
  const [questions, setQuestions] = useState("");
  const selectionRevision = useRef(0);
  const wireMaterial = useRef<{binding: string; result: cctvprov.SADPMaterial}>();
  function discardWireMaterial() {
    wireMaterial.current = undefined;
    setQR(""); setQRText(""); setFormatNote(""); setQuestions(""); setDialogNote("");
  }
  const decide = useDecision();
  const [dialogNote, setDialogNote] = useState("");
  const touched = useRef(false);
  useEffect(() => {
    let live = true;
    api.FieldOptions().then(options => {
      if (!live) return;
      const rows = options.adapters || [];
      setAdapters(rows);
      if (!touched.current && rows.length === 1) chooseNIC(current => current || rows[0].index);
    }).catch(() => {
      if (live) setAdapterError("读取网卡失败，请检查网线后重新打开本页。");
    });
    api
      .CameraRecoveryCandidates()
      .then((rows) => {
        if (!live || touched.current) return;
        const combined = new Map<string, Candidate>();
        if (incoming) {
          const d = fromSelection(incoming);
          combined.set(JSON.stringify([d.index, rowKey(d)]), d);
        }
        for (const d of rows || []) combined.set(JSON.stringify([d.index, rowKey(d)]), d);
        const devices = [...combined.values()];
        setList(devices);
        if (!incoming && device && normalizeRecoveryMAC(device.mac)) {
          const matches = dedupeRecoveryCandidates(devices, 0).filter(row =>
            normalizeRecoveryIP(row.ip) === normalizeRecoveryIP(device.ip) && normalizeRecoveryMAC(row.mac) === normalizeRecoveryMAC(device.mac));
          if (matches.length === 1) {
            const row = matches[0];
            setBrand(row.protocol === "DHIP" ? "dahua" : "hikvision");
            setKey(rowKey(row));
            chooseNIC(row.index || 0);
          }
        }
      })
      .catch(() => {
        if (live && !touched.current) setNote("未能读取上次发现，可重新扫描。");
      });
    return () => {
      live = false;
      wireMaterial.current = undefined;
      selectionRevision.current++;
      if (resetting.current) void api.StopFieldAudit("camera-sadp-reset").catch(() => {});
    };
  }, [incoming, device]);
  useEffect(() => {
    setResetResults({});
    discardWireMaterial();
    clearReset();
    selectionRevision.current++;
  }, [nic]);
  function pick(d?: Candidate) {
    touched.current = true;
    selectionRevision.current++;
    discardWireMaterial();
    setKey(d ? rowKey(d) : "");
    setNote("");
    clearReset();
  }
  function clearReset() {
    receiptRevision.current++;
    setReceipt(undefined);
    setCode("");
    setPassword("");
    setRepeatPassword("");
    setResetStatus("");
  }
  async function run(action: () => Promise<void>) {
    setBusy(true);
    setNote("");
    try {
      await action();
    } catch (e) {
      setNote(String(e));
    } finally {
      setBusy(false);
    }
  }
  const canReset = target?.protocol === "SADP" && !!target.mac && !!target.ip && !!target.serial && requestNIC > 0;
  const validPassword = validHikResetPassword(password);
  const resetReady = canReset && (!!receipt || validHikCode(code)) && validPassword && password === repeatPassword;
  async function resetSelected() {
    if (!target || !resetReady || busy || resetting.current) return;
    const revision = selectionRevision.current;
    if (!await decide(`确认给 ${target.model || "海康设备"} 设置新管理员密码？IP ${target.ip}，MAC ${target.mac}，序列号 ${target.serial}。安全码将通过所选网卡组播发送，请使用受信任的维护网络。成功后，使用旧密码的录像机需要更新凭据。`)) return;
    if (revision !== selectionRevision.current || resetting.current) return;
    resetting.current = true;
    discardWireMaterial();
    setBusy(true);
    clearReset();
    setResetStatus("正在核对设备并提交本次重置…");
    try {
      const args = [requestNIC, target.mac, target.ip, target.serial, receipt?.payload || code, password] as const;
      const auditNote = receipt
        ? receipt.format === "hikvision-receipt" ? await api.CameraSADPPlainReceiptReset(...args, true)
          : await api.CameraSADPReceiptReset(...args, false, true)
        : await api.CameraSADPReset(...args);
      if (revision === selectionRevision.current) {
        setResetResults(rows => ({...rows, [rowKey(target) + "|" + target.serial]: {
          ip: target.ip, serial: target.serial, status: "已受理",
        }}));
        setResetStatus(`设备 ${target.ip} 已受理。请用新密码登录核对结果。` + (auditNote || ""));
        setBatch400(items => items.filter(item => item.serial !== target.serial));

      }
    } catch (e) {
      if (revision === selectionRevision.current) {
        setResetResults(rows => ({...rows, [rowKey(target) + "|" + target.serial]: {
          ip: target.ip, serial: target.serial, status: String(e).includes("结果待核对") ? "结果待核对" : /拒绝|锁定|已过期/.test(String(e)) ? "设备已拒绝" : "提交失败",
        }}));
        const message = String(e);
        setResetStatus((code && message.includes(code)) || message.includes(password)
          ? "未能确认重置结果。请核对设备及官方安全码。" : message);
      }
    } finally {
      resetting.current = false;
      setBusy(false);
    }
  }
  async function readRequest(export400 = false) {
    if (!target || !target.mac || !requestNIC) return;
    const revision = selectionRevision.current;
    const binding = JSON.stringify([requestNIC, target.ip, normalizeRecoveryMAC(target.mac), target.serial || ""]);
    // Export and a cancelled file dialog share the current device's challenge.
    // Only the explicit QR action, a different device or a reset begins a new round.
    let result = export400 && wireMaterial.current?.binding === binding ? wireMaterial.current.result : undefined;
    if (!result) {
      if (batch400.some(r=>r.serial===target.serial) && !await decide("已保留这台设备的 XML。重新申请可能使上一份材料失效，继续获取本次申请吗？")) return;
      if (revision !== selectionRevision.current) return;
      discardWireMaterial();
      setBatch400(items=>items.filter(item=>item.serial!==target.serial));
      const read = api.CameraSADPRequest;
      try {
        result = await read(requestNIC, target.mac, target.ip, target.serial || "");
      } catch (e) {
        if (revision !== selectionRevision.current) return;
        throw e;
      }
    }
    if (revision !== selectionRevision.current) return;
    if (!result.qrText) throw Error("设备没有返回二维码申请串。");
    {
      wireMaterial.current = {binding, result};
      setFormatNote(result.note400 || "");
      const ids = result.enabledQuestions || [];
      setQuestions(result.questionsKnown
        ? ids.length ? "已启用密保题号：" + ids.join("、") : "设备未启用密保问题。"
        : "未能确认密保问题是否启用。");
    }
    const text = recoveryQRText(result, target.model, target.serial);
    setQRText(text); setQR(pngFor(text));
    if (export400 && result.filename400 && target.serial) {
      await saveCurrent400(target.serial, result.challenge || result.qrText, revision);
    }
  }
  async function saveCurrent400(sn: string, challenge: string, revision: number) {
    try {
      const item = new cctvprov.Request400({serial: sn, challenge});
      const path = await api.SaveHik400Requests([item], false);
      if (revision === selectionRevision.current) setDialogNote(path ? "已保存 400 申请文件。" : "已取消保存，可继续使用本次二维码或再次保存。");
    } catch (e) {
      if (revision === selectionRevision.current) setDialogNote("400 申请保存失败：" + String(e));
    }
  }
  async function copyWireText() {
    const revision = selectionRevision.current;
    try {
      const copied = await ClipboardSetText(wireMaterial.current?.result.challenge || qrText);
      if (revision === selectionRevision.current) setDialogNote(copied ? "已复制设备返回的原始串。" : "写入剪贴板失败，请重试。");
    } catch {
      if (revision === selectionRevision.current) setDialogNote("写入剪贴板失败，请重试。");
    }
  }
  const official = () => BrowserOpenURL(hikHelp);
  async function loadReceipt(input:File) {
    if (!target) return;
    const revision = ++receiptRevision.current;
    setReceipt(undefined); setCode(""); setResetStatus("");
    try {
      if (!input.size || input.size > 128*1024) throw Error("请选择不超过 128 KiB 的官方回执。");
      const payload = base64Bytes(new Uint8Array(await input.arrayBuffer()));
      const format = await api.CameraSADPReceiptFormat(new main.CameraRecoveryFile({ip:target.ip, serial:target.serial, payload, source:"operator-selected"}));
      if (revision === receiptRevision.current) setReceipt({name:input.name,payload,format});
    } catch (e) {
      if (revision === receiptRevision.current) setResetStatus(String(e));
    }
  }
  return (
    <div className="rel panel">

      <section className="camera-recovery" aria-label="设备找回">
      <fieldset disabled={busy} className="recovery-steps">
        <section>
          <h3>1 · 选设备</h3>
          <label>设备品牌 / 产品线
            <select value={brand} onChange={e => {
              pick(undefined); setBrand(e.target.value as Brand); setSavedQR(null);
            }}>
              {!brand && <option value="">请选择机身标注的产品线</option>}
              <option value="hikvision">海康威视</option>
              {Object.entries(recoveryVendors).map(([id, guide]) => <option key={id} value={id}>{guide.label}</option>)}
            </select>
          </label>
          {(brand === "hikvision" || brand === "dahua") && <>
          <div className="rel-toolbar recovery-picker">
            <label>
              连接设备的网卡
              <select value={nic} onChange={e => {
                const next = Number(e.target.value);
                pick(recoveryCandidates(list, next).find(d => rowKey(d) === key));
                chooseNIC(next);
                setDiscoveredAt("");
                setBatch400([]);
              }}>
                <option value={0}>全部 IPv4 网卡</option>
                {adapters.map((a) => (
                  <option key={a.index} value={a.index}>
                    {a.name}
                  </option>
                ))}
              </select>
            </label>
            <button
              className="primary"
              onClick={() =>
                void run(async () => {
                  touched.current = true;
                  const rows = await api.ScanRecoveryCameras(nic) || [];
                  const unique = recoveryCandidates(rows, nic).filter(d => matchesBrand(d,brand));
                  setList(rows);
                  setDiscoveredAt(new Date().toISOString());
                  pick(unique.find(d => rowKey(d) === key) || (unique.length === 1 ? unique[0] : undefined));
                  setNote(
                    unique.length
                      ? "找到 " + unique.length + " 台设备。"
                      : "未收到当前品牌设备回包，请核对品牌、网卡和 VLAN。",
                  );
                })
              }
            >
              扫局域网设备
            </button>
            <label className="recovery-device-select">
              发现的设备
              <select
                value={key}
                onChange={(e) =>
                  pick(candidates.find((d) => rowKey(d) === e.target.value))
                }
              >
                <option value="">请选择</option>
                {brandCandidates.map((d) => (
                  <option key={rowKey(d)} value={rowKey(d)}>
                    {d.model || d.protocol} · {d.ip} · {d.mac}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {adapterError && <p>{adapterError}</p>}
          {!target && <p role="status">{busy ? "正在处理…" : note || "将电脑接入设备所在的网络，扫描后从列表中选择要找回的设备。"}</p>}
          {target && hasRecoveryIPConflict(target, candidates) && <p role="status">地址冲突 · 同一 IP 有不同 MAC，请按铭牌核对目标设备。</p>}
          {target && (
            <dl className="recovery-facts">
              {cameraColumns(target.details).map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd className={k === "序列号" ? "camera-serial" : undefined}>
                    {v || "未获取"}
                  </dd>
                </div>
              ))}
            </dl>
          )}
          </>}
        </section>
        {brand === "hikvision" && <>
        <section>
          <h3>2 · 获取重置二维码</h3>
            <button className="primary" disabled={!target?.mac || !requestNIC} onClick={()=>void run(()=>readRequest())}>一键获取重置二维码</button>
            <details><summary>厂商专用通道（一般用户点上面一键二维码即可）</summary>
              <button disabled={!target?.mac || !requestNIC} onClick={()=>void run(()=>readRequest(true))}>一键导出 400 XML</button>
              {target && wireMaterial.current?.result.filename400 && <button disabled={batch400.length>=64 || batch400.some(r=>r.serial===target.serial)} onClick={()=>{
                const m=wireMaterial.current?.result;
                const challenge=m?.challenge || m?.qrText;
                if(m && challenge) setBatch400(rows=>[...rows,{serial:target.serial,challenge,qrText:recoveryQRText(m,target.model,target.serial)}]);
              }}>加入本轮 ZIP</button>}
              {batch400.map(item=><div key={item.serial}>{item.serial}
                <button onClick={()=>setSavedQR({serial:item.serial,image:pngFor(item.qrText || item.challenge)})}>查看已存二维码</button>
                <button onClick={()=>setBatch400(items=>items.filter(r=>r.serial!==item.serial))}>移除</button></div>)}
              <button disabled={!batch400.length} onClick={()=>void run(async()=>{if(await api.SaveHik400Requests(batch400,true)) setNote("已保存 400 申请 ZIP。");})}>导出 400 申请 ZIP</button>
            </details>
          <LocalRecoveryPreview key={brand}/>
          {target && <p role="status">{busy ? "正在处理…" : note}</p>}
          {discoveredAt && <AskAIButton moduleName="监控设备发现与恢复指引"
            summaryText={"发现 "+candidates.length+" 台设备"+(target?(hasRecoveryIPConflict(target,candidates)?" · 所选设备存在地址冲突":" · 已选择设备"):"")}
            suggestedQuestion="请根据发现和冲突情况整理官方恢复与现场核对步骤。"/>}
        </section>
        <section>
          <h3>3 · 设置新密码</h3>
          {!canReset ? <p>请先选中已识别完整序列号的海康设备和对应网卡。</p> : <>
            {transferCode && <button onClick={()=>{receiptRevision.current++;setReceipt(undefined);setCode(transferCode);setTransferCode("");setResetStatus("");}}>将快传收到的口令用于当前设备</button>}
            <label>官方安全码<input type="password" value={code} maxLength={2048} autoComplete="off" spellCheck={false}
              placeholder="8 位安全码或官方长口令" onChange={e=>{receiptRevision.current++;setReceipt(undefined);setCode(e.target.value);setResetStatus("");}}/></label>
            <label>选择回执 XML<input type="file" accept=".xml" onChange={e=>{const f=e.target.files?.[0];e.target.value="";if(f)void loadReceipt(f);}}/></label>
            {receipt && <p>已选择 {receipt.name} · {target?.serial}</p>}
            <label>新管理员密码<input type="password" value={password} autoComplete="new-password" onChange={e=>setPassword(e.target.value)}/></label>
            <small>{passwordHint(password)}</small>
            <label>再次输入新密码<input type="password" value={repeatPassword} autoComplete="new-password" onChange={e=>setRepeatPassword(e.target.value)}/></label>
            {repeatPassword && repeatPassword!==password && <p>两次输入的密码不一致。</p>}
            <button className="primary" disabled={!resetReady} onClick={()=>void resetSelected()}>重置所选设备密码</button>
            <p role="status">{resetStatus}</p>
          </>}
          {Object.keys(resetResults).length > 0 && <>
            <h4>本轮重置记录</h4>
            <AskAIButton moduleName="设备重置结果" summaryText={recoveryOutcomeSummary(Object.values(resetResults).map(row=>row.status))}/>
            <ul>{Object.entries(resetResults).map(([id, result]) => <li key={id}>
              {result.ip} · {result.serial} · {result.status}
            </li>)}</ul>
          </>}
        </section>
        {discoveredAt && <HikRecoveryBatch key={nic + "|" + discoveredAt} candidates={candidates}
          nic={nic} busy={busy} setBusy={setBusy} stored={batch400} observedAt={discoveredAt}
          invalidate={d => {
            setBatch400(items => items.filter(i => i.serial !== d.serial));
            if (target && rowKey(d) === key) discardWireMaterial();
          }}
          store={item => setBatch400(rows => [...rows.filter(r => r.serial !== item.serial), item])}
          showQR={(sn, text) => setSavedQR({serial:sn, image:pngFor(text)})} />}
        {candidates.some(d=>d.protocol==="SADP") && <HikReceiptList candidates={candidates} onApply={(row,token,pw)=>{pick(row);setCode(token);setPassword(pw||"");setRepeatPassword(pw||"");}}/>}
        </>}
        {brand && brand !== "hikvision" && <VendorRecoveryDesk key={brand + "|" + key} vendor={brand}
          device={target?.details || (vendorOfIncoming === brand || !vendorOfIncoming ? vendorDevice : undefined)} />}
      </fieldset>
      {(brand === "hikvision" || brand === "dahua") && discoveredAt && <fieldset disabled={busy} className="recovery-steps"><RosterPanel key={nic} devices={candidates} observedAt={discoveredAt} /></fieldset>}
      {savedQR && (
        <Dialog title="已存的 400 申请二维码" close={() => setSavedQR(null)}>
          <p>序列号 {savedQR.serial}</p>
          <div className="recovery-qr">
            <img alt="已存的 400 申请二维码" width={440} src={savedQR.image} />
          </div>
        </Dialog>
      )}
      {qr && (
        <Dialog
          title="设备找回二维码"
          close={() => {
            setQR("");
            setQRText("");
                    setDialogNote("");
          }}
        >
          <p>使用微信小程序「海康威视ONLINE」扫码取得安全码或官方回执。</p>
          {questions && <p>{questions}</p>}
          <div className="recovery-qr">
            <img alt="设备找回二维码" width={440} src={qr} />
          </div>
          <div className="rel-toolbar">
            <button
              className="primary"
              onClick={() =>
                void api
                  .SaveCameraRecoveryPNG(qr.split(",")[1], "wire")
                  .then((p) => {
                    if (p) setDialogNote("已保存 PNG。");
                  })
                  .catch((e) => setDialogNote(String(e)))
              }
            >
              保存二维码 PNG
            </button>
            {formatNote && <p>400 文件暂不可导出：{formatNote}。仍可扫码申请。</p>}
            {qrText && <button onClick={()=>void copyWireText()}>复制原始串</button>}
            <button onClick={official}>
              打开海康 400 重置页
            </button>
          </div>
          <p role="status">{dialogNote}</p>
        </Dialog>
      )}
      </section>
    </div>
  );
}
