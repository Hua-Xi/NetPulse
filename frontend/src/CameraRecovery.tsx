import qrCode from "qrcode-generator";
import { useEffect, useRef, useState } from "react";
import { BrowserOpenURL } from "../wailsjs/runtime/runtime";
import * as api from "../wailsjs/go/main/App";
import {
  cctvprov,
  main,
  type cameradesk,
  type discovery,
} from "../wailsjs/go/models";
import { Dialog } from "./Dialog";
import { cameraColumns, type CameraDetails } from "./CameraFields";
import { takeRecovery } from "./DeviceSelection";
import { guides } from "./recoveryGuides";

const hikHelp = "https://www.hikvision.com/cn/password-reset/";
const dahuaHelp = "https://dahuawiki.com/FAQ/Password_Reset_IPC_ConfigTool";
type Candidate = main.RecoveryCandidate;
type RequestFile = main.CameraRecoveryFile;
const rowKey = (d: Candidate) => [d.index, d.ip, d.mac].join("|");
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
export function CameraRecovery({
  device,
  login,
  adapters,
  nic,
  chooseNIC,
  adapterError,
}: {
  device?: cctvprov.Device;
  login: cameradesk.Login;
  adapters: discovery.Adapter[];
  nic: number;
  chooseNIC: (n: number) => void;
  adapterError: string;
}) {
  const [incoming] = useState(() => takeRecovery());
  const [list, setList] = useState<Candidate[]>(() =>
    incoming ? [fromSelection(incoming)] : [],
  );
  const [key, setKey] = useState(
    incoming ? rowKey(fromSelection(incoming)) : "",
  );
  const target = list.find((d) => rowKey(d) === key);
  const [busy, setBusy] = useState(false),
    [note, setNote] = useState(""),
    [fields, setFields] = useState<string[]>([]);
  const [qr, setQR] = useState(""),
    [manual, setManual] = useState(""),
    [files, setFiles] = useState<RequestFile[]>([]);
  const [editIP, setIP] = useState(incoming?.ip || ""),
    [serial, setSerial] = useState(incoming?.serial || "");
  const [method, setMethod] = useState("code"),
    [receipt, setReceipt] = useState(""),
    [code, setCode] = useState("");
  const [dialogNote, setDialogNote] = useState("");
  const [protocol, setProtocol] = useState("SADP"),
    [operation, setOperation] = useState("reset"),
    [version, setVersion] = useState("");
  const box = useRef<HTMLDetailsElement>(null),
    touched = useRef(false);
  const original = files.find(
    (f) => f.ip === target?.ip && !!target.serial && f.serial === target.serial,
  );
  useEffect(() => {
    if (incoming && box.current) {
      box.current.open = true;
      box.current.scrollIntoView({ block: "start" });
    }
    let live = true;
    api
      .CameraRecoveryCandidates()
      .then((rows) => {
        if (!live || touched.current) return;
        const combined = new Map<string, Candidate>();
        if (incoming) {
          const d = fromSelection(incoming);
          combined.set(rowKey(d), d);
        }
        for (const d of rows || []) combined.set(rowKey(d), d);
        setList([...combined.values()]);
      })
      .catch(() => {
        if (live && !touched.current) setNote("未能读取上次发现，可重新扫描。");
      });
    return () => {
      live = false;
    };
  }, [incoming]);
  function pick(d?: Candidate) {
    setKey(d ? rowKey(d) : "");
    setIP(d?.ip || "");
    setSerial(d?.serial || "");
    setVersion(d?.firmware || "");
    setQR("");
    setManual("");
    setNote("");
    setFields([]);
    setReceipt("");
    setCode("");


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
  function show(code: string) {
    setQR(pngFor(code));
    setDialogNote("");
  }
  const isDahua = target?.protocol === "DHIP";
  const official = () => BrowserOpenURL(isDahua ? dahuaHelp : hikHelp);
  async function addXML(file: File) {
    if (!editIP || !serial)
      throw Error("请先选设备，或在手工模式填原设备 IP 和序列号。");
    if (file.size === 0 || file.size > 131072 || files.length >= 64)
      throw Error("每份 XML 最大 128 KiB，每批最多 64 台。");
    if (files.some((f) => f.ip === editIP && f.serial === serial))
      throw Error("这台设备已有一份请求，请先移除旧文件。");
    const bytes = new Uint8Array(await file.arrayBuffer());
    let raw = "";
    for (let i = 0; i < bytes.length; i += 8192)
      raw += String.fromCharCode(...bytes.subarray(i, i + 8192));
    setFiles((v) => [
      ...v,
      new main.CameraRecoveryFile({ ip: editIP, serial, payload: btoa(raw) }),
    ]);
    setNote("已加入原厂请求文件。");
  }
  return (
    <details
      className="camera-recovery"
      ref={box}
      onToggle={(e) => {
        if (e.target === e.currentTarget && !e.currentTarget.open) {
          setCode("");


          setManual("");
          setQR("");
          setReceipt("");
        }
      }}
    >
      <summary>忘记密码与新机激活</summary>
      <fieldset disabled={busy} className="recovery-steps">
        <section>
          <h3>1 · 选设备</h3>
          <div className="rel-toolbar">
            <label>
              连接设备的网卡
              <select value={nic} onChange={(e) => chooseNIC(+e.target.value)}>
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
                  const rows = await api.ScanRecoveryCameras(nic);
                  setList(rows || []);
                  pick(
                    rows?.find((d) => rowKey(d) === key) ||
                      (rows?.length === 1 ? rows[0] : undefined),
                  );
                  setNote(
                    rows?.length
                      ? "找到 " + rows.length + " 台设备。"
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
                  pick(list.find((d) => rowKey(d) === e.target.value))
                }
              >
                <option value="">请选择</option>
                {list.map((d) => (
                  <option key={rowKey(d)} value={rowKey(d)}>
                    {d.model || d.protocol} · {d.ip} · {d.mac}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {adapterError && <p>{adapterError}</p>}
          {target && (
            <dl className="recovery-facts">
              {cameraColumns(target.details).map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd className={k === "序列号" ? "camera-serial" : undefined}>
                    {v || "未公布"}
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </section>
        <section>
          <h3>2 · 获取找回材料</h3>
          <div className="rel-toolbar">
            <button
              className="primary"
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
                    nic,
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
              忘记密码 · 获取重置二维码 / XML（实验性）
            </button>
            <button onClick={official}>
              {isDahua ? "打开大华官方指引" : "打开海康 400 重置页"}
            </button>
          </div>
          <p>
            本版可用组播和广播核对设备及回包字段。忘记管理员密码时，请由原厂
            SADP 或 ConfigTool 导出正式申请。
          </p>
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
          <p role="status">{busy ? "正在处理…" : note}</p>
        </section>
        <section>
          <h3>3 · 核对官方回执后回原厂设置新密码</h3>
          <p>
            在原厂工具给同一台设备设置新密码。这里可核对材料，实际提交请回到原厂窗口。
          </p>
          <div className="rel-toolbar">
            <label>
              验证方式
              <select
                value={method}
                onChange={(e) => {
                  setMethod(e.target.value);
                  setReceipt("");
                  setCode("");
                }}
              >
                <option value="code">输入安全码</option>
                <option value="xml">导入官方回执 .xml</option>
              </select>
            </label>
            {method === "code" ? (
              <label>
                安全码
                <input
                  autoComplete="off"
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                />
              </label>
            ) : (
              <label>
                回执文件
                <input
                  type="file"
                  accept=".xml"
                  key={key}
                  onChange={(e) => setReceipt(e.target.files?.[0]?.name || "")}
                />
              </label>
            )}
          </div>
          {(code.trim() || receipt) && (
            <p>材料已选好。请在原厂窗口核对设备后提交。</p>
          )}
        </section>
      </fieldset>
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
          <summary>已有管理员凭据：读取找回邮箱二维码（单播 ISAPI）</summary>
          <p>
            这项单独操作使用上方施工列表中勾选的海康设备和已有登录凭据，需要管理地址可达并已绑定找回邮箱。
          </p>
          <button
            disabled={
              busy ||
              !target ||
              isDahua ||
              device?.ip !== target.ip ||
              device?.mac?.toLowerCase() !== target.mac.toLowerCase()
            }
            onClick={() =>
              void run(async () => {
                if (device && target)
                  show(
                    await api.CameraRecoveryQR(
                      nic || target.index,
                      device,
                      login,
                    ),
                  );
              })
            }
          >
            通过管理接口读取并放大二维码
          </button>
        </details>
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
                  if (f) void run(() => addXML(f));
                }}
              />
            </label>
          </div>
          {files.map((f, i) => (
            <div key={f.ip + "|" + f.serial}>
              {f.ip} · <span className="camera-serial">{f.serial}</span>{" "}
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
                if (await api.SaveRecoveryRequests(files))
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
                  setNote("已收录。");
                })
              }
            >
              检查协议支持
            </button>
          </div>
        </details>
      </details>
      {qr && (
        <Dialog
          title="设备找回二维码"
          close={() => {
            setQR("");
            setManual("");
            setDialogNote("");
          }}
        >
          <div className="recovery-qr">
            <img alt="设备找回二维码" width={440} src={qr} />
          </div>
          <div className="rel-toolbar">
            <button
              className="primary"
              onClick={() =>
                void api
                  .SaveCameraRecoveryQR(qr.split(",")[1])
                  .then((p) => {
                    if (p) setDialogNote("已保存 PNG。");
                  })
                  .catch((e) => setDialogNote(String(e)))
              }
            >
              保存二维码 PNG
            </button>
            <button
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
            </button>
            <button onClick={official}>
              {isDahua ? "打开大华官方指引" : "打开海康 400 重置页"}
            </button>
          </div>
          <p role="status">{dialogNote}</p>
        </Dialog>
      )}
    </details>
  );
}
