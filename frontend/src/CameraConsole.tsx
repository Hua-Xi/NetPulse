import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import {main as desktop,cameradesk, cctvprov, discovery } from "../wailsjs/go/models";
import { useDecision } from "./Dialog";
import {CameraAssist, CloneFields, defaultEncoder, EncoderFields, noteCameraEndpoint} from "./CameraCare";
import { forgetCamera, lastBatchCameras, readBatch } from "./DeviceSelection";
import { CameraWall } from "./CameraWall";
import { CameraRecovery } from "./CameraRecovery";
import { VendorRecoveryDesk } from "./VendorRecoveryDesk";
import "./v050.css";

export type Device = cctvprov.Device;
export type Login = cameradesk.Login;
type Change = cctvprov.Change;
export const cameraVendors = [
  ["onvif", "标准 ONVIF"],
  ["hikvision", "海康 ISAPI"],
  ["dahua", "大华 CGI"],
];
const initialChange = () =>
  new cctvprov.Change({
    hostname: "",
    startIP: "",
    mask: "",
    gateway: "",
    dns: "",
    name: "",
    csv: "",
    ntp: "",
    timeOSD: null,
    rotatePassword: false,
  });
const advice: Record<string, string> = {
  network:
    "按下方列表的顺序，从起始 IP 逐个分配。执行前会再查一次这个现场的 IPAM。",
  labels: "可统一填写点位名，也可导入每台一个名称的 CSV。时间水印可单独开关。",
  dhcp:"通过已登录的 ONVIF 网口改为自动获取地址。改完要重新发现；跨网段时可先使用临时辅助 IP。",
  reboot:"重启会暂时中断监看和录像。请勾选点位，核对清单后再确认。",
  password: "请填入已有管理员账号和原密码。新密码只在确认后下发。",
  ntp: "填写现场可用的 NTP 服务器 IPv4 地址。",
};

