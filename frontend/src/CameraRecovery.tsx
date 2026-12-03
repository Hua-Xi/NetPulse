import { CameraCredentialFields } from "./CameraCredentialFields";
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
import { takeRecovery } from "./DeviceSelection";
import { HikRecoveryBatch } from "./HikRecoveryBatch";
import { RosterPanel } from "./RosterPanel";
import { HikReceiptList, dedupeRecoveryCandidates, hasRecoveryIPConflict, normalizeRecoveryIP, normalizeRecoveryMAC, recoveryRowKey as rowKey, validHikCode, validHikResetPassword } from "./HikReceiptList";
import { guides, recoveryQRText, type Saved400 } from "./recoveryGuides";
import HikSDKNetwork from "./HikSDKNetwork";
import HikReceiptReset from "./HikReceiptReset";
import { VendorRecoveryDesk } from "./VendorRecoveryDesk";
import "./v050.css";

const hikHelp = "https://www.hikvision.com/cn/password-reset/";
const dahuaHelp = "https://dahuawiki.com/FAQ/Password_Reset_IPC_ConfigTool";
type Candidate = main.RecoveryCandidate;
type RequestFile = main.CameraRecoveryFile;
type XMLPreview = Awaited<ReturnType<typeof api.CheckRecoveryXML>>;
type RecoveryDocument = { file: RequestFile; preview: XMLPreview };

function DocumentInfo({ preview }: { preview: XMLPreview }) {
  return <>
    <strong>{preview.format === "hikvision-400" ? "海康 400 申请文件（纯文本格式）" : preview.format==="hikvision-receipt" ? "海康官方回执（单行 Base64）" : "标准 XML"}</strong>
    {preview.serial && <div>完整序列号 <span className="camera-serial">{preview.serial}</span></div>}
    {preview.root && <div>根元素 {preview.root}</div>}
    <div>{preview.size} 字节</div>
  </>;
}
type ShareSource = "operator-selected" | "device-response" | "vendor-export";
type QRSource = "manual" | "wire" | "sdk" | "email" | "original";
const qrSourceLabel: Record<QRSource, string> = {
  manual: "手工输入的请求串",
  wire: "已免密生成设备重置二维码。可先用微信扫一扫。若未直达，请打开微信小程序「海康威视ONLINE」（服务 → 密码重置 → 摄像机密码重置 → 扫码），从相册选图。取得安全码或回执 XML 后回到本页。",
  sdk: "海康 SDK 返回的请求串。请与原厂工具核对本机型的扫码兼容性。",
  email: "设备通过 ISAPI 返回的找回邮箱二维码",
  original: "操作员选取的二维码原图。已在本机解码；请按设备屏幕或原厂工具核对来源。",
};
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
export type RecoveryOrigin = {
  device: cctvprov.Device;
  login: Pick<cameradesk.Login, "user" | "password">;
};
function recoveryCandidates(list: Candidate[], nic: number) {
  return dedupeRecoveryCandidates(list, nic).filter(d => !nic || !d.index || d.index === nic);
}

