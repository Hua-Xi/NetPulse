import { AskAIButton } from "./aiHandoff";
import { CameraCredentialFields } from "./CameraCredentialFields";
import { cctvprov } from "../wailsjs/go/models";
import type { RecoveryOrigin } from "./CameraRecovery";
import { LanBench } from "./LanBench";
import { RouteLoad } from "./RouteLoad";
import {SessionBench} from "./SessionBench";
import {BroadbandPanel} from "./InternetChecks";
import { CameraPlanning, CameraEvidencePanel } from "./CameraPlanning";
import { useState, useEffect, useRef } from "react";
import * as api from "../wailsjs/go/main/App";
import { presentedText } from "./sharePrivacy";
import { usePageEvidence } from "./evidence";
import type { ReactNode } from "react";
import { LoginAlerts,NVRPanel } from "./CameraCare";
import { CameraConsole } from "./CameraConsole";
type Mode = "perf" | "traffic" | "cctv";
type Command = (s: string) => void;
function useRun<T>(kind: Mode) {
  const [data, setData] = useState<T>(),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const live = useRef(true),
    running = useRef(false);
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
      if (running.current) void api.StopFieldAudit(kind);
    };
  }, [kind]);
  async function run(fn: () => Promise<T>) {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setData(undefined);
    setError("");
    try {
      const result = await fn();
      if (live.current) setData(result);
    } catch (e) {
      if (live.current) setError(String(e));
    } finally {
      running.current = false;
      if (live.current) setBusy(false);
    }
  }
  usePageEvidence(kind, data);
  return { data, setData, busy, error, setError, run };
}
function Copy({ brief }: { brief: string }) {
  const [msg, set] = useState("");
  return (
    <div>
      <button
        onClick={() =>
          void navigator.clipboard
            .writeText(presentedText(brief))
            .then(() => set("已复制"))
            .catch(() => set("复制失败"))
        }
      >
        复制微信群聊简报
      </button>{" "}
      <span role="status">{msg}</span>
    </div>
  );
}
function Table({ head, rows }: { head: string[]; rows: ReactNode[][] }) {
  return rows.length ? (
    <div className="audit-scroll">
      <table>
        <thead>
          <tr>
            {head.map((h) => (
              <th key={h}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {row.map((v, j) => (
                <td key={j}>{v}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  ) : (
    <p>本次采样无记录</p>
  );
}
function Duration({
  n,
  set,
  max,
}: {
  n: number;
  set: (n: number) => void;
  max: number;
}) {
  return (
    <label>
      采样秒数
      <input
        required
        type="number"
        min={1}
        max={max}
        value={n}
        onChange={(e) => set(+e.target.value)}
      />
    </label>
  );
}
function Stop({ kind }: { kind: string }) {
  return (
    <button type="button" onClick={() => void api.StopFieldAudit(kind)}>
      停止采样
    </button>
  );
}
type Speed = Awaited<ReturnType<typeof api.RunPerf>>;
function PerfPage({ command }: { command: Command }) {
  const [server, role] = useState(false),
    [addr, address] = useState(":19520"),
    [peer, target] = useState(""),
    [token, key] = useState(""),
    [dir, direction] = useState("both"),
    [udp, protocol] = useState(false),
    [n, duration] = useState(3);
  const [ticket, issued] =
      useState<Awaited<ReturnType<typeof api.StartPerfServer>>>(),
    [opening, openingSet] = useState(false);
  const job = useRun<Speed>("perf");
  const { setData, setError } = job;
  useEffect(() => {
    command(
      server
        ? "netpulse-cli perf serve -listen " + addr
        : "netpulse-cli perf test -target " +
            (peer || "<对端:端口>") +
            " -seconds " +
            n +
            " -direction " +
            dir +
            (udp ? " -udp" : ""),
    );
  }, [command, server, addr, peer, n, dir, udp]);
  const serverLive = useRef(false),
    mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      if (serverLive.current) void api.StopFieldAudit("perf-server");
    };
  }, []);
  useEffect(() => {
    if (!ticket) return;
    let active = true;
    const timer = setInterval(() => {
      void api
        .PerfStatus()
        .then((s) => {
          if (active && !s.active) {
            serverLive.current = false;
            issued(undefined);
            setData(s.report);
            setError(s.message);
          }
        })
        .catch(() => {
          if (active) setError("无法读取监听状态");
        });
    }, 400);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [ticket, setData, setError]);
  async function listen() {
    openingSet(true);
    serverLive.current = true;
    setData(undefined);
    setError("");
    try {
      const t = await api.StartPerfServer(addr);
      if (mounted.current) issued(t);
      else void api.StopFieldAudit("perf-server");
    } catch (e) {
      serverLive.current = false;
      if (mounted.current) setError(String(e));
    } finally {
      if (mounted.current) openingSet(false);
    }
  }
  const d = job.data,
    rows = d
      ? (
          [
            ["上行", d.up],
            ["下行", d.down],
          ] as const
        ).flatMap(([k, v]) =>
          v
            ? [
                [
                  k,
                  v.mbps,
                  v.bytes,
                  v.seconds,
                  ...(d.protocol === "UDP"
                    ? [
                        v.sent,
                        v.received,
                        v.lossPercent + "%",
                        v.jitterMs,
                        v.reordered,
                      ]
                    : []),
                ],
              ]
            : [],
        )
      : [];
  return (
    <>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (server) void listen();
          else
            void job.run(() =>
              api.RunPerf(
                { target: peer, seconds: n, udp, direction: dir },
                token,
              ),
            );
        }}
      >
        <fieldset disabled={job.busy || !!ticket || opening}>
          <label>
            本机角色
            <select
              value={server ? "server" : "client"}
              onChange={(e) => role(e.target.value === "server")}
            >
              <option value="client">连接对端</option>
              <option value="server">等待对端连接</option>
            </select>
          </label>
          {server ? (
            <label>
              监听地址
              <input
                value={addr}
                required
                onChange={(e) => address(e.target.value)}
              />
            </label>
          ) : (
            <>
              <label>
                对端地址
                <input
                  placeholder="192.168.1.20:19520"
                  value={peer}
                  required
                  onChange={(e) => target(e.target.value)}
                />
              </label>
              <label>
                一次性口令
                <input
                  type="password"
                  autoComplete="off"
                  required
                  value={token}
                  onChange={(e) => key(e.target.value)}
                />
              </label>
              <label>
                协议
                <select
                  value={udp ? "UDP" : "TCP"}
                  onChange={(e) => protocol(e.target.value === "UDP")}
                >
                  <option>TCP</option>
                  <option>UDP</option>
                </select>
              </label>
              <label>
                方向
                <select value={dir} onChange={(e) => direction(e.target.value)}>
                  <option value="both">双向</option>
                  <option value="up">上行</option>
                  <option value="down">下行</option>
                </select>
              </label>
              <Duration n={n} set={duration} max={30} />
            </>
          )}
          <button className="primary">
            {server ? "开启一次性监听" : "开始测速"}
          </button>
        </fieldset>
      </form>
      {ticket && (
        <p>
          正在监听 {ticket.listen} · 五分钟内接受一次测速{" "}
          <button
            onClick={() =>
              void navigator.clipboard
                .writeText(ticket.token)
                .catch(() => setError("口令复制失败"))
            }
          >
            复制一次性口令
          </button>{" "}
          <Stop kind="perf-server" />
        </p>
      )}
      {job.busy && <Stop kind="perf" />}
      {job.error && <p role="alert">{job.error}</p>}
      {d && (
        <>
          <h3>{d.protocol} 双端实收结果</h3>
          <Table
            head={[
              "方向（相对客户端）",
              "Mbps",
              "实收字节",
              "秒",
              ...(d.protocol === "UDP"
                ? ["发包", "实收", "丢包", "单向抖动 ms", "乱序"]
                : []),
            ]}
            rows={rows}
          />
          <Copy
            brief={[
              "● 双端 " + d.protocol + " 测速",
              ...rows.map(
                (r) =>
                  r[0] +
                  " " +
                  r[1] +
                  " Mbps · " +
                  r[3] +
                  " 秒" +
                  (d.protocol === "UDP"
                    ? " · 丢包 " + r[6] + " · 抖动 " + r[7] + " ms"
                    : ""),
              ),
            ].join("\n")}
          />
        </>
      )}
    </>
  );
}
function TrafficPage({ command,masked }: { command: Command; masked:boolean }) {
  const job = useRun<Awaited<ReturnType<typeof api.ReadTraffic>>>("traffic"),
    [n, duration] = useState(3),
    [idx, choose] = useState(0),
    [opts, set] = useState<Awaited<ReturnType<typeof api.FieldOptions>>>();
  useEffect(() => {
    void api
      .FieldOptions()
      .then(set)
      .catch(() => {});
  }, []);
  useEffect(
    () => command("netpulse-cli traffic -seconds " + n + " -interface " + idx),
    [command, n, idx],
  );
  const d = job.data;
  return (
    <>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void job.run(() => api.ReadTraffic(n, idx));
        }}
      >
        <fieldset disabled={job.busy}>
          <Duration n={n} set={duration} max={10} />
          <label>
            局域网采样网卡
            <select value={idx} onChange={(e) => choose(+e.target.value)}>
              <option value={0}>自动选择活跃网卡</option>
              {opts?.adapters?.map((a) => (
                <option value={a.index} key={a.index}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          <button className="primary">采集流量</button>
        </fieldset>
      </form>
      {job.busy && <Stop kind="traffic" />}
      {job.error && <p role="alert">{job.error}</p>}
      {d && (
        <>
          <h3>网卡吞吐 · {d.seconds} 秒</h3>
          <Table
            head={["接口", "接收 Mbps", "发送 Mbps", "接收 PPS", "发送 PPS"]}
            rows={(d.interfaces || []).map((x) => [
              x.name,
              x.rxMbps,
              x.txMbps,
              x.rxPps,
              x.txPps,
            ])}
          />
          <h3>进程连接 Top 10</h3>
          <Table
            head={[
              "进程",
              "PID",
              "已建立 TCP",
              "UDP 本地端点",
              "TCP 远端 IP 数",
              "本机端口",
            ]}
            rows={(d.processes || []).map((x,i) => [
              masked?"进程 #"+(i+1):x.name,
              x.pid,
              x.tcp,
              x.udp,
              x.peers,
              x.ports.join(" · "),
            ])}
          />
          <p className="overview-bar">{d.lan.note}</p>
          {(
            [
              ["源 MAC", d.lan.srcMac],
              ["目的 MAC", d.lan.dstMac],
              ["源 IP", d.lan.srcIp],
              ["目的 IP", d.lan.dstIp],
            ] as const
          ).map(([k, v]) =>
            v?.length ? (
              <section key={k}>
                <h3>{k} Top 10</h3>
                <Table
                  head={["地址", "本跳 MAC", "厂商", "可见字节"]}
                  rows={v.map((x) => [x.address, x.mac, x.vendor, x.bytes])}
                />
              </section>
            ) : null,
          )}
          <Copy
            brief={
              "● 本机流量采样 " +
              d.seconds +
              " 秒\n活跃接口 " +
              (d.interfaces?.length || 0) +
              " 个 · 连接最多的进程 " +
              (d.processes?.[0]?(masked?"进程 #1":d.processes[0].name):"无") +
              "\n" +
              d.lan.note
            }
          />
        </>
      )}
    </>
  );
}
function CameraPage({ command }: { command: Command }) {
  const job = useRun<Awaited<ReturnType<typeof api.AuditCameras>>>("cctv"),
    [urls, targets] = useState(""),
    [user, account] = useState(""),
    [password, secret] = useState(""),
    [n, duration] = useState(3),
    [protocol, transport] = useState("auto"),
    [rules, library] = useState<Awaited<ReturnType<typeof api.CameraRules>>>(
      [],
    );
  const supplied = useRef<Array<{ display: string; raw: string }>>([]);
  function editTargets(value: string) {
    const next: Array<{ display: string; raw: string }> = [];
    const visible = value.split("\n").map((line, i) => {
      const raw = line.trim();
      try {
        const u = new URL(raw);
        if (u.protocol !== "rtsp:") return line;
        if (u.username || u.password || u.search) {
          u.username = "";
          u.password = "";
          u.search = "";
          const display = u.toString();
          next[i] = { display, raw };
          return display;
        }
        if (supplied.current[i]?.display === raw) next[i] = supplied.current[i];
      } catch {}
      return line;
    });
    supplied.current = next;
    targets(visible.join("\n"));
  }
  useEffect(() => {
    void api
      .CameraRules()
      .then((x) => library(x || []))
      .catch(() => {});
  }, []);
  useEffect(
    () =>
      command(
        "netpulse-cli cctv -target <RTSP地址> -seconds " +
          n +
          " -transport " +
          protocol,
      ),
    [command, n, protocol],
  );
  const ips = new Set<string>();
  for (const raw of urls.split("\n")) {
    try {
      const url = new URL(raw.trim());
      if (url.protocol === "rtsp:" && /^\d+(?:\.\d+){3}$/.test(url.hostname)) ips.add(url.hostname);
    } catch {}
  }
  const devices = [...ips].map(ip => new cctvprov.Device({ip}));
  return (
    <>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const list = urls.split("\n").map((x) => x.trim());
          void job.run(() =>
            api.AuditCameras({
              targets: list
                .map((s, i) =>
                  supplied.current[i]?.display === s
                    ? supplied.current[i].raw
                    : s,
                )
                .filter(Boolean),
              seconds: n,
              transport: protocol,
              user,
              password,
              remember:false,
            }),
          );
          supplied.current = [];
          secret("");
          targets(
            list
              .map((s) => {
                try {
                  const u = new URL(s);
                  u.username = "";
                  u.password = "";
                  return u.toString();
                } catch {
                  return "";
                }
              })
              .join("\n"),
          );
        }}
      >
        <fieldset disabled={job.busy}>
          <label>
            RTSP 视频地址（每行一路，最多 16 路）
            <textarea
              required
              rows={3}
              placeholder="rtsp://192.168.1.20:554/stream"
              value={urls}
              onChange={(e) => targets(e.target.value)}
              onBlur={(e) => editTargets(e.target.value)}
            />
          </label>
          <CameraCredentialFields devices={devices} user={user} password={password} setUser={account} setPassword={secret} disabled={job.busy}/>
          <label>
            传输
            <select
              value={protocol}
              onChange={(e) => transport(e.target.value)}
            >
              <option value="auto">优先 TCP，设备拒绝时用 UDP</option>
              <option value="tcp">TCP 交错</option>
              <option value="udp">UDP</option>
            </select>
          </label>
          <Duration n={n} set={duration} max={10} />
          <button className="primary">开始摄像头体检</button>
        </fieldset>
      </form>
      {job.busy && <Stop kind="cctv" />}
      {job.error && <p role="alert">{job.error}</p>}
      {!job.busy && !!job.data?.length && <AskAIButton moduleName="监控 ONVIF 与 RTSP 体检" summaryText={job.data.map((row,i)=>{
        const m=row.metrics;
        return "通道 "+(i+1)+" · "+(row.issue?"有异常 · ":"")+(!m.packets?"未取得有效 RTP 数据":"RTP "+m.packets+" 包 · 估算丢包 "+m.lossPercent+"% · "+m.fps+" fps · "+m.mbps+" Mbps · 抖动 "+m.jitterMs+" ms");
      }).join("\n")}/>}
      {job.data?.map((r, i) => {
        const m = r.metrics;
        return (
          <article key={i}>
            <h3>
              第 {i + 1} 路 · {r.endpoint || "地址无效"}
            </h3>
            {r.issue && <p className="audit-warn">{r.issue}</p>}
            {r.tracks?.length > 0 && (
              <p>
                {r.transport} ·{" "}
                {r.tracks
                  .map(
                    (t, i) =>
                      "轨道 " +
                      (i + 1) +
                      " " +
                      t.codec +
                      " · " +
                      (t.width && t.height
                        ? t.width + " × " + t.height
                        : "分辨率未声明"),
                  )
                  .join(" / ")}{" "}
                · 采样第一路视频轨道
              </p>
            )}
            {m.packets > 0 && (
              <Table
                head={[
                  "收包",
                  "断层 / 缺包",
                  "估算丢包",
                  "估算 FPS",
                  "Mbps",
                  "RTP 抖动 ms",
                  "包间隔波动 ms",
                  "关键帧数",
                  "关键帧间隔 / 波动 ms",
                ]}
                rows={[
                  [
                    m.packets,
                    m.gaps + " / " + m.missing,
                    m.lossPercent + "%",
                    m.fps,
                    m.mbps,
                    m.jitterMs,
                    m.packetVariationMs,
                    m.keyframes,
                    (m.keyIntervalMs ?? "—") + " / " + (m.keyJitterMs ?? "—"),
                  ],
                ]}
              />
            )}
            {r.tips?.map((t) => (
              <p key={t.id}>
                <strong>{t.title}</strong> · {t.action}
              </p>
            ))}
          </article>
        );
      })}
      {!!job.data?.length && (
        <Copy
          brief={[
            "● 摄像头体检 " + job.data.length + " 路",
            ...job.data
              .slice(0, 3)
              .map(
                (r) =>
                  r.endpoint +
                  " · " +
                  (r.issue ||
                    r.metrics.fps +
                      " FPS · 丢包 " +
                      r.metrics.lossPercent +
                      "% · " +
                      r.metrics.mbps +
                      " Mbps"),
              ),
          ].join("\n")}
        />
      )}
      <details>
        <summary>离线监控避坑库（{rules.length} 条）</summary>
        {rules.map((t) => (
          <p key={t.id}>
            <strong>{t.title}</strong> · {t.action}
          </p>
        ))}
      </details>
    </>
  );
}
export function NetworkTool({
  preferred,
  masked,destination,openRecovery,openNetcard,
  mode,
  command,
}: {
  mode: Mode; masked:boolean; preferred?:string; openNetcard:()=>void; openRecovery: (origin?: RecoveryOrigin) => void; destination:{tab:string;seq:number};
  command: Command;
}) {
  const [tab, setTab] = useState(destination.tab||(mode==="perf"?"lanbench":"audit"));
  const [keepWall,setKeepWall]=useState(false);
  useEffect(()=>{const change=(ev:Event)=>setKeepWall(Boolean((ev as CustomEvent).detail));window.addEventListener("netpulse-wall-active",change);return ()=>window.removeEventListener("netpulse-wall-active",change);},[]);
  useEffect(()=>{if(destination.tab)setTab(destination.tab)},[destination]);
  return (
    <section className="rel panel audit-page">
      {mode === "cctv" && (
        <div className="rel-tabs" aria-label="监控工具">
          {[
            ["audit", "RTSP 体检"],
            ["batch", "监控批量配置"],
            ["wall", "多宫格看图"],["nvr","NVR 体检"],
          ].map(([id, title]) => (
            <button
              key={id}
              aria-pressed={tab === id}
              onClick={() => setTab(id)}
            >
              {title}
            </button>
          ))}
        </div>
      )}
      {mode==="cctv"&&<LoginAlerts/>}
      {mode === "perf" ? (
        <>
          <div className="rel-tabs lanbench-tabs" aria-label="测速方式">
            {[["lanbench","内网对打测速（推荐）"],["broadband","外网 HTTP 测速"],["sessionbench","NAT / 会话容量"],["routeload","路由负载模拟"]].map(([key,label]) =>
              <button key={key} aria-pressed={tab===key || (tab==="gateway-speed" && key==="broadband") || (tab==="audit" && key==="lanbench")} onClick={()=>setTab(key)}>{label}</button>)}
          </div>
          {tab==="routeload" ? <RouteLoad method="paired" masked={masked} preferred={preferred}/> : tab==="sessionbench" ? (masked ? <p>关闭外发打码后可使用会话诊断。</p> : <SessionBench/>) :
            tab==="broadband" || tab==="gateway-speed" ? <BroadbandPanel command={command}
              gateway={tab==="gateway-speed"} change={single=>setTab(single ? "gateway-speed" : "broadband")}
              masked={masked} preferred={preferred}/> : <>
              {masked ? <p>关闭外发打码后可开启内网测速。</p> : <LanBench/>}
              <details><summary>旧版双端测速与链路检查</summary><PerfPage command={command}/></details>
            </>}
        </>
      ) : mode === "traffic" ? (
        <TrafficPage masked={masked} command={command} />
      ) : tab==="nvr"? <NVRPanel/> : tab === "audit" ? (
        <><CameraPage command={command}/><CameraEvidencePanel/><CameraPlanning/></>
      ) : (
        (tab==="batch"&&keepWall)?<CameraConsole openRecovery={openRecovery} openNetcard={openNetcard}/>:null
      )}
      {mode==="cctv"&&(tab==="batch"||tab==="wall"||keepWall)&&<div hidden={tab!=="wall"&&(tab!=="batch"||keepWall)}><CameraConsole wall={tab==="wall"||keepWall} openRecovery={openRecovery} openNetcard={openNetcard}/></div>}
    </section>
  );
}