export function CameraConsole({ wall = false }: { wall?: boolean }) {
  const [oldIP,pickOld]=useState(""),[copyIP,setCopyIP]=useState(false),[link,setLink]=useState<desktop.CameraLink>();
  const [devices, setDevices] = useState<Device[]>(() => readBatch("camera").map(d => new cctvprov.Device(d)));
  const [excluded,setExcluded] = useState(new Set<string>());
  const chosen = devices.filter(d => !excluded.has(d.ip));
  const [adapters,setAdapters]=useState<discovery.Adapter[]>([]);
  const [qrNIC,setQrNIC]=useState(0);
  const [adapterError,setAdapterError]=useState("");
  useEffect(()=>{
    let active=true;
    api.FieldOptions().then(v=>{if(active){setAdapters(v.adapters||[]);if(v.adapters?.length===1)setQrNIC(v.adapters[0].index)}})
      .catch(()=>{if(active)setAdapterError("读取网卡失败，请检查网线后重新打开本页。")});
    return ()=>{active=false};
  },[]);
  const [ip, setIP] = useState(""),
    [name, setName] = useState(""),
    [vendor, setVendor] = useState("onvif");
  const [port, setPort] = useState(""),
    [sub, setSub] = useState(""),
    [main, setMain] = useState("");
  const [user, setUser] = useState(""),
    [password, setPassword] = useState(""),
    [next, setNext] = useState("");
  const [remember, setRemember] = useState(false),
    [operation, setOperation] = useState("labels");
  const [change, setChange] = useState<Change>(initialChange);
  const [preview, setPreview] =
    useState<Awaited<ReturnType<typeof api.PreviewCameraBatch>>>();
  const [results, setResults] = useState<cctvprov.Result[]>([]),
    [msg, setMsg] = useState(""),
    [busy, setBusy] = useState(false);
  const [receipts, setReceipts] =
    useState<Awaited<ReturnType<typeof api.CameraReceipts>>>();
  const decide = useDecision();
  const login = new cameradesk.Login({
    user,
    password,
    newPassword: next,
    remember,
  });
  useEffect(() => {
    setPreview(undefined);
    setResults([]);
  }, [devices, excluded, change,oldIP,copyIP,link]);
  useEffect(
    () => () => {
      void api.StopFieldAudit("camera-config");
      void api.StopFieldAudit("camera-preview");
    },
    [],
  );
  function field<K extends keyof Change>(k: K, value: Change[K]) {
    setChange((v) => new cctvprov.Change({ ...v, [k]: value }));
  }
  function add(rows: Device[]) {
    rows.forEach(noteCameraEndpoint);
    setDevices((list) => {
      const known = new Set(list.map((d) => d.ip));
      const additions = rows.filter((d) => {
        if (known.has(d.ip)) return false;
        known.add(d.ip);
        return true;
      });
      return [...list, ...additions].slice(0, 128);
    });
  }
  async function action(job: () => Promise<void>) {
    setBusy(true);
    setMsg("");
    try {
      await job();
    } catch (e) {
      setMsg(String(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="camera-console">
      <fieldset disabled={busy}>
        <label>
          设备 IP
          <input
            value={ip}
            onChange={(e) => setIP(e.target.value)}
            placeholder="192.168.10.101"
          />
        </label>
        <label>
          点位名
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如 南门"
          />
        </label>
        <label>
          管理接口
          <select value={vendor} onChange={(e) => setVendor(e.target.value)}>
            {cameraVendors.map(([k, t]) => (
              <option value={k} key={k}>
                {t}
              </option>
            ))}
          </select>
        </label>
        <details>
          <summary>管理地址与码流地址</summary>
          <label>
            HTTP 或 HTTPS 管理地址
            <input
              value={port}
              onChange={(e) => setPort(e.target.value)}
              placeholder="留空使用设备 IP 的 HTTP 端口"
            />
          </label>
          <label>
            子码流 RTSP 地址
            <input value={sub} onChange={(e) => setSub(e.target.value)} />
          </label>
          <label>
            主码流 RTSP 地址
            <input value={main} onChange={(e) => setMain(e.target.value)} />
          </label>
        </details>
        <div className="rel-toolbar camera-list-actions">
          <button
            onClick={() => {
              const addr = ip.trim();
              if (
                !/^(\d{1,3}\.){3}\d{1,3}$/.test(addr) ||
                addr.split(".").some((s) => +s > 255)
              ) {
                setMsg("请填一台摄像头的 IPv4 地址");
                return;
              }
              if (devices.some((d) => d.ip === addr)) {
                setMsg("列表里已有这个 IP");
                return;
              }
              if (devices.length >= 128) {
                setMsg("每批最多 128 台");
                return;
              }
              add([
                new cctvprov.Device({
                  ip: addr,
                  name: name.trim(),
                  vendor,
                  baseURL: port.trim(),
                  subRTSP: sub.trim(),
                  mainRTSP: main.trim(),
                }),
              ]);
              setIP("");
              setName("");
              setPort("");
              setSub("");
              setMain("");
              setMsg("");
            }}
          >
            加入列表
          </button>
          <button
            onClick={() =>
              void action(async () => {
                const last = await api.DiscoveryLast();
                const rows = lastBatchCameras(last?.devices || []);
                if (!rows.length) {
                  setMsg("没有可带入的摄像头。请检查发现结果，并核对是否存在 IP 冲突。");
                  return;
                }
                add(rows.map(d => new cctvprov.Device(d)));
              })
            }
          >
            带入上次发现的摄像头
          </button>
        </div>
        {devices.length > 0 && (
          <>{devices.some(d => d.vendor === "onvif") && <p className="subtle">TDP、宇视和雄迈发现用于识别设备。批量配置和软重启需要该型号启用相应 ONVIF 服务、管理端口和账号权限。可在下方核对管理地址。</p>}
          <div className="rel-toolbar" hidden={wall}><button onClick={()=>setExcluded(new Set())}>全选</button><button onClick={()=>setExcluded(new Set(chosen.map(d=>d.ip)))}>反选</button><span>本次下发 {chosen.length} / {devices.length} 台</span></div><ol className="camera-roster">
            {devices.map((d) => (
              <li key={d.ip}>
                {!wall && <input type="checkbox" aria-label={"本次下发 " + d.ip} checked={!excluded.has(d.ip)} onChange={()=>setExcluded(prev=>{const next=new Set(prev);if(!next.delete(d.ip))next.add(d.ip);return next})}/>} 
                <span>
                  {d.name || "未命名"} · {d.ip}
                </span>
                <small>
                  {cameraVendors.find((v) => v[0] === d.vendor)?.[1]}
                </small>
                {!wall && <label>管理地址 <input
                  aria-label={"管理地址 " + d.ip} placeholder={"http://" + d.ip}
                  value={d.baseURL || ""} onChange={e => { const address = e.currentTarget.value.trim(); setDevices(list => list.map(item => item.ip === d.ip
                    ? new cctvprov.Device({...item,baseURL:address}) : item)); }}
                /></label>}
                <button
                  aria-label={"移除 " + d.ip}
                  onClick={() => {
                    forgetCamera(d.ip);
                    setDevices(devices.filter(row => row.ip !== d.ip));
                    setExcluded(prev => { const next = new Set(prev); next.delete(d.ip); return next; });
                  }}
                >
                  移除
                </button>
              </li>
            ))}
          </ol></>
        )}
        <div className="onsite-fields">
          <label>
            管理员账号
            <input
              autoComplete="off"
              value={user}
              onChange={(e) => setUser(e.target.value)}
              placeholder="留空使用本机已存凭据"
            />
          </label>
          <label>
            原密码
            <input
              type="password"
              autoComplete="off"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          {!wall && (
            <label>
              <input
                type="checkbox"
                checked={remember}
                onChange={(e) => setRemember(e.target.checked)}
              />
              配置成功后在本机加密记住
            </label>
          )}
        </div>
      </fieldset>
      {wall ? (
        <CameraWall devices={devices} login={login} />
      ) : (
        <>
          <fieldset disabled={busy}>
            <label>
              这次改什么
              <select
                value={operation}
                onChange={(e) => {
                  const op = e.target.value;
                  setOperation(op);
                  setNext("");
                  setChange(
                    new cctvprov.Change({
                      ...initialChange(),
                      useDHCP:op==="dhcp",reboot: op === "reboot",rotatePassword: op === "password",encoder:op==="encoder"?defaultEncoder():undefined,
                    }),
                  );
                }}
              >
                <option value="labels">点位名和时间水印</option>
                <option value="network">网络地址（固定 IP）</option><option value="dhcp">自动获取地址（DHCP）</option>
                <option value="password">登录密码</option><option value="reboot">软重启所选设备</option>
                <option value="ntp">NTP 校时</option><option value="encoder">视频编码与码率</option><option value="clone">旧机配置复刻</option>
              </select>
            </label>
            {advice[operation]&&<p>{advice[operation]}</p>}
            {(operation==="network"||operation==="dhcp")&&<label>改参方式
              <select value={change.dahuaNIC||0} onChange={e=>field("dahuaNIC",Number(e.target.value))}>
                <option value={0}>标准 ONVIF</option>
                {adapters.map(n=><option key={n.index} value={n.index}>大华 · {n.name}（DHIP 发现，CGI 写入）</option>)}
              </select>{adapterError}
            </label>}
            {operation==="encoder"&&<EncoderFields value={change.encoder||defaultEncoder()} change={v=>field("encoder",v)}/>}
            {operation==="clone"?<CloneFields dev={chosen.length===1?chosen[0]:undefined} login={login} old={oldIP} pick={pickOld} copyIP={copyIP} network={setCopyIP} revision={0}/>:<CameraAssist dev={chosen.length===1?chosen[0]:undefined} value={link} set={setLink}/>}
            {operation === "labels" && (
              <>
                <label>
                  设备主机名
                  <input
                    value={change.hostname || ""}
                    onChange={(e) => field("hostname", e.target.value)}
                    placeholder="可选，字母/数字/短横线"
                  />
                </label>
                <label>
                  统一点位名
                  <input
                    value={change.name}
                    onChange={(e) => field("name", e.target.value)}
                  />
                </label>
                <label>
                  点位表（IP 或 MAC,点位名）
                  <textarea
                    rows={3}
                    value={change.csv}
                    onChange={(e) => field("csv", e.target.value)}
                    placeholder="192.168.10.101,南门"
                  />
                </label>
                <label>
                  导入 CSV
                  <input
                    type="file"
                    accept=".csv,text/csv"
                    onChange={(e) => {
                      const file = e.target.files?.[0];
                      if (file) {
                        if (file.size > 131072) {
                          setMsg("CSV 上限为 128 KiB");
                          return;
                        }
                        void file
                          .text()
                          .then((s) => field("csv", s))
                          .catch(() => setMsg("读取 CSV 失败"));
                      }
                    }}
                  />
                </label>
                <label>
                  时间水印
                  <select
                    value={
                      change.timeOSD == null ? "keep" : String(change.timeOSD)
                    }
                    onChange={(e) => {
                      const v = e.target.value;
                      setChange(
                        new cctvprov.Change({
                          ...change,
                          timeOSD: v === "keep" ? null : v === "true",
                        }),
                      );
                    }}
                  >
                    <option value="keep">保持原样</option>
                    <option value="true">开启</option>
                    <option value="false">关闭</option>
                  </select>
                </label>
              </>
            )}
            {operation === "network" && (
              <div className="onsite-fields">
                {(
                  [
                    ["startIP", "起始 IP"],
                    ["mask", "掩码"],
                    ["gateway", "网关"],
                    ["dns", "DNS"],
                  ] as const
                ).map(([k, title]) => (
                  <label key={k}>
                    {title}
                    <input
                      value={change[k]}
                      onChange={(e) => field(k, e.target.value)}
                    />
                  </label>
                ))}
              </div>
            )}
            {operation === "ntp" && (
              <label>
                NTP 服务器
                <input
                  value={change.ntp}
                  onChange={(e) => field("ntp", e.target.value)}
                />
              </label>
            )}
            {operation === "password" && (
              <label>
                新密码
                <input
                  type="password"
                  autoComplete="new-password"
                  value={next}
                  onChange={(e) => {
                    setNext(e.target.value);
                    setPreview(undefined);
                  }}
                />
              </label>
            )}
            <button
              className="primary"
              disabled={!chosen.length || (operation === "password" && !next)}
              onClick={() =>
                void action(async () => {
                  setPreview(undefined);
                  setResults([]);
                  if(operation==="clone"){if(chosen.length!==1||!oldIP)throw Error("请选择一台旧机和一台替换机");setPreview(await api.PreviewCameraReplacement(oldIP,chosen[0],login,copyIP))}
                  else if(link && chosen.length===1){if(await decide("预览前会临时给所选有线网口增加一个 IP。读取配置后立即撤销，继续？"))setPreview(await api.PreviewCameraWithLink(chosen[0],change,login,new desktop.CameraLink({...link,confirmed:true})))}
                  else setPreview(await api.PreviewCameraBatch(chosen, change,login));
                })
              }
            >
              预览本批变更
            </button>
          </fieldset>
          {preview && (
            <section>
              <h3>确认要改的点位</h3>
              <div className="rel-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>设备</th>
                      <th>改动</th>
                      <th>目前</th>
                      <th>准备改为</th>
                    </tr>
                  </thead>
                  <tbody>
                    {preview.rows.flatMap((r) =>
                      r.changes.map((v) => (
                        <tr key={r.ip + v.field} className={v.field==="视频编码"?"audit-warn":""}>
                          <td>{r.ip}</td>
                          <td>{v.field}</td>
                          <td>{v.known ? v.before : "未读取"}</td>
                          <td>{v.after}</td>
                        </tr>
                      )),
                    )}
                  </tbody>
                </table>
              </div>
              <button
                className="primary"
                disabled={busy}
                onClick={() =>
                  void action(async () => {
                    if (
                      !(await decide(
                        (operation==="reboot" ? "确认重启下列设备？录像和实时画面将中断，共 " : "确认按上表修改这 ") +
                          preview.rows.length +
                          " 台设备？改 IP 或编码可能短暂中断监看。"+(link&&chosen.length===1&&operation!=="clone"?" 本次会临时挂辅助 IP，结束自动撤销。":""),
                      ))
                    )
                      return;
                    const approvedLogin=new cameradesk.Login({...login,confirmReboot:operation==="reboot"});
                    const ticket = preview.ticket;
                    setPreview(undefined);
                    try {
                      setResults(link&&chosen.length===1&&operation!=="clone"?await api.ApplyCameraWithLink(ticket,approvedLogin,new desktop.CameraLink({...link,confirmed:true})):await api.ApplyCameraBatch(ticket, approvedLogin));
                    } finally {
                      setPassword("");
                      setNext("");
                    }
                  })
                }
              >
                确认并下发
              </button>
            </section>
          )}
          {busy && (
            <button onClick={() => void api.StopFieldAudit("camera-config")}>
              停止后续下发
            </button>
          )}
          {results.length > 0 && (
            <ul>
              {results.map((r) => (
                <li key={r.ip}>
                  {r.ip} · {r.ok ? "成功" : "未完成"} · {r.message}
                </li>
              ))}
            </ul>
          )}
          <button style={{marginBlock:"10px"}}
            onClick={() =>
              void action(async () =>
                setReceipts((await api.CameraReceipts()) || []),
              )
            }
          >
            查看最近下发记录
          </button>
          {receipts &&
            (receipts.length ? (
              <ul>
                {receipts.map((r, i) => (
                  <li key={i}>
                    {r.at} · {r.result.ip} · {r.result.message}
                  </li>
                ))}
              </ul>
            ) : (
              <p>这个现场还没有下发记录。</p>
            ))}
          <CameraRecovery key={chosen.length===1?chosen[0].ip+"|"+chosen[0].mac:"none"} device={chosen.length===1?chosen[0]:undefined} login={login}
            adapters={adapters} nic={qrNIC} chooseNIC={setQrNIC} adapterError={adapterError}/>
          <VendorRecoveryDesk/>
        </>
      )}
      {msg && <p role="status">{msg}</p>}
    </div>
  );
}