export function CameraRecovery({ origin }: { origin?: RecoveryOrigin }) {
  const { device, login } = origin || {};
  const [incoming] = useState(() => takeRecovery());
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
  const target = candidates.find(d => rowKey(d) === key);
  const requestNIC = target?.index || nic;
  const [busy, setBusy] = useState(false),
    [note, setNote] = useState(""),
    [fields, setFields] = useState<string[]>([]);
  const [qr, setQR] = useState(""),
    [manual, setManual] = useState(""),
    [files, setFiles] = useState<RecoveryDocument[]>([]);
  const [preview, setPreview] = useState<{ name: string; details: XMLPreview }>();
  const [editIP, setIP] = useState(incoming?.ip || ""),
    [serial, setSerial] = useState(incoming?.serial || "");
  const [method, setMethod] = useState("code"),
    [code, setCode] = useState(""),
    [password, setPassword] = useState(""),
    [repeatPassword, setRepeatPassword] = useState(""),
    [resetStatus, setResetStatus] = useState("");
  const resetting = useRef(false);
  const [resetResults, setResetResults] = useState<Record<string, {
    ip: string; serial: string; status: string;
  }>>({});
  const [qrText, setQRText] = useState("");
  const [exportName, setExportName] = useState("");
  const [formatNote, setFormatNote] = useState("");
  const [batch400, setBatch400] = useState<Saved400[]>([]);
  const [savedQR, setSavedQR] = useState<{serial: string; image: string} | null>(null);
  const [questions, setQuestions] = useState("");
  const selectionRevision = useRef(0);
  const wireMaterial = useRef<{binding: string; result: cctvprov.SADPMaterial}>();
  function discardWireMaterial() {
    wireMaterial.current = undefined;
    setQR(""); setQRText(""); setExportName(""); setFormatNote(""); setQuestions(""); setDialogNote("");
  }
  const [qrSource, setQRSource] = useState<QRSource>("manual");
  const [inline400, setInline400] = useState(false);
  const showInline400 = inline400 && qrSource === "wire";
  const [didShare, setDidShare] = useState(false);
  const decide = useDecision();
  const [dialogNote, setDialogNote] = useState("");
  const [protocol, setProtocol] = useState("SADP"),
    [operation, setOperation] = useState("reset"),
    [version, setVersion] = useState("");
  const touched = useRef(false);
  const sameCredentialTarget = !!target && device?.vendor === "hikvision" && normalizeRecoveryIP(device.ip) === normalizeRecoveryIP(target.ip) &&
    !!normalizeRecoveryMAC(device.mac) && normalizeRecoveryMAC(device.mac) === normalizeRecoveryMAC(target.mac);
  const [emailUser,setEmailUser] = useState("");
  const [emailPassword,setEmailPassword] = useState("");
  useEffect(() => {
    setEmailUser(sameCredentialTarget ? login?.user || "" : "");
    setEmailPassword(sameCredentialTarget ? login?.password || "" : "");
  }, [key, sameCredentialTarget, login]);
  const httpPort = Number(target?.details.httpPort);
  const emailDevice = sameCredentialTarget && device ? device : target && new cctvprov.Device({
    ip:target.ip, mac:target.mac, vendor:"hikvision",
    baseURL:httpPort > 0 && httpPort <= 65535 ? `http://${target.ip}:${httpPort}` : "",
  });
  const original = files.find(
    ({ file }) => target && file.ip === target.ip && !!target.serial && file.serial === target.serial,
  )?.file;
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
            setKey(rowKey(row));
            chooseNIC(row.index || 0);
            setIP(row.ip);
            setSerial(row.serial);
            setVersion(row.firmware);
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
    setIP(d?.ip || "");
    setSerial(d?.serial || "");
    setVersion(d?.firmware || "");
    setManual("");
    setNote("");
    setFields([]);
    setPreview(undefined);
    clearReset();
  }
  function clearReset() {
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
  function show(code: string, source: QRSource = "manual", inline = false) {
    setInline400(inline);
    setQR(pngFor(code));
    setQRText(source === "wire" ? code : "");
    setQRSource(source);
    setDialogNote("");
  }
  const isDahua = target?.protocol === "DHIP";
  const canReset = target?.protocol === "SADP" && !!target.mac && !!target.ip && !!target.serial && requestNIC > 0;
  const validPassword = validHikResetPassword(password);
  const resetReady = canReset && validHikCode(code) && validPassword && password === repeatPassword;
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
      const auditNote = await api.CameraSADPReset(requestNIC, target.mac, target.ip, target.serial, code, password);
      if (revision === selectionRevision.current) {
        setResetResults(rows => ({...rows, [rowKey(target) + "|" + target.serial]: {
          ip: target.ip, serial: target.serial, status: "已受理",
        }}));
        setResetStatus(`设备 ${target.ip} 已受理。请用新密码登录核对结果。` + (auditNote || ""));
        setBatch400(items => items.filter(item => item.serial !== target.serial));
        setFiles(items => items.filter(({ file }) => file.serial !== target.serial || file.ip !== target.ip));
      }
    } catch (e) {
      if (revision === selectionRevision.current) {
        setResetResults(rows => ({...rows, [rowKey(target) + "|" + target.serial]: {
          ip: target.ip, serial: target.serial, status: String(e).includes("结果待核对") ? "结果待核对" : "提交失败",
        }}));
        const message = String(e);
        setResetStatus(message.includes(code) || message.includes(password)
          ? "未能确认重置结果。请核对设备及官方安全码。" : message);
      }
    } finally {
      resetting.current = false;
      setBusy(false);
    }
  }
  async function readRequest(source: "wire" | "sdk", export400 = false) {
    if (!target || !target.mac || !requestNIC) return;
    if (source === "sdk" && files.length >= 64 && !original)
      throw Error("本批已满 64 台，请先保存并移除已处理的材料。");
    const revision = selectionRevision.current;
    const binding = JSON.stringify([requestNIC, target.ip, normalizeRecoveryMAC(target.mac), target.serial || ""]);
    // Export and a cancelled file dialog share the current device's challenge.
    // Only the explicit QR action, a different device or a reset begins a new round.
    let result = export400 && wireMaterial.current?.binding === binding ? wireMaterial.current.result : undefined;
    if (!result) {
      if ((original || batch400.some(r=>r.serial===target.serial)) && !await decide("已保留这台设备的 XML。重新申请可能使上一份材料失效，继续获取本次申请吗？")) return;
      if (revision !== selectionRevision.current) return;
      discardWireMaterial();
      setBatch400(items=>items.filter(item=>item.serial!==target.serial));
      const read = source === "wire" ? api.CameraSADPRequest : api.CameraSADPSDKRequest;
      try {
        result = await read(requestNIC, target.mac, target.ip, target.serial || "");
      } catch (e) {
        if (revision !== selectionRevision.current) return;
        throw e;
      }
    }
    if (revision !== selectionRevision.current) return;
    if (source === "sdk" && result.xml) {
      const xml = new main.CameraRecoveryFile({ip:target.ip, serial:target.serial, payload:result.xml, source:"device-response"});
      const details = await api.CheckRecoveryXML(xml);
      if (revision !== selectionRevision.current) return;
      setFiles(items => [...items.filter(({ file }) => file.ip !== xml.ip || file.serial !== xml.serial), {file: xml, preview: details}]);
      setPreview({name: "SDK 申请材料", details});
      setNote("海康 SDK 返回了 XML，可原样保存或共享给工程宝。");
      return;
    }
    if (!result.qrText) throw Error("设备没有返回二维码申请串。");
    if (source === "wire") {
      wireMaterial.current = {binding, result};
      setExportName(result.filename400 || "");
      setFormatNote(result.note400 || "");
      const ids = result.enabledQuestions || [];
      setQuestions(result.questionsKnown
        ? ids.length ? "已启用密保题号：" + ids.join("、") : "设备未启用密保问题。"
        : "未能确认密保问题是否启用。");
    }
    show(recoveryQRText(result, target.model, target.serial), source, export400);
    if (export400 && source === "wire" && result.filename400 && target.serial) {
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
  const official = () => BrowserOpenURL(isDahua ? dahuaHelp : hikHelp);
  async function importQR(file: File) {
    if (!target?.serial || file.size > 2*1024*1024 || file.size < 33)
      throw Error("请选择所选设备的原厂二维码 PNG（最大 2 MiB）。");
    const encoded = base64Bytes(new Uint8Array(await file.arrayBuffer()));
    await api.CheckCameraRecoveryPNG(encoded);
    setQR("data:image/png;base64," + encoded);
    setQRText("");
    setQRSource("original"); setDialogNote("");
  }
  async function share(kind: "qr" | "xml", payload: string, source: ShareSource) {
    if (!target?.serial) throw Error("请先核对设备序列号");
    const session = (await api.LANLinkStatus()).session;
    if (!session?.peer) throw Error("请先在手机直连中配对一台工程宝。");
    const what = kind === "qr" ? "二维码" : "原厂 XML";
    const originLabel = source === "operator-selected" ? "操作员选取" : source === "device-response" ? "设备接口返回" : "按序列号匹配的导出文件";
    const until = new Date(session.until).toLocaleTimeString();
    if (!await decide(`将关联到 ${target.ip} 的${what}（${originLabel}）共享给已配对的 ${session.peer}？局域网使用明文 HTTP。对方可在 ${until} 前下载；你可随时撤销后续下载。`)) return;
    await api.ShareRecoveryLANLink({kind, ip:target.ip, serial:target.serial, payload, vendor:"hikvision",vendorLabel:"海康威视",source}, session.origin,session.peer,session.pin);
    setDidShare(true);
    (kind === "qr" ? setDialogNote : setNote)("已共享给 " + session.peer + "，工程宝可在手机直连中读取。");
  }
  async function importXML(input: File, mode: "preview" | "request") {
    const revision = selectionRevision.current;
    setPreview(undefined);
    if (!input.size || input.size > 131072) throw Error("请选择不超过 128 KiB 的 XML 文件。");
    const ip = mode === "request" ? editIP : target?.ip || "";
    const selectedSerial = mode === "request" ? serial : target?.serial || "";
    const bytes = new Uint8Array(await input.arrayBuffer());
    const file = new main.CameraRecoveryFile({ip, serial: selectedSerial, payload: base64Bytes(bytes), source: "operator-selected"});
    const details = await api.CheckRecoveryXML(file);
    if (revision !== selectionRevision.current) return;
    setPreview({name: input.name, details});
    if (mode === "preview") return;
    file.serial = selectedSerial || details.serial || "";
    if (!ip || !file.serial) throw Error("已预览文件；加入批量清单前，请在手工模式填写原设备 IP 和完整序列号。");
    if (details.format === "hikvision-receipt") throw Error("请在设置新密码处提交所选设备的回执文件。");
    if (details.format === "xml" && /^encrypt(?:[._-].*)?\.xml$/i.test(input.name))
      throw Error("已预览官方回执。请在原厂工具中导入回执。");
    if (files.length >= 64) throw Error("每批最多 64 台，请先保存并移除已处理的材料。");
    if (files.some(item => item.file.ip === ip && item.file.serial === file.serial))
      throw Error("这台设备已有一份请求，请先移除旧文件。");
    if (!selectedSerial && details.serial) setSerial(details.serial);
    setFiles(items => [...items, {file, preview: details}]);
    setNote("已校验并加入 XML，保存时保留原始字节。");
  }
  return (
    <div className="rel panel">
      <VendorRecoveryDesk />
      <section className="camera-recovery" aria-label="海康与大华设备找回">
      <fieldset disabled={busy} className="recovery-steps">
        <section>
          <h3>1 · 选设备</h3>
          <div className="rel-toolbar">
            <label>
              连接设备的网卡
              <select value={nic} onChange={e => {
                const next = Number(e.target.value);
                pick(recoveryCandidates(list, next).find(d => rowKey(d) === key));
                chooseNIC(next);
                setDiscoveredAt("");
                setBatch400([]);
                setFiles([]);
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
                  const unique = recoveryCandidates(rows, nic);
                  setList(rows);
                  setDiscoveredAt(new Date().toISOString());
                  pick(unique.find(d => rowKey(d) === key) || (unique.length === 1 ? unique[0] : undefined));
                  setNote(
                    unique.length
                      ? "找到 " + unique.length + " 台设备。"
                      : "未收到海康或大华设备回包，请核对网卡和 VLAN。",
                  );
                })
              }
            >
              扫局域网设备
            </button>
            <label>
              发现的设备
              <select
                value={key}
                onChange={(e) =>
                  pick(candidates.find((d) => rowKey(d) === e.target.value))
                }
              >
                <option value="">请选择</option>
                {candidates.map((d) => (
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
        </section>
        {discoveredAt && <HikRecoveryBatch key={nic + "|" + discoveredAt} candidates={candidates}
          nic={nic} busy={busy} setBusy={setBusy} stored={batch400} observedAt={discoveredAt}
          invalidate={d => {
            setBatch400(items => items.filter(i => i.serial !== d.serial));
            setFiles(items => items.filter(({ file }) => file.serial !== d.serial || file.ip !== d.ip));
            if (target && rowKey(d) === key) discardWireMaterial();
          }}
          store={item => setBatch400(rows => [...rows.filter(r => r.serial !== item.serial), item])}
          showQR={(sn, text) => setSavedQR({serial:sn, image:pngFor(text)})} />}
        <section>
          <h3>2 · 获取找回材料</h3>
          {!target ? <p>选中设备后，这里会显示它支持的找回方式。</p> : <>
          {!isDahua && target && !requestNIC && <p>请选择连接这台设备的具体网卡。</p>}
          <div className="rel-toolbar">
            {!isDahua && <button className="primary" disabled={!target?.mac || !requestNIC}
              onClick={() => void run(() => readRequest("wire"))}>一键获取重置二维码</button>}
            {!isDahua && <button disabled={!target?.mac || !requestNIC} onClick={() => void run(() => readRequest("wire", true))}>一键导出 400 XML</button>}
            <button
              disabled={!target}
              onClick={() =>
                void run(async () => {
                  if (!target) return;
                  setFields([]);
                  if (isDahua) {
                    setNote(
                      "请在大华 ConfigTool 的密码重置页，按设备显示的方式导出 XML 或扫码。",
                    );
                    return;
                  }
                  const r = await api.InspectCameraSADP(
                    requestNIC,
                    target.mac,
                    target.ip,
                  );
                  setFields(r.fields || []);
                  setNote(r.message);
                  if (r.serial) setSerial(r.serial);
                  if (r.firmware) setVersion(r.firmware);
                })
              }
            >
              忘记密码 · 获取设备发现信息
            </button>
            <button onClick={official}>
              {isDahua ? "打开大华官方指引" : "打开海康 400 重置页"}
            </button>
          </div>
          <p>
            设备回报的序列号可用于核对铭牌。按设备支持的方式取得本次申请，等待官方回复期间请保持供电。
          </p>
          {qr && showInline400 && target &&
            <section aria-label="本次 400 申请二维码">
              <h4>本次申请的重置二维码</h4>
              <div className="recovery-qr"><img alt="设备找回二维码" width={320} src={qr}/></div>
              <p>可先用微信扫一扫。若未直达，请打开微信小程序「海康威视ONLINE」（服务 → 密码重置 → 摄像机密码重置 → 扫码），从相册选图。取得安全码或回执 XML 后回到本页。</p>
              <p>设备 {target.ip} · 序列号 {target.serial || "未获取"}</p>
              {wireMaterial.current?.result.requestType === "getcode" && <p>扫码后按海康小程序提示下载重置口令。可导入回执 XML，或粘贴其中的单行长口令。</p>}
              {questions && <p>{questions}</p>}
              {formatNote && <p>400 文件暂不可导出：{formatNote}。仍可扫码申请。</p>}
              <div className="rel-toolbar">
                {exportName && <button disabled={busy} onClick={()=>void saveCurrent400(target.serial,wireMaterial.current?.result.challenge || qrText,selectionRevision.current)}>保存本次申请 {exportName}</button>}
                <button disabled={busy} onClick={()=>void copyWireText()}>复制原始串</button>
              </div>
              {dialogNote && <p role="status">{dialogNote}</p>}
            </section>}
          {!isDahua && (
            <>
              {emailDevice && <CameraCredentialFields devices={[emailDevice]} user={emailUser} password={emailPassword} setUser={setEmailUser} setPassword={setEmailPassword} disabled={busy}/>}
              <div className="rel-toolbar">
                <button disabled={!target} onClick={() => void run(async () => {
                  if (!target || !emailDevice) return;
                  const creds = {user:emailUser, password:emailPassword, remember:false, newPassword:""};
                  show(await api.CameraRecoveryQR(target.index || nic, emailDevice, creds), "email");
                })}>{sameCredentialTarget ? "用所选设备的管理员凭据读取邮箱二维码" : "读取设备恢复邮箱二维码"}</button>
                <button disabled={!target?.serial || !!original || files.length >= 64}
                  onClick={() => void run(async () => {
                    if (!target) return;
                    const revision = selectionRevision.current;
                    const file = await api.ReadSADPExportFolder(target.ip, target.serial);
                    if (file?.payload && revision === selectionRevision.current) {
                      const details = await api.CheckRecoveryXML(file);
                      if (revision !== selectionRevision.current) return;
                      setFiles(items => [...items, {file, preview: details}]);
                      setPreview({name: "原厂导出材料", details});
                      setNote("已按设备序列号读取原厂导出的 XML，可保存或加入批量 ZIP。");
                    }
                  })}>从原厂导出目录读取 XML</button>
              </div>
              <div className="rel-toolbar">
                <button onClick={() => void run(async () => { setNote(await api.OpenHikvisionRecoveryTool()); })}>打开本机海康找回工具</button>
                <label>打开原厂二维码 PNG
                  <input type="file" accept="image/png,.png" disabled={!target?.serial} onChange={(e) => {
                    const file = e.target.files?.[0]; e.target.value = "";
                    if (file) void run(() => importQR(file));
                  }}/>
                </label>
              </div>
              <details>
                <summary>更多找回方式（SDK / 原厂 XML）</summary>
                <button disabled={!target?.serial || !target.mac || !requestNIC}
                  onClick={() => void run(() => readRequest("sdk"))}>读取海康 SDK 申请（请求串 / XML）</button>
                <button disabled={!canReset} onClick={()=>{
                  clearReset();
                  setMethod("xml");
                  requestAnimationFrame(()=>document.getElementById("hik-receipt-reset")?.scrollIntoView());
                }}>导入官方回执文件（Encrypt.xml）重置</button>
                <p>SDK 方式需要 Windows x64、已就绪的抓包驱动及海康官方 Win64 SADP SDK。将官方 Sadp.dll 和配套依赖放在 Windows 程序目录下的 <code>NetPulse\HikvisionSADP</code>。NetPulse 原样保留 SDK 返回的 XML，也可将设备请求串绘成二维码。请在现场核对固件支持的格式。</p>
                <p>使用 XML 申请时，在海康 SADP 或交付助手中选同一序列号，点击「忘记密码」并导出特征码文件，随后选择导出目录。文件已改名或目录有多份申请时，可在手工模式中指定一份 XML。</p>
                {canReset && target && <HikSDKNetwork key={key+"|"+requestNIC} nic={requestNIC} device={target}/>}
                <button onClick={() => BrowserOpenURL("https://open.hikvision.com/osp")}>获取海康官方 SDK</button>
                <button onClick={() => BrowserOpenURL("https://partners.hikvision.com/tools/")}>下载海康交付助手</button>
              </details>
            </>
          )}
          {questions && !qr && <p>{questions}</p>}
          {fields.length > 0 && (
            <details>
              <summary>查看脱敏回包结构</summary>
              <pre>{fields.join("\n")}</pre>
            </details>
          )}
          {original && (
            <button
              onClick={() =>
                void run(async () => {
                  if (await api.SaveOriginalRecoveryXML(original))
                    setNote("已保存原厂 XML。");
                })
              }
            >
              保存请求 .xml 文件
            </button>
          )}
          {original && !isDahua && <button onClick={() => void run(() => share("xml", original.payload, original.source === "device-response" ? "device-response" : original.source === "vendor-export" ? "vendor-export" : "operator-selected"))}>共享这份 XML 给工程宝</button>}
          </>}
          <label>导入找回 XML 并预览
            <input type="file" accept=".xml" onChange={e => {
              const file = e.target.files?.[0]; e.target.value = "";
              if (file) void run(() => importXML(file, "preview"));
            }}/>
          </label>
          {preview && <section aria-label="导入文件预览">
            <h4>{preview.name}</h4>
            <DocumentInfo preview={preview.details}/>
          </section>}
          {didShare && <button onClick={() => void run(async () => {
            await api.RevokeRecoveryLANLink(); setDidShare(false); setNote("已撤销本次配对中全部找回材料的下载。");
          })}>撤销找回材料共享</button>}
          {target && <p role="status">{busy ? "正在处理…" : note}</p>}
        </section>
        <section>
          <h3>3 · 设置新密码</h3>
          {candidates.some(d => d.protocol === "SADP") && <HikReceiptList
            key={nic} candidates={candidates} onApply={(row, securityCode, commonPassword) => {
              pick(row);
              setMethod("code");
              setCode(securityCode);
              if (commonPassword) {
                setPassword(commonPassword);
                setRepeatPassword(commonPassword);
              }
            }} />}

          {!target ? <p>先在第 1 步选中要找回的设备。</p> : isDahua ? (
            <button onClick={official}>查看大华官方密码重置步骤</button>
          ) : (
            <>
              <label>
                验证方式
                <select value={method} onChange={e => {
                  setMethod(e.target.value);
                  clearReset();
                }}>
                  <option value="code">使用海康官方安全码</option>
                  <option value="xml">使用官方 XML 回执</option>
                </select>
              </label>
              {method === "code" ? (
                <>
                  <p>8 位安全码或长串重置口令均可直接粘贴。新密码需为 8 至 16 字节，建议组合大小写字母、数字或符号。</p>
                  {!canReset && <p>请核对所选网卡，以及设备返回的 IP、MAC 和完整序列号。</p>}
                  <div className="rel-toolbar">
                    <label>官方安全码
                      <input type="password" autoCapitalize="none" autoComplete="off" spellCheck={false}
                        maxLength={2048} value={code} onChange={e => {setCode(e.target.value); setResetStatus("");}} />
                    </label>
                    <label>新管理员密码
                      <input type="password" autoComplete="new-password" value={password}
                        onChange={e => {setPassword(e.target.value); setResetStatus("");}} />
                    </label>
                    <label>再次输入新密码
                      <input type="password" autoComplete="new-password" value={repeatPassword}
                        onChange={e => setRepeatPassword(e.target.value)} />
                    </label>
                    <button className="primary" disabled={!resetReady}
                      onClick={() => void resetSelected()}>重置所选设备密码</button>
                  </div>
                  {code && !validHikCode(code) && <p>请输入 8 位半角字母数字安全码，或海康官方单行长口令。</p>}
                  {password && !validPassword && <p>密码需为 8 至 16 字节，且不能含有控制字符。</p>}
                  {repeatPassword && repeatPassword !== password && <p>两次输入的密码不一致。</p>}
                  <p role="status">{resetStatus}</p>
                </>
              ) : (
                <div id="hik-receipt-reset">
                  {canReset ? <HikReceiptReset key={key+"|"+requestNIC} device={target} nic={requestNIC}/> :
                    <p>请先核对海康设备的网卡、IP、MAC 和完整序列号。</p>}
                </div>
              )}
            </>
          )}
          {Object.keys(resetResults).length > 0 && <>
            <h4>本轮重置记录</h4>
            <ul>{Object.entries(resetResults).map(([id, result]) => <li key={id}>
              {result.ip} · {result.serial} · {result.status}
            </li>)}</ul>
          </>}
        </section>
        {batch400.length>0 && <section>
          <h3>本轮 400 申请（{batch400.length} 台）</h3>
          {batch400.map(item=><div key={item.serial}>{item.serial} · {item.serial.slice(-9)}.xml{" "}
            <button onClick={() => setSavedQR({serial:item.serial, image:pngFor(item.qrText || item.challenge)})}>查看已存二维码</button>
            <button onClick={()=>setBatch400(items=>items.filter(r=>r.serial!==item.serial))}>移除</button></div>)}
          <button onClick={()=>void run(async()=>{
            if(await api.SaveHik400Requests(batch400,true)) setNote("已保存 400 申请 ZIP。");
          })}>导出 400 申请 ZIP</button>
        </section>}
      </fieldset>
      {discoveredAt && <fieldset disabled={busy} className="recovery-steps"><RosterPanel key={nic} devices={candidates} observedAt={discoveredAt} /></fieldset>}
      <details>
        <summary>高级 / 手工模式</summary>
        <label>
          原厂工具给出的重置串
          <input
            className="recovery-string"
            type="text"
            autoComplete="off"
            spellCheck={false}
            maxLength={2048}
            value={manual}
            onChange={(e) => setManual(e.target.value)}
          />
        </label>
        <button
          disabled={!manual || busy}
          onClick={() => void run(async () => show(manual))}
        >
          用原厂重置串生成二维码
        </button>

        <details>
          <summary>整理原厂 XML · 支持多台打包</summary>
          <div className="rel-toolbar">
            <label>
              原设备 IP
              <input value={editIP} onChange={(e) => setIP(e.target.value)} />
            </label>
            <label>
              序列号
              <input
                value={serial}
                onChange={(e) => setSerial(e.target.value)}
              />
            </label>
            <label>
              原厂请求 XML
              <input
                type="file"
                accept=".xml"
                disabled={busy}
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  e.target.value = "";
                  if (f) void run(() => importXML(f, "request"));
                }}
              />
            </label>
          </div>
          {files.map(({file: f, preview: details}, i) => (
            <div key={f.ip + "|" + f.serial}>
              <div>{f.ip}{!details.serial && <> · <span className="camera-serial">{f.serial}</span></>}</div>
              <DocumentInfo preview={details}/>
              <button
                onClick={() =>
                  void run(async () => {
                    await api.SaveOriginalRecoveryXML(f);
                  })
                }
              >
                另存 XML
              </button>
              <button onClick={() => setFiles(files.filter((_, j) => j !== i))}>
                移除
              </button>
            </div>
          ))}
          <button
            disabled={!files.length || busy}
            onClick={() =>
              void run(async () => {
                if (await api.SaveRecoveryRequests(files.map(item => item.file)))
                  setNote("已保存请求 ZIP。");
              })
            }
          >
            保存请求 ZIP
          </button>
        </details>
        <details>
          <summary>新机激活及各厂商找回说明</summary>
          <p>新机先在厂商工具的未激活列表中选中设备，设置管理员密码。</p>
          {guides.map(([brand, steps, url]) => (
            <p key={brand}>
              <b>{brand}</b> · {steps}{" "}
              <button onClick={() => BrowserOpenURL(url)}>查看官方说明</button>
            </p>
          ))}
          <div className="rel-toolbar">
            <select
              aria-label="协议"
              value={protocol}
              onChange={(e) => setProtocol(e.target.value)}
            >
              <option>SADP</option>
              <option>DHIP</option>
            </select>
            <select
              aria-label="操作"
              value={operation}
              onChange={(e) => setOperation(e.target.value)}
            >
              <option value="reset">找回</option>
              <option value="activate">激活</option>
              <option value="network">跨网段改地址</option>
            </select>
            <input
              aria-label="固件版本"
              value={version}
              onChange={(e) => setVersion(e.target.value)}
            />
            <button
              onClick={() =>
                void run(async () => {
                  await api.CameraRecoverySupport(protocol, operation, version);
                  setNote(protocol === "SADP" && operation === "reset"
                    ? "本机支持凭官方安全码重置，实际结果以该设备的回包为准。"
                    : "已收录。");
                })
              }
            >
              检查协议支持
            </button>
          </div>
        </details>
      </details>
      {savedQR && (
        <Dialog title="已存的 400 申请二维码" close={() => setSavedQR(null)}>
          <p>序列号 {savedQR.serial}</p>
          <div className="recovery-qr">
            <img alt="已存的 400 申请二维码" width={440} src={savedQR.image} />
          </div>
        </Dialog>
      )}
      {qr && !showInline400 && (
        <Dialog
          title="设备找回二维码"
          close={() => {
            setQR("");
            setQRText("");
            setManual("");
            setDialogNote("");
          }}
        >
          <p>{qrSourceLabel[qrSource]}</p>
          {qrSource === "wire" && questions && <p>{questions}</p>}
          <div className="recovery-qr">
            <img alt="设备找回二维码" width={440} src={qr} />
          </div>
          <div className="rel-toolbar">
            <button
              className="primary"
              onClick={() =>
                void api
                  .SaveCameraRecoveryPNG(qr.split(",")[1], qrSource)
                  .then((p) => {
                    if (p) setDialogNote("已保存 PNG。");
                  })
                  .catch((e) => setDialogNote(String(e)))
              }
            >
              保存二维码 PNG
            </button>
            {qrSource==="wire" && formatNote && <p>400 文件暂不可导出：{formatNote}。仍可扫码申请。</p>}
            {qrSource==="wire" && exportName && target?.serial && qrText && <>
              <button disabled={busy} onClick={()=>void saveCurrent400(target.serial, wireMaterial.current?.result.challenge || qrText, selectionRevision.current)}>
                保存 400 申请 {exportName}
              </button>
              <button disabled={batch400.length>=64 || batch400.some(r=>r.serial===target.serial)} onClick={()=>{
                setBatch400(items=>[...items,{serial:target.serial,challenge:wireMaterial.current?.result.challenge || qrText,qrText}]);
                setDialogNote("已加入本轮 400 申请。可继续选择其他设备，最后导出 ZIP。");
              }}>加入本轮 ZIP</button>
            </>}
            {qrText && <button onClick={()=>void copyWireText()}>复制原始串</button>}
            {qrSource !== "wire" && <button
              disabled={!original}
              title={original ? "" : "请先加入这台设备的原厂 XML"}
              onClick={() =>
                original &&
                void api
                  .SaveOriginalRecoveryXML(original)
                  .catch((e) => setDialogNote(String(e)))
              }
            >
              保存请求 .xml 文件
            </button>}
            <button onClick={official}>
              {isDahua ? "打开大华官方指引" : "打开海康 400 重置页"}
            </button>
          </div>
          {target?.serial && !isDahua && (qrSource === "original" || qrSource === "email" || qrSource === "wire") &&
            <button disabled={busy} onClick={() => {
              setBusy(true);
              void share("qr",qr.split(",")[1],qrSource === "original" ? "operator-selected" : "device-response").catch(e => setDialogNote(String(e))).finally(() => setBusy(false));
            }}>共享这张二维码给工程宝</button>}
          <p role="status">{dialogNote}</p>
        </Dialog>
      )}
      </section>
    </div>
  );
}
