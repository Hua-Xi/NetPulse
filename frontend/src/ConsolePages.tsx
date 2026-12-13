import {DiagnosisCards,type CaptureDiagnosis,type LinkNeighbor} from "./CaptureDiagnosis";
import {LogHelper} from "./SwitchChecks";
import { ConfigDialog } from "./SwitchPanels";
import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { capture, switchcli } from "../wailsjs/go/models";
import { SwitchManual } from "./SwitchManual";
import { useDecision } from "./Dialog";
import { presentedText } from "./sharePrivacy";

const filters = [
  ["all", "全部"],
  ["http,https", "HTTP / HTTPS"],
  ["dns", "DNS"],
  ["arp", "ARP"],
  ["dhcp", "DHCP"],
  ["icmp", "ICMP"],
  ["rtsp", "监控 RTSP"],
];
const issueNames: Record<string, string> = {
  rst: "连接重置",
  seq_overlap: "疑似重传或乱序",
  nxdomain: "域名不存在",
  servfail: "解析失败",
  arp_change: "ARP 地址变化",
  unreachable: "目标不可达",
};
export function captureBrief(r: capture.Report) {
  const counts = Object.entries(r.issues || {}).map(
    ([k, v]) => (issueNames[k] || k) + " " + v + " 包",
  );
  return [
    "● 本机网卡抓包 · " + r.packets.length + " 包",
    "● " + (counts.join("，") || "本次采样未识别到异常"),
    "● " + r.reason,
  ].join("\n");
}
type DiagnosedCapture = capture.Report & {diagnosis?:CaptureDiagnosis};
export function CapturePage() {
  const [adapters, setAdapters] = useState<{ index: number; name: string }[]>(
      [],
    ),
    [idx, index] = useState(0),
    [seconds, duration] = useState(5),
    [ip, address] = useState(""),
    [port, setPort] = useState(""),
    [protocols, choose] = useState(["all"]),
    [busy, working] = useState(false),
    [msg, info] = useState(""),
    [result, show] = useState<DiagnosedCapture>(),
    [available,setAvailable]=useState(false),
    [diagnostic,setDiagnostic]=useState(false),
    [page, paginate] = useState(0),
    [only, abnormal] = useState(false);
  const decide = useDecision();
  useEffect(() => {
    void api
      .FieldOptions()
      .then((o) => {
        setAdapters(o.adapters || []);
        setAvailable(!!o.npcap);
        index(o.adapters?.[0]?.index || 0);
        if (!o.npcap) info("未检测到 Npcap，请安装驱动并允许当前用户捕获。");
      })
      .catch((e) => info(String(e)));
    let live=true, timer=0;
    async function resume(){
      try{
        const rows=await api.UIActivity();
        if(!live)return;
        const active=(rows||[]).some(r=>r.kind==="capture");
        working(active);
        const report=await api.LastCapture();if(live&&Array.isArray(report?.packets))show(report);
      }catch{/* Core may still be starting. */}finally{if(live)timer=window.setTimeout(resume,750);}
    }
    void resume();
    return ()=>{live=false;clearTimeout(timer);};
  }, []);
  async function run(listen=false,continuous=false) {
    working(true);
    info("正在观察所选网卡…");
    show(undefined);
    setDiagnostic(false);
    paginate(0);
    try {
      const r = await api.PacketCapture(
        Object.assign(new capture.Config({
          interface: idx,
          seconds,
          filter: protocols.join(","),
          ip: ip.trim(),
          port: Number(port),
        }),{listen,continuous}),
      );
      show(r);
      setDiagnostic(!listen||!!(r as DiagnosedCapture).diagnosis);
      info(r.reason);
    } catch (e) {
      info(String(e));
    } finally {
      working(false);
    }
  }
  function toggle(k: string) {
    if (k === "all") {
      choose(["all"]);
      return;
    }
    const next = protocols.filter((x) => x !== "all" && x !== k);
    if (!protocols.includes(k)) next.push(k);
    choose(next.length ? next : ["all"]);
  }
  const storeNeighbor=async(n:LinkNeighbor)=>{
    try {
      const bridge=(window as unknown as {go:{main:{App:{SaveCaptureNeighbor(mac:string,port:string,protocol:string):Promise<void>}}}}).go.main.App;
      await bridge.SaveCaptureNeighbor(n.mac,n.port||"",n.protocol);
      info("已写入当前现场台账。");
    } catch(e) {info(String(e))}
  };
  const copy=(text:string)=>void navigator.clipboard.writeText(text).then(()=>info("已复制诊断信息。"),e=>info(String(e)));
  const rows = (result?.packets || []).filter((p) => !only || p.issue);
  return (
    <section className="panel rel">
      <p>
        选择正在排障的网卡。常规抓包按所选时长停止；单次最多保留 5000 包或 32 MiB。
      </p>
      <div className="onsite-fields">
        <button type="button" disabled={!idx||busy||!available} onClick={()=>void run(true)}>插线静听 · 15 秒</button>
        <button type="button" disabled={!idx||busy||!available} onClick={()=>void run(true,true)}>持续监听</button>
      </div>
      <p>静听无需发送探测报文，到达包数或容量上限时自动结束。</p>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void run();
        }}
      >
        <fieldset disabled={busy} className="onsite-fields">
          <label>
            本机网卡
            <select value={idx} onChange={(e) => index(+e.target.value)}>
              {adapters.map((a) => (
                <option key={a.index} value={a.index}>
                  {a.name} · {a.index}
                </option>
              ))}
            </select>
          </label>
          <label>
            秒数
            <input
              type="number"
              min="1"
              max="60"
              required
              value={seconds}
              onChange={(e) => duration(+e.target.value)}
            />
          </label>
          <label>
            单 IP 筛选
            <input
              value={ip}
              onChange={(e) => address(e.target.value)}
              placeholder="留空观察全部地址"
            />
          </label>
          <label>
            端口
            <input
              type="number"
              min="1"
              max="65535"
              value={port}
              onChange={(e) => setPort(e.target.value)}
              placeholder="可选"
            />
          </label>
          <div className="capture-filters">
            {filters.map(([k, v]) => (
              <label key={k}>
                <input
                  type="checkbox"
                  checked={protocols.includes(k)}
                  onChange={() => toggle(k)}
                />
                {v}{" "}
              </label>
            ))}
          </div>
          <button className="primary" disabled={!idx||!available}>
            开始采集
          </button>
        </fieldset>
      </form>
      {busy && (
        <button onClick={() => void api.StopFieldAudit("capture")}>
          停止并查看已采报文
        </button>
      )}
      <p role="status">{msg}</p>
      {result?.diagnosis&&<button type="button" onClick={()=>setDiagnostic(true)}>提炼病灶</button>}
      {result?.diagnosis&&(diagnostic||busy||result.reason!=="最近采集摘要")&&<DiagnosisCards
        report={result.diagnosis} masked={document.documentElement.dataset.shareMask==="on"} onCopy={copy}
        onLedger={n=>void storeNeighbor(n)}/>}
      {result && (
        <>
          <div className="onsite-fields">
            <button
              onClick={() =>
                void navigator.clipboard
                  .writeText(presentedText(captureBrief(result)))
                  .catch((e) => info(String(e)))
              }
            >
              复制微信群聊简报
            </button>
            <button
              onClick={async () => {
                if (
                  await decide(
                    "PCAPNG 保存原始报文，含真实地址及可能的业务内容。确定保存到本机？",
                  )
                )
                  try {
                    const p = await api.SaveCapture();
                    if (p) info("已保存 " + p);
                  } catch (e) {
                    info(String(e));
                  }
              }}
            >
              保存原始 PCAPNG
            </button>
            <label>
              <input
                type="checkbox"
                checked={only}
                onChange={(e) => {
                  abnormal(e.target.checked);
                  paginate(0);
                }}
              />
              仅看异常
            </label>
          </div>
          <p>
            {captureBrief(result).split("\n")[1]} · 共 {rows.length} 条
          </p>
          {rows.length > 0 && (
            <table>
              <thead>
                <tr>
                  {["时间", "来源 → 目的", "协议", "字节", "人话解读"].map(
                    (h) => (
                      <th key={h}>{h}</th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {rows.slice(page * 100, (page + 1) * 100).map((p, i) => (
                  <tr key={i}>
                    <td>{String(p.time).split("T").pop()?.slice(0, 12)}</td>
                    <td>
                      {p.source} {p.srcPort || ""} → {p.destination}{" "}
                      {p.dstPort || ""}
                    </td>
                    <td>{p.protocol}</td>
                    <td>{p.wire}</td>
                    <td className={p.issue ? "packet-issue" : ""}>
                      {p.explanation || "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {rows.length > 100 && (
            <footer>
              <button disabled={!page} onClick={() => paginate(page - 1)}>
                上一页
              </button>{" "}
              {page + 1} / {Math.ceil(rows.length / 100)}{" "}
              <button
                disabled={(page + 1) * 100 >= rows.length}
                onClick={() => paginate(page + 1)}
              >
                下一页
              </button>
            </footer>
          )}
        </>
      )}
    </section>
  );
}
const tasks = [
  ["interfaces", "接口摘要"],
  ["optics", "光模块 DDM"],
  ["mac", "MAC 表"],
  ["arp", "ARP 表"],
  ["logs", "系统日志"],
];
export function SwitchPage({ notify }: { notify: (s: string) => void }) {
  const [proto, protocol] = useState("ssh"),
    [addr, address] = useState(""),
    [user, name] = useState(""),
    [password, pass] = useState(""),
    [save, remember] = useState(false),
    [coms, ports] = useState<string[]>([]),
    [com, serial] = useState(""),
    [baud, speed] = useState(9600),
    [vendor, brand] = useState("cisco"),
    [port, intf] = useState(""),
    [online, connected] = useState(false),
    [busy, working] = useState(false),
    [msg, info] = useState(""),
    [log, output] = useState(""),
    [cmd, line] = useState(""),
    [hidden, secret] = useState(false),
    [backup, keep] = useState(false),
    [showBackup, showConfig] = useState(false),
    [pairs, result] = useState<switchcli.Pair[]>([]);
  const [identity, setIdentity] =
    useState<Awaited<ReturnType<typeof api.SwitchIdentify>>>();
  const identified = useRef(false);
  const decide = useDecision(),
    cursor = useRef(0),
    view = useRef<HTMLPreElement>(null),
    mounted = useRef(true);
  function refresh() {
    void api
      .SwitchPorts()
      .then((v) => {
        ports(v || []);
        serial(v?.[0] || "");
      })
      .catch((e) => info(String(e)));
  }
  useEffect(() => {
    mounted.current = true;
    refresh();
    return () => {
      mounted.current = false;
      void api.SwitchDisconnect().catch(() => notify("未能确认交换机会话已断开，请检查连接状态。"));
    };
  }, []);
  useEffect(() => {
    if (!online) return;
    let live = true,
      timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const r = await api.SwitchRead(cursor.current);
        if (!live) return;
        cursor.current = r.cursor;
        if (r.text) output((prev) => (prev + r.text).slice(-160000));
        if (r.closed) {
          info("对端已断开，可结束会话后重连");
          return;
        }
        timer = setTimeout(poll, 240);
      } catch (e) {
        if (live) info(String(e));
      }
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [online]);
  useEffect(() => {
    if (view.current) view.current.scrollTop = view.current.scrollHeight;
  }, [log]);
  async function action(f: () => Promise<void>) {
    working(true);
    info("");
    try {
      await f();
    } catch (e) {
      info(String(e));
    } finally {
      working(false);
    }
  }
  async function connect() {
    const c = new switchcli.Config({
      protocol: proto,
      address: proto === "serial" ? com : addr.trim(),
      user,
      baud,
      remember: save,
      fingerprint: "",
    });
    let r = await api.SwitchConnect(c, password);
    if (!mounted.current) return;
    if (r.fingerprint) {
      if (
        !(await decide(
          "首次连接 " +
            c.address +
            "。请通过设备控制台或管理员核对主机指纹，再确认信任：" +
            r.fingerprint,
        ))
      )
        return;
      if (!mounted.current) return;
      c.fingerprint = r.fingerprint;
      r = await api.SwitchConnect(c, password);
    }
    if (r.ready && mounted.current) {
      pass("");
      output("");
      result([]);
      cursor.current = 0;
      identified.current = false;
      setIdentity(undefined);
      connected(true);
    }
  }
  async function identify() {
    const result = await api.SwitchIdentify();
    if (!mounted.current) return;
    setIdentity(result);
    if (result.vendor) brand(result.vendor);
  }
  useEffect(() => {
    if (
      !online ||
      identified.current ||
      !/[>#]\s*$/.test(log) ||
      /(?:bootrom|bootware|rommon|loader)[^\n]*[>#]\s*$/i.test(log)
    )
      return;
    identified.current = true;
    void action(identify);
  }, [online, log]);
  async function send() {
    const risk = await api.SwitchApproval(cmd);
    if (
      risk &&
      !(await decide(
        hidden
          ? "向当前设备发送隐藏输入？"
          : "确认向当前设备下发：" + cmd + "？此命令可能改变设备状态。",
      ))
    )
      return;
    if (risk && backup && !hidden) {
      const p = await api.SwitchBackup(vendor);
      if (!p) return;
    }
    await api.SwitchSend(cmd, risk);
    line("");
  }
  async function inspect(task: string) {
    const tdr = task === "tdr";
    if (
      tdr &&
      !(await decide(
        "在 " + port + " 启动线缆测距，可能短暂中断这个铜口的业务。继续？",
      ))
    )
      return;
    if (tdr && backup && !(await api.SwitchBackup(vendor))) return;
    const v = await api.SwitchInspect(vendor, task, port, tdr);
    result(v || []);
  }
  return (
    <section className="panel rel switch-workspace">
      <div className="terminal-panel">
        {!online&&<button onClick={()=>showConfig(true)}>查看配置备份与对比</button>}
        <LogHelper lines={log.split(/\r?\n/).filter(Boolean)}/>
        {showBackup&&<ConfigDialog vendor={vendor} online={online} close={()=>showConfig(false)}/>}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void action(connect);
          }}
        >
          <fieldset disabled={busy || online} className="onsite-fields">
            <label>
              连接方式
              <select value={proto} onChange={(e) => protocol(e.target.value)}>
                <option value="ssh">SSH</option>
                <option value="telnet">Telnet</option>
                <option value="serial">COM 串口</option>
              </select>
            </label>
            {proto === "serial" ? (
              <>
                <label>
                  串口
                  <select value={com} onChange={(e) => serial(e.target.value)}>
                    {coms.map((n) => (
                      <option key={n}>{n}</option>
                    ))}
                  </select>
                </label>
                <button type="button" onClick={refresh}>
                  重新枚举
                </button>
                <label>
                  波特率
                  <select value={baud} onChange={(e) => speed(+e.target.value)}>
                    <option>9600</option>
                    <option>115200</option>
                  </select>
                </label>
                {!coms.length && (
                  <small>未发现串口，请接入 Console 转接线。</small>
                )}
              </>
            ) : (
              <label>
                主机与端口
                <input
                  required
                  placeholder={
                    proto === "ssh" ? "192.168.1.1:22" : "192.168.1.1:23"
                  }
                  value={addr}
                  onChange={(e) => address(e.target.value)}
                />
              </label>
            )}
            {proto === "ssh" && (
              <>
                <label>
                  用户名
                  <input
                    required
                    value={user}
                    onChange={(e) => name(e.target.value)}
                  />
                </label>
                <label>
                  密码
                  <input
                    type="password"
                    autoComplete="off"
                    value={password}
                    placeholder="可使用已保存凭据"
                    onChange={(e) => pass(e.target.value)}
                  />
                </label>
                <label>
                  <input
                    type="checkbox"
                    checked={save}
                    onChange={(e) => remember(e.target.checked)}
                  />
                  验证成功后加密保存
                </label>
              </>
            )}
            {proto === "telnet" && (
              <p>Telnet 以明文传输登录信息，仅在可信管理网使用。</p>
            )}
            <button className="primary" disabled={proto === "serial" && !com}>
              连接
            </button>
          </fieldset>
        </form>
        {online && (
          <>
            <button
              onClick={() =>
                void action(async () => {
                  await api.SwitchDisconnect();
                  setIdentity(undefined);
                  connected(false);
                  output("");
                  line("");
                  result([]);
                })
              }
            >
              断开连接
            </button>
            <label>
              厂商系统
              <select
                value={vendor}
                disabled={busy}
                onChange={(e) => brand(e.target.value)}
              >
                {[
                  ["huawei", "华为 VRP"],
                  ["h3c", "H3C Comware"],
                  ["ruijie", "锐捷 RGOS"],
                  ["cisco", "Cisco IOS"],
                  ["tplink", "TP-Link 商用"],
                  ["zte", "中兴 ZXR10"],
                ].map(([v, t]) => (
                  <option key={v} value={v}>
                    {t}
                  </option>
                ))}
              </select>
            </label>
            <fieldset
              disabled={busy || ["tplink", "zte"].includes(vendor)}
              className="onsite-fields"
            >
              {tasks.map(([k, t]) => (
                <button key={k} onClick={() => void action(() => inspect(k))}>
                  {t}
                </button>
              ))}
              <button
                onClick={()=>showConfig(true)}
              >
                备份运行配置与对比
              </button>
            </fieldset>
            <pre ref={view} className="switch-console" aria-label="设备回显">
              {log || "等待设备提示符…"}
            </pre>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void action(send);
              }}
            >
              <label>
                单行命令或登录应答
                <input
                  type={hidden ? "password" : "text"}
                  autoComplete="off"
                  required
                  value={cmd}
                  onChange={(e) => line(e.target.value)}
                />
              </label>{" "}
              <button disabled={busy || !cmd}>发送</button>{" "}
              <label>
                <input
                  type="checkbox"
                  checked={hidden}
                  onChange={(e) => secret(e.target.checked)}
                />
                隐藏输入
              </label>{" "}
              <label>
                <input
                  type="checkbox"
                  checked={backup}
                  onChange={(e) => keep(e.target.checked)}
                />
                需确认的操作前备份配置
              </label>
            </form>
            <fieldset disabled={busy} className="onsite-fields">
              <label>
                测距铜口
                <input
                  placeholder="GigabitEthernet1/0/1"
                  value={port}
                  onChange={(e) => intf(e.target.value)}
                />
              </label>
              <button
                disabled={!port}
                onClick={() => void action(() => inspect("tdr"))}
              >
                启动 TDR 测距
              </button>
              {["cisco", "ruijie"].includes(vendor) && (
                <button
                  disabled={!port}
                  onClick={() => void action(() => inspect("tdr-result"))}
                >
                  读取测距结果
                </button>
              )}
              <button
                onClick={() =>
                  void action(async () => {
                    const v = await api.SwitchPairs(log);
                    result(v || []);
                    if (!v?.length) info("当前回显中尚无可识别的线对结果");
                  })
                }
              >
                解析终端回显
              </button>
            </fieldset>
            {pairs.map((p) => (
              <p key={p.pair}>
                线对 {p.pair} · {p.state}
                {p.meters != null ? " · " + p.meters + " 米" : ""}
              </p>
            ))}
          </>
        )}
        <p role="status">{msg}</p>
      </div>
      <div className="switch-reference">{online&&<fieldset className="panel onsite-fields" disabled={busy}><h3>端口供电</h3><label>单个物理口<input placeholder="GigabitEthernet1/0/1" value={port} onChange={e=>intf(e.target.value)}/></label>
      <button onClick={()=>void action(()=>inspect("poe-status"))}>看 PoE 供电状态</button>
      <button disabled={!port.trim()} onClick={()=>void action(async()=>{if(!await decide("给 "+port+" 断电再上电？这台设备会重启，期间会中断录像或无线服务。"))return;if(backup&&!(await api.SwitchBackup(vendor)))return;info(await api.SwitchPoECycle(vendor,port,true))})}>PoE 断电重启</button></fieldset>}
      <SwitchManual
        identity={identity}
        online={online && !busy}
        identify={() => void action(identify)}
        backup={(v) =>
          void action(async () => {
            const path = await api.SwitchBackup(v);
            if (path) info("已加密保存交换机配置");
          })
        }
      /></div>
    </section>
  );
}
