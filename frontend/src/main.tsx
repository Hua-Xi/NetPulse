import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { createRoot } from "react-dom/client";
import type {
  DesktopAPI,
  Environment,
  HistoryRecord,
  Mode,
  ProbeConfig,
  Sample,
  Session,
  Stats,
} from "./types";
import "./style.css";
import "./alpha.css";
import {Assistant,assistant} from "./Assistant";
import {MatrixPage,TopologyPage,BaselinePage,ToolboxPage} from "./ReleasePages";
import {AssetPage} from "./AssetPage";
import { MonitorPage } from "./Advanced";
import { NetcardPage, SentinelToggle } from "./Netcard";
import { ChartFrame } from "./ChartFrame";
import {SmokeChart,chartCeiling} from "./Smoke";
import { Playback } from "./Playback";
import { Operations } from "./Operations";
import { GlossaryContext, Help } from "./glossary";

const api: DesktopAPI | undefined = window.go?.main?.App;
const initial: ProbeConfig = {
  target: "127.0.0.1",
  protocol: "icmp",
  port: 443,
  count: 20,
  intervalMs: 1000,
  timeoutMs: 1000,
  size: 32,
  ttl: 64,
  tos: 0,
  df: false,
  source: "",
  reverseDns: false,
  autoTcpFallback: false,
  fallbackPorts: [443, 80],
  fallbackAfter: 3,
  udpPayload: "NetPulse",
  dnsName: "example.com",
  dnsType: "A",
  keyword: "",
};
const emptyStats: Stats = {
  sent: 0,
  received: 0,
  lossPercent: 0,
  minMs: 0,
  maxMs: 0,
  avgMs: 0,
  jitterMs: 0,
};
const stateNames: Record<string, string> = {
  running: "探测中",
  completed: "已完成",
  cancelled: "已停止",
  failed: "未完成",
};
const statusNames: Record<string, string> = {
  success: "响应正常",
  ok: "响应正常",
  timeout: "响应超时",
  unreachable: "目标不可达",
  ttl_expired: "TTL 已耗尽",
  ttl_exceeded: "TTL 已耗尽",
  error: "探测失败",
  cancelled: "已取消",
};
const titles: Record<Mode, string> = {
  matrix:"多轮出席矩阵",topology:"现场网络拓扑",baseline:"网络健康基线",toolbox:"运维工具箱",
 scanner: "Nmap 扫描中心",
  ping: "单目标深度 Ping",
  mtr: "可视化 MTR",
  environment: "环境体检",
  history: "探测历史",
  monitor: "多目标同屏监控",
  netcard: "工程宝网卡管家",
  sweep: "网段批量 Ping",
  mtu: "Path MTU 检测",
  size: "Size Sweep 扫描",
};
const descriptions: Record<Mode, string> = {
  matrix:"选择扫描快照，查看设备出席与变化。",topology:"按现场证据拼接链路，在底图标注设备。",baseline:"保存健康时的网关、路由、核心延迟与资产记录。",toolbox:"查看本机端口和 Hosts，计算网段或唤醒设备。",
 scanner: "实时扫描指定网段与端口，核验已知服务或查看已有 Nmap 报告。",
  ping: "从一个响应开始，了解网络的每一次波动。",
  mtr: "逐跳观察延迟与响应，找到值得继续排查的链路。",
  environment: "检查本机探测能力、网卡和可选工具。",
  history: "保存在本机的探测会话，随时回看和导出。",
  monitor: "按秒对齐各目标的延迟与丢包，记录操作前后的变化。",
  netcard: "检查链路协商、Windows 路由和接口跃点数，管理本机 IPv4 方案。",
  sweep: "批量发现响应地址，结合本地邻居缓存识别设备。",
  mtu: "通过禁止分片探测，验证当前路径能够通过的数据包大小。",
  size: "从小包到大包，对比每种负载的丢包与延迟表现。",
};
const number = (n: number | undefined, digits = 3) =>
  Number.isFinite(n) ? n!.toFixed(digits) : "—";
const time = (s?: string) =>
  s && !Number.isNaN(Date.parse(s))
    ? new Date(s).toLocaleTimeString("zh-CN", { hour12: false })
    : "—";
const date = (s?: string) =>
  s && !Number.isNaN(Date.parse(s))
    ? new Date(s).toLocaleString("zh-CN", { hour12: false })
    : "—";
const errorText = (e: unknown) =>
  e instanceof Error ? e.message : String(e || "操作未完成，请稍后重试。");
const successful = (s: Sample) => s.status === "success" || s.status === "ok";

function Icon({ name, size = 20 }: { name: string; size?: number }) {
  const paths: Record<string, React.ReactNode> = {
    pulse: (
      <>
        <path d="M2 12h4l3-8 5 16 3-8h5" />
      </>
    ),
    route: (
      <>
        <circle cx="5" cy="5" r="2" />
        <circle cx="19" cy="19" r="2" />
        <path d="M7 5h8a4 4 0 0 1 0 8H9a4 4 0 0 0 0 8h8" />
      </>
    ),
    check: (
      <>
        <path d="m5 12 4 4L19 6" />
      </>
    ),
    shield: (
      <>
        <path d="M12 3 4 6v6c0 5 8 9 8 9s8-4 8-9V6l-8-3Z" />
        <path d="m8 12 3 3 5-6" />
      </>
    ),
    history: (
      <>
        <path d="M3 11a9 9 0 1 1 3 8M3 4v7h7" />
        <path d="M12 7v5l3 2" />
      </>
    ),
    play: <path d="m8 5 11 7-11 7Z" />,
    stop: <rect x="6" y="6" width="12" height="12" rx="2" />,
    arrow: (
      <>
        <path d="M12 3v12m-4-4 4 4 4-4M5 16v5h14v-5" />
      </>
    ),
    chevron: <path d="m8 10 4 4 4-4" />,
    refresh: (
      <>
        <path d="M20 7v5h-5M4 17v-5h5" />
        <path d="M6 6a8 8 0 0 1 14 6M4 12a8 8 0 0 0 14 6" />
      </>
    ),
    info: (
      <>
        <circle cx="12" cy="12" r="9" />
        <path d="M12 11v6m0-10v1" />
      </>
    ),
    network: (
      <>
        <rect x="8" y="3" width="8" height="5" rx="1" />
        <path d="M12 8v6M4 18v-4h16v4" />
        <rect x="1" y="18" width="6" height="4" rx="1" />
        <rect x="9" y="18" width="6" height="4" rx="1" />
        <rect x="17" y="18" width="6" height="4" rx="1" />
      </>
    ),
    terminal: (
      <>
        <rect x="2" y="4" width="20" height="16" rx="3" />
        <path d="m6 9 3 3-3 3m6 0h5" />
      </>
    ),
    close: (
      <>
        <path d="m6 6 12 12M6 18 18 6" />
      </>
    ),
    bolt: <path d="m13 2-9 12h7l-1 8 10-13h-7Z" />,
    folder: (
      <>
        <path d="M3 7h7l2 2h9v11H3ZM3 7V4h7l2 3h9v2" />
      </>
    ),
  };
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {paths[name] || paths.info}
    </svg>
  );
}

function App() {
  const [mode, setMode] = useState<Mode>("ping");
  const [version, setVersion] = useState("0.2.0");
  const [config, setConfig] = useState<ProbeConfig>(initial);
  const [assistantOpen,setAssistantOpen]=useState(false),[aiTrigger,setAITrigger]=useState(0);
  const [wakeMAC,setWakeMAC]=useState("");useEffect(()=>{const select=(e:Event)=>{setWakeMAC(String((e as CustomEvent).detail));setMode("toolbox")};window.addEventListener("netpulse:select-wol",select);return()=>window.removeEventListener("netpulse:select-wol",select)},[]);
 const [prefill,setPrefill]=useState<{page:Mode;target:string}>();
  const [tunnel,setTunnel]=useState("");
  const [maxHops, setMaxHops] = useState(30);
  const [advanced, setAdvanced] = useState(false);
  const [session, setSession] = useState<Session>();
  const [selected, setSelected] = useState<Session>();
  const [environment, setEnvironment] = useState<Environment>();
  const [history, setHistory] = useState<HistoryRecord[]>([]);
  const [busy, setBusy] = useState(false);
  const [envBusy, setEnvBusy] = useState(false);
  const [historyBusy, setHistoryBusy] = useState(false);
  const [notice, setNotice] = useState<{ text: string; error: boolean }>();
  const [exportFormat, setExportFormat] = useState<"csv" | "json" | "html">(
    "csv",
  );
  const [nicDraft,setNicDraft]=useState<import("./FieldPages").Prefill>();
  const [scanID,setScanID]=useState("");
  const [operationCommand, setOperationCommand] = useState("");
  const [glossary, setGlossary] = useState<
    Record<string, { title: string; description: string }>
  >({});
  const running = session?.state === "running";
  const viewed = selected || session;
  const matching = viewed && viewed.kind === mode ? viewed : undefined;
  const [smoke,setSmoke]=useState(false),[robust,setRobust]=useState(true);
  const [playedRound,setPlayedRound]=useState<number>();
  const [changedHops,setChangedHops]=useState<number[]>([]);
  useEffect(()=>{setPlayedRound(undefined);setChangedHops([])},[matching?.id,mode]);
  const played=matching?.playback?.find(f=>f.round===playedRound);
  const mtrView=played&&matching?{...matching,hops:played.hops,round:played.round}:matching;
  const firstAddress=mode==="mtr"?mtrView?.hops?.[0]?.address:matching?.samples?.slice(-1)[0]?.address;
  const lastTTL=mode==="ping"?matching?.samples?.slice(-1)[0]?.ttl:undefined;
  useEffect(()=>{let live=true;setTunnel("");if(assistant&&matching?.id&&firstAddress)void assistant.AITunnelHint(matching.id,playedRound||0).then(v=>{if(live)setTunnel(v)}).catch(()=>{});return()=>{live=false}},[matching?.id,firstAddress,lastTTL,playedRound]);
  const stats = matching?.stats || emptyStats;
  const setField = <K extends keyof ProbeConfig>(
    key: K,
    value: ProbeConfig[K],
  ) => setConfig((c) => ({ ...c, [key]: value }));
  const notify = useCallback(
    (text: string, error = true) => setNotice({ text, error }),
    [],
  );
  const refreshEnv = useCallback(async () => {
    if (!api) return;
    setEnvBusy(true);
    try {
      setEnvironment(await api.CheckEnvironment());
    } catch (e) {
      notify(errorText(e));
    } finally {
      setEnvBusy(false);
    }
  }, [notify]);
  const refreshHistory = useCallback(async () => {
    if (!api) return;
    setHistoryBusy(true);
    try {
      setHistory((await api.ListHistory()) || []);
    } catch (e) {
      notify(errorText(e));
    } finally {
      setHistoryBusy(false);
    }
  }, [notify]);
  useEffect(() => {
    if (api) {
      api
        .GetVersion()
        .then(setVersion)
        .catch(() => {});
      api
        .GetGlossary?.()
        .then(setGlossary)
        .catch(() => {});
      void refreshEnv();
    }
  }, [refreshEnv]);
  useEffect(() => {
    if (mode === "history") void refreshHistory();
  }, [mode, refreshHistory]);
  useEffect(() => {
    if (!api || !session || session.state !== "running") return;
    let cancelled = false,
      timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const latest = await api.GetSession(session.id);
        if (cancelled) return;
        setSession(latest);
        if (latest.state === "running") timer = setTimeout(poll, 750);
      } catch (e) {
        if (!cancelled) {
          notify(`读取探测结果失败：${errorText(e)}`);
          timer = setTimeout(poll, 1800);
        }
      }
    };
    timer = setTimeout(poll, 200);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [session?.id, session?.state, notify]);

  async function start() {
    if (!api || running || busy) return;
    if (!config.target.trim())
      return notify("请填写目标主机、IP 地址或 HTTP URL。");
    if (config.count < 0 || config.count > 100000)
      return notify("探测次数应为 0–100000；0 表示持续探测。");
    if (config.intervalMs < 50 || config.intervalMs > 60000)
      return notify("探测间隔应为 50–60000 毫秒。");
    if (config.timeoutMs < 100 || config.timeoutMs > 5000)
      return notify("超时应为 100–5000 毫秒。");
    if (config.size < 1 || config.size > 65500)
      return notify("数据大小应为 1–65500 字节。");
    if (
      mode === "ping" &&
      config.protocol === "icmp" &&
      (config.ttl < 1 || config.ttl > 255 || config.tos < 0 || config.tos > 255)
    )
      return notify("TTL 应为 1–255，TOS 应为 0–255。");
    if (
      mode === "ping" &&
      ["tcp", "udp", "dns"].includes(config.protocol) &&
      (config.port < 1 || config.port > 65535)
    )
      return notify("目标端口应为 1–65535。");
    if (mode === "mtr" && (maxHops < 1 || maxHops > 64))
      return notify("最大跳数应为 1–64。");
    setBusy(true);
    setNotice(undefined);
    try {
      const c = {
        ...config,
        target: config.target.trim(),
        source: config.source.trim(),
      };
      const id =
        mode === "mtr"
          ? await api.StartMTR({
              target: c.target,
              count: c.count,
              intervalMs: c.intervalMs,
              timeoutMs: c.timeoutMs,
              size: c.size,
              maxHops,
              source: c.source,
            })
          : await api.StartPing(c);
      setSelected(undefined);
      setSession(await api.GetSession(id));
    } catch (e) {
      notify(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  async function stop() {
    if (!api || !session || !running || busy) return;
    setBusy(true);
    try {
      await api.StopSession(session.id);
      setSession(await api.GetSession(session.id));
    } catch (e) {
      notify(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  async function exportSession(s: Session | undefined) {
    if (!api || !s) return;
    try {
      const path = await api.ExportSession(s.id, exportFormat);
      if (path) notify(`${exportFormat.toUpperCase()} 已保存：${path}`, false);
    } catch (e) {
      notify(errorText(e));
    }
  }
  async function loadHistory(id: string) {
    if (!api) return;
    setHistoryBusy(true);
    try {
      const s = await api.GetHistory(id);
      setSelected(s);
      setMode(
        (["ping", "mtr", "mtu", "size", "sweep"].includes(s.kind)
          ? s.kind
          : "ping") as Mode,
      );
    } catch (e) {
      notify(errorText(e));
    } finally {
      setHistoryBusy(false);
    }
  }
  const command = useMemo(() => {
    const quote = (s: string) => "'" + s.replace(/'/g, "''") + "'";
    if (mode === "mtr")
      return `netpulse-cli mtr --target ${quote(config.target)} --count ${config.count} --interval ${config.intervalMs} --timeout ${config.timeoutMs} --max-hops ${maxHops} --size ${config.size}${config.source ? ` --source ${quote(config.source)}` : ""}`;
    if (mode==="matrix") return "在扫描快照中选择 2–8 条记录";if(mode==="topology")return "现场网络拓扑 · 本机 SQLite";if(mode==="baseline")return "netpulse-cli baseline -compare";if(mode==="toolbox")return "netpulse-cli toolbox ports";
 if (mode==="scanner") return operationCommand;
    if (mode === "environment") return "netpulse-cli env";
    if (mode === "netcard") return "netpulse-cli netcard";
    if (mode === "monitor") return "netpulse-cli monitor --target 127.0.0.1 --seconds 5";
    if (mode === "history") return "历史记录保存在本机 SQLite 数据库中";
    if (mode === "mtu" || mode === "size" || mode === "sweep")
      return operationCommand;
    const protocolCommand = {
      icmp: "ping",
      tcp: "tcping",
      http: "http",
      udp: "udp",
      dns: "dns",
    }[config.protocol];
    return `netpulse-cli ${protocolCommand} --target ${quote(config.target)} --count ${config.count} --interval ${config.intervalMs} --timeout ${config.timeoutMs}${["tcp", "udp", "dns"].includes(config.protocol) ? ` --port ${config.port}` : ""}${config.protocol === "icmp" ? ` --size ${config.size} --ttl ${config.ttl} --tos ${config.tos}${config.df ? " --df" : ""}${config.reverseDns ? " --reverse-dns" : ""}${config.autoTcpFallback ? ` --auto-tcp --fallback-after ${config.fallbackAfter} --fallback-ports ${quote((config.fallbackPorts || []).join(","))}` : ""}` : ""}${config.protocol === "http" && config.keyword ? ` --keyword ${quote(config.keyword)}` : ""}${config.protocol === "udp" ? ` --payload ${quote(config.udpPayload || "")}` : ""}${config.protocol === "dns" ? ` --dns-name ${quote(config.dnsName || "example.com")} --dns-type ${config.dnsType || "A"}` : ""}${config.source && config.protocol !== "http" ? ` --source ${quote(config.source)}` : ""}`;
  }, [config, mode, maxHops, operationCommand]);

  return (
    <GlossaryContext.Provider value={glossary}>
      <div className="app-shell">
        <aside className="sidebar">
          <div className="brand">
            <span className="brand-icon">
              <Icon name="pulse" size={27} />
            </span>
            <div>
              <strong>NetPulse</strong>
              <span>网脉 · 网络诊断工作台</span>
            </div>
          </div>
          <div className="nav-label">工作空间</div>
          <nav aria-label="主导航">
            {(
              [
                {id:"scanner",icon:"network",label:"Nmap 扫描中心",sub:"网段扫描 · 服务核验"},
                {id:"matrix",icon:"history",label:"多轮出席矩阵",sub:"历史快照 · 设备变化"},{id:"topology",icon:"network",label:"现场网络拓扑",sub:"链路证据 · 照片标点"},{id:"baseline",icon:"pulse",label:"网络健康基线",sub:"保存基准 · 指标对比"},{id:"toolbox",icon:"shield",label:"运维工具箱",sub:"端口 · 地址 · 唤醒"},
 {id:"monitor",icon:"network",label:"多目标同屏监控",sub:"同秒对齐 · 操作打点"},
                {id:"netcard",icon:"shield",label:"工程宝网卡管家",sub:"物理链路 · 路由 Metric"},
                {
                  id: "ping",
                  icon: "pulse",
                  label: "单目标深度 Ping",
                  sub: "五协议 · 深度响应",
                },
                {
                  id: "sweep",
                  icon: "network",
                  label: "网段批量 Ping",
                  sub: "并发探测 · MAC 厂商",
                },
                {
                  id: "mtu",
                  icon: "bolt",
                  label: "Path MTU",
                  sub: "禁止分片 · 路径验证",
                },
                {
                  id: "size",
                  icon: "pulse",
                  label: "Size Sweep",
                  sub: "多种负载 · 延迟对比",
                },
                {
                  id: "mtr",
                  icon: "route",
                  label: "可视化 MTR",
                  sub: "逐跳追踪 · 路由变化",
                },
                {
                  id: "environment",
                  icon: "shield",
                  label: "环境体检",
                  sub: "本机能力检查",
                },
                {
                  id: "history",
                  icon: "history",
                  label: "探测历史",
                  sub: "本地会话记录",
                },
              ] as const
            ).map((n) => (
              <button
                key={n.id}
                className={`nav-item ${mode === n.id ? "active" : ""}`}
                onClick={() => setMode(n.id)}
              >
                <Icon name={n.icon} />
                <span>
                  <strong>{n.label}</strong>
                  <small>{n.sub}</small>
                </span>
                {mode === n.id && <span className="nav-active-dot" />}
              </button>
            ))}
            <button className="nav-item" onClick={()=>setAssistantOpen(true)}><Icon name="bolt"/><span><strong>AI 诊断助手</strong><small>教学带路 · 自主排障</small></span></button>
          </nav>
          <div className="sidebar-bottom">
            <div className="local-card">
              <span className={`status-dot ${api ? "green" : "amber"}`} />
              <span>{api ? "本地桌面已连接" : "未连接桌面后端"}</span>
              <small>数据保存在此电脑</small>
            </div>
            <div className="version">
              正式版 <span>v{version}</span>
            </div>
          </div>
        </aside>
        <main className="workspace">
          <header className="topbar">
            <span className="breadcrumb">
              诊断工作台 <span>/</span> <b>{titles[mode]}</b>
            </span>
            <div className="topbar-right">
              <div className="ai-entry">
                <button onClick={()=>{setAssistantOpen(true);setAITrigger(n=>n+1)}}>让 AI 分析当前结果</button>
                <button title="复制标准诊断包（Markdown）" onClick={async()=>{try{if(!assistant)throw Error("桌面后端未连接");const packet=await assistant.AIPacket(mode,mode==="scanner"?scanID:matching?.id||"",playedRound||0);await navigator.clipboard.writeText(packet);notify("已复制本页标准诊断包（Markdown）。",false)}catch(e){notify(String(e))}}}>复制诊断包</button>
              </div>
              <SentinelToggle/>
              <span className="offline-pill">
                <span className="status-dot green" /> 离线资源就绪
              </span>
              <span className="host-label">
                {environment?.hostname || "LOCAL WORKSPACE"}
              </span>
            </div>
          </header>
          <div className="content">
            <div className="page-heading">
              <div>
                <div className="eyebrow">
                  NETWORK DIAGNOSTICS <span>/ V0.2.0</span>
                </div>
                <h1>
                  {titles[mode]}{" "}
                  <span className="heading-en">
                    {mode === "ping"
                      ? "Ping"
                      : mode === "mtr"
                        ? "MTR"
                        : mode === "environment"
                          ? "Environment"
                          : mode === "history"
                            ? "History"
                            : ""}
                  </span>
                </h1>
                <p>{descriptions[mode]}</p>
              </div>
              {!(["matrix","topology","baseline","toolbox"] as Mode[]).includes(mode)&&mode!=="monitor"&&mode!=="netcard"&&mode!=="scanner"&&<div className="heading-action">
                {mode !== "environment" && mode !== "history" ? (
                  <div className="export-controls">
                    <select
                      aria-label="导出格式"
                      value={exportFormat}
                      onChange={(e) =>
                        setExportFormat(e.target.value as typeof exportFormat)
                      }
                    >
                      <option value="csv">CSV</option>
                      <option value="json">JSON</option>
                      <option value="html">HTML</option>
                    </select>
                    <button
                      className="button secondary"
                      disabled={!matching || !api}
                      onClick={() => void exportSession(matching)}
                    >
                      <Icon name="arrow" size={16} />
                      导出报告
                    </button>
                  </div>
                ) : (
                  <button
                    className="button secondary"
                    disabled={!api || envBusy || historyBusy}
                    onClick={() =>
                      void (mode === "environment"
                        ? refreshEnv()
                        : refreshHistory())
                    }
                  >
                    <Icon name="refresh" size={16} />
                    {envBusy || historyBusy ? "正在刷新…" : "刷新"}
                  </button>
                )}
              </div>}
            </div>
            {!api && (
              <div className="banner warning">
                <Icon name="info" size={17} />
                <span>
                  未连接桌面后端。请通过 NetPulse
                  桌面程序打开此界面，开始真实探测。
                </span>
              </div>
            )}
            {notice && (
              <div
                className={`banner ${notice.error ? "warning" : "success"}`}
                role="status"
              >
                <Icon name="info" size={17} />
                <span>{notice.text}</span>
                <button
                  className="icon-button"
                  aria-label="关闭提示"
                  onClick={() => setNotice(undefined)}
                >
                  <Icon name="close" size={16} />
                </button>
              </div>
            )}
            {matching?.storageWarning&&<div className="banner warning"><Icon name="info" size={17}/><span>{matching.storageWarning}</span></div>}
            {matching?.truncated&&<div className="banner warning"><Icon name="info" size={17}/><span>当前会话已超过保留上限，界面与报告仅包含最近保留的采样；累计统计仍以会话实际计数为准。</span></div>}
            {tunnel&&<p className="tun-advice" role="status">{tunnel}</p>}
            {(mode === "ping" || mode === "mtr") && (
              <>
                <section className="panel config-panel">
                  <div className="panel-topline">
                    <div className="panel-title">
                      <span className="tiny-square" /> 探测配置
                    </div>
                    <span className="subtle">
                      {mode === "mtr"
                        ? "ICMP · 连续逐跳采样"
                        : "轻量探测 · 普通权限可用"}
                    </span>
                  </div>
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      void start();
                    }}
                  >
                    <div className="target-row">
                      <label className="target-field">
                        <span>目标地址</span>
                        <div className="input-with-icon">
                          <Icon name="network" size={18} />
                          <input
                            value={config.target}
                            onChange={(e) => setField("target", e.target.value)}
                            disabled={!!running}
                            placeholder={
                              mode === "ping" && config.protocol === "http"
                                ? "https://example.com"
                                : "IP 地址或主机名"
                            }
                            aria-label="目标地址"
                            spellCheck={false}
                          />
                        </div>
                      </label>
                      {mode === "ping" && (
                        <label className="protocol-field">
                          <span>探测协议</span>
                          <select
                            value={config.protocol}
                            disabled={!!running}
                            onChange={(e) => {
                              const p = e.target
                                .value as ProbeConfig["protocol"];
                              setConfig((c) => ({
                                ...c,
                                protocol: p,
                                port: p === "dns" ? 53 : p === "udp" ? 7 : 443,
                                ...(p !== "icmp"
                                  ? { size: 32, ttl: 64, tos: 0, df: false }
                                  : {}),
                                ...(p === "http"
                                  ? {
                                      source: "",
                                      target: /^https?:\/\//i.test(c.target)
                                        ? c.target
                                        : `http://${c.target}`,
                                    }
                                  : {
                                      target: c.target
                                        .replace(/^https?:\/\//i, "")
                                        .replace(/\/$/, ""),
                                    }),
                              }));
                            }}
                          >
                            <option value="icmp">ICMP Ping</option>
                            <option value="tcp">TCP 连接</option>
                            <option value="http">HTTP / HTTPS</option>
                            <option value="udp">UDP 回应</option>
                            <option value="dns">DNS 查询</option>
                          </select>
                        </label>
                      )}
                      <button
                        className={`button primary start-button ${running ? "is-running" : ""}`}
                        type={running ? "button" : "submit"}
                        disabled={!api || busy}
                        onClick={running ? () => void stop() : undefined}
                      >
                        <Icon name={running ? "stop" : "play"} size={17} />
                        {busy ? "请稍候…" : running ? "停止探测" : "开始探测"}
                      </button>
                    </div>
                    <div className="config-bottom">
                      <div className="preset-list">
                        <span>快速预设</span>
                        <button
                          type="button"
                          disabled={!!running}
                          onClick={() => setConfig({ ...initial })}
                        >
                          本机回环
                        </button>
                        <button
                          type="button"
                          disabled={!!running}
                          onClick={() =>
                            setConfig((c) => ({
                              ...c,
                              protocol: "icmp",
                              size: 32,
                              intervalMs: 1000,
                              count: 20,
                              df: false,
                            }))
                          }
                        >
                          基础连通
                        </button>
                        <button
                          type="button"
                          disabled={!!running}
                          onClick={() =>
                            setConfig((c) => ({
                              ...c,
                              protocol: "icmp",
                              size: 1400,
                              intervalMs: 1000,
                              count: 20,
                              df: true,
                            }))
                          }
                        >
                          1400B 大包
                        </button>
                      </div>
                      <button
                        type="button"
                        className={`text-button ${advanced ? "expanded" : ""}`}
                        onClick={() => setAdvanced(!advanced)}
                      >
                        高级参数 <Icon name="chevron" size={15} />
                      </button>
                    </div>
                    {advanced && (
                      <div className="advanced-grid">
                        <NumberField
                          label={mode === "mtr" ? "追踪轮数" : "探测次数"}
                          help="0 表示持续探测；可随时停止。"
                          value={config.count}
                          min={0}
                          max={100000}
                          disabled={!!running}
                          onChange={(v) => setField("count", v)}
                        />
                        <NumberField
                          label="间隔 / ms"
                          help={
                            mode === "mtr"
                              ? "每轮结束后等待；每跳超时会影响整轮时长。"
                              : "相邻探测之间的等待时间。"
                          }
                          value={config.intervalMs}
                          min={50}
                          max={60000}
                          disabled={!!running}
                          onChange={(v) => setField("intervalMs", v)}
                        />
                        <NumberField
                          label="超时 / ms"
                          help="等待单次响应的最长时间；停止可能需等待当前探测返回。"
                          value={config.timeoutMs}
                          min={100}
                          max={5000}
                          disabled={!!running}
                          onChange={(v) => setField("timeoutMs", v)}
                        />
                        {(mode === "mtr" || config.protocol === "icmp") && (
                          <NumberField
                            label="负载 / bytes"
                            help="ICMP 数据部分的大小，不包含 IP 和 ICMP 头。"
                            value={config.size}
                            min={1}
                            max={65500}
                            disabled={!!running}
                            onChange={(v) => setField("size", v)}
                          />
                        )}
                        {mode === "mtr" ? (
                          <NumberField
                            label="最大跳数"
                            help="逐次增加 TTL，最多检查指定数量的路由节点。"
                            value={maxHops}
                            min={1}
                            max={64}
                            disabled={!!running}
                            onChange={setMaxHops}
                          />
                        ) : config.protocol === "icmp" ? (
                          <>
                            <NumberField
                              label="TTL"
                              help="数据包最多可经过的路由节点数。"
                              value={config.ttl}
                              min={1}
                              max={255}
                              disabled={!!running}
                              onChange={(v) => setField("ttl", v)}
                            />
                            <NumberField
                              label="TOS"
                              help="IPv4 服务类型字节；0 为默认服务。"
                              value={config.tos}
                              min={0}
                              max={255}
                              disabled={!!running}
                              onChange={(v) => setField("tos", v)}
                            />
                            <label className="check-field">
                              <span>
                                禁止分片{" "}
                                <Help text="IPv4 DF 位。大包失败不一定表示链路中断，可能超过路径 MTU。IPv6 不支持此开关。" />
                              </span>
                              <div>
                                <input
                                  type="checkbox"
                                  checked={config.df}
                                  disabled={!!running}
                                  onChange={(e) =>
                                    setField("df", e.target.checked)
                                  }
                                />
                                启用 DF
                              </div>
                            </label>
                          </>
                        ) : config.protocol === "tcp" ? (
                          <NumberField
                            label="TCP 端口"
                            help="通过建立 TCP 连接测量响应时间，不发送应用数据。"
                            value={config.port}
                            min={1}
                            max={65535}
                            disabled={!!running}
                            onChange={(v) => setField("port", v)}
                          />
                        ) : null}
                        {(config.protocol === "udp" ||
                          config.protocol === "dns") &&
                          mode === "ping" && (
                            <NumberField
                              label="目标端口"
                              help="UDP 或 DNS 服务监听端口；DNS 默认 53。"
                              value={config.port}
                              min={1}
                              max={65535}
                              disabled={!!running}
                              onChange={(v) => setField("port", v)}
                            />
                          )}
                        {mode === "ping" && config.protocol === "udp" && (
                          <label>
                            <span>
                              UDP 负载{" "}
                              <Help text="发送给服务的文本；仅收到真实回应才计为成功，无回应不代表设备离线。" />
                            </span>
                            <input
                              value={config.udpPayload || ""}
                              disabled={!!running}
                              onChange={(e) =>
                                setField("udpPayload", e.target.value)
                              }
                            />
                          </label>
                        )}
                        {mode === "ping" && config.protocol === "dns" && (
                          <>
                            <label>
                              <span>
                                查询名称{" "}
                                <Help text="待解析的完整域名；目标地址填写 DNS 服务器的 IP 或主机名。" />
                              </span>
                              <input
                                value={config.dnsName || ""}
                                disabled={!!running}
                                onChange={(e) =>
                                  setField("dnsName", e.target.value)
                                }
                                placeholder="example.com"
                              />
                            </label>
                            <label>
                              <span>
                                查询类型{" "}
                                <Help text="A 查询 IPv4 地址；AAAA 查询 IPv6 地址。" />
                              </span>
                              <select
                                value={config.dnsType || "A"}
                                disabled={!!running}
                                onChange={(e) =>
                                  setField("dnsType", e.target.value)
                                }
                              >
                                <option>A</option>
                                <option>AAAA</option>
                              </select>
                            </label>
                          </>
                        )}
                        {mode === "ping" && config.protocol === "http" && (
                          <label>
                            <span>
                              响应关键词{" "}
                              <Help text="可选；检查响应正文是否包含此文本，不区分网络延迟与内容异常。" />
                            </span>
                            <input
                              value={config.keyword || ""}
                              disabled={!!running}
                              onChange={(e) =>
                                setField("keyword", e.target.value)
                              }
                              placeholder="留空不检查"
                            />
                          </label>
                        )}
                        {mode === "ping" && config.protocol === "icmp" && (
                          <>
                            <label className="check-field">
                              <span>
                                反向解析{" "}
                                <Help text="尝试将响应 IP 解析为主机名；DNS 缓存与解析时延会影响显示。" />
                              </span>
                              <div>
                                <input
                                  type="checkbox"
                                  checked={!!config.reverseDns}
                                  disabled={!!running}
                                  onChange={(e) =>
                                    setField("reverseDns", e.target.checked)
                                  }
                                />
                                显示主机名
                              </div>
                            </label>
                            <label className="check-field">
                              <span>
                                TCP 自动回退{" "}
                                <Help text="连续 ICMP 未回应后，探测指定 TCP 端口；结果标记为回退，不当作 ICMP 成功。" />
                              </span>
                              <div>
                                <input
                                  type="checkbox"
                                  checked={!!config.autoTcpFallback}
                                  disabled={!!running}
                                  onChange={(e) =>
                                    setField(
                                      "autoTcpFallback",
                                      e.target.checked,
                                    )
                                  }
                                />
                                启用回退
                              </div>
                            </label>
                            {config.autoTcpFallback && (
                              <>
                                <NumberField
                                  label="连续超时阈值"
                                  help="达到指定连续未响应次数后触发 TCP 回退。"
                                  value={config.fallbackAfter || 3}
                                  min={1}
                                  max={100}
                                  disabled={!!running}
                                  onChange={(v) => setField("fallbackAfter", v)}
                                />
                                <label>
                                  <span>
                                    回退端口{" "}
                                    <Help text="逗号分隔的 TCP 端口，例如 443,80。只尝试建立连接，不发送应用数据。" />
                                  </span>
                                  <input
                                    value={(config.fallbackPorts || []).join(
                                      ",",
                                    )}
                                    disabled={!!running}
                                    onChange={(e) =>
                                      setField(
                                        "fallbackPorts",
                                        e.target.value.split(",").map(Number),
                                      )
                                    }
                                  />
                                </label>
                              </>
                            )}
                          </>
                        )}
                        <label>
                          <span>
                            源 IP{" "}
                            <Help text="留空由系统选路；填写本机网卡上的 IP。HTTP 模式不支持指定源地址。" />
                          </span>
                          <input
                            value={config.source}
                            disabled={
                              !!running ||
                              (mode === "ping" && config.protocol === "http")
                            }
                            onChange={(e) => setField("source", e.target.value)}
                            placeholder="自动选择"
                            aria-label="源 IP"
                          />
                        </label>
                      </div>
                    )}
                  </form>
                </section>
                {selected && matching && (
                  <div className="history-view-banner">
                    <Icon name="history" size={15} />
                    <span>
                      正在回看历史 · {date(matching.startedAt)} ·{" "}
                      {matching.target}
                    </span>
                    <button
                      className="text-button"
                      onClick={() => setSelected(undefined)}
                    >
                      返回当前会话
                    </button>
                  </div>
                )}
                <div className="session-bar">
                  <span>
                    <span
                      className={`status-dot ${matching?.state === "running" ? "green" : matching?.state === "failed" ? "amber" : "muted"}`}
                    />
                    {matching ? stateNames[matching.state] : "等待开始"}{" "}
                    {matching && <b>{matching.target}</b>}
                  </span>
                  <span>
                    {matching
                      ? `${date(matching.startedAt)} 开始`
                      : "配置目标后，点击开始探测"}
                    {matching && (
                      <span className="session-id">
                        #{matching.id.slice(-8)}
                      </span>
                    )}
                  </span>
                </div>
                {matching?.error && (
                  <div className="banner warning">
                    <Icon name="info" size={16} />
                    <span>{matching.error}</span>
                  </div>
                )}
                {mode === "ping" ? (
                  <>
                    <div className="stats-grid">
                      <Stat
                        label="已发送"
                        value={stats.sent.toString()}
                        unit="次"
                        note="请求计数"
                      />
                      <Stat
                        label="已收到"
                        value={stats.received.toString()}
                        unit="次"
                        note="成功响应"
                      />
                      <Stat
                        label="丢包率"
                        value={stats.sent ? number(stats.lossPercent) : "—"}
                        unit="%"
                        note="以成功响应计算"
                        accent={stats.lossPercent > 0 ? "amber" : "green"}
                      />
                      <Stat
                        label="平均延迟"
                        value={stats.received ? number(stats.avgMs) : "—"}
                        unit="ms"
                        note="成功请求往返时间"
                        accent="green"
                      />
                      <Stat
                        label="抖动"
                        value={
                          stats.received > 1 ? number(stats.jitterMs) : "—"
                        }
                        unit="ms"
                        note="相邻成功响应时差"
                      />
                      <Stat
                        label="P95 延迟"
                        value={stats.received ? number(stats.p95Ms) : "—"}
                        unit="ms"
                        note="最近 4096 个成功样本"
                      />
                    </div>
                    <div className="diagnostic-charts">
                      <ChartFrame title="往返延迟" controls={<><label><input type="checkbox" checked={robust} onChange={e=>setRobust(e.target.checked)}/> Y 轴防毛刺压扁</label><button className="alpha-switch" aria-pressed={smoke} onClick={()=>setSmoke(v=>!v)}>{smoke?"切换普通折线":"切换烟雾图"}</button></>}>
                      <div className="alpha-mos"><span>MOS 体验估算 <b>{matching?.mos?.toFixed(2)||"—"} / 5.00</b> {matching?.grade}</span></div>
                      {smoke?<SmokeChart samples={matching?.samples || []} interval={savedInterval(matching,config.intervalMs)} robust={robust}/>:<LatencyChart samples={matching?.samples || []} robust={robust}/>}
                      </ChartFrame>
                      <section className="panel insights">
                        <div className="panel-title">
                          <Icon name="bolt" size={17} /> 读懂本次探测
                        </div>
                        <div className="insight-status">
                          <span
                            className={`insight-icon ${stats.sent ? "green" : ""}`}
                          >
                            <Icon
                              name={stats.sent ? "pulse" : "info"}
                              size={24}
                            />
                          </span>
                          <strong>
                            {!stats.sent
                              ? "等待第一份响应"
                              : stats.received === 0
                                ? "尚未收到有效响应"
                                : stats.lossPercent > 0
                                  ? "存在未响应请求"
                                  : "目标持续响应"}
                          </strong>
                          <p>
                            {!stats.sent
                              ? "探测开始后，延迟和响应状态会实时显示在这里。"
                              : stats.received === 0
                                ? "检查地址、网络连通性与目标防火墙；超时不能单独证明设备离线。"
                                : stats.lossPercent > 0
                                  ? "结合实际业务及后续探测判断，响应超时也可能来自限速或防火墙。"
                                  : "当前采样内未发现丢包。更长时间的观察有助于捕捉偶发波动。"}
                          </p>
                        </div>
                        <div className="range-row">
                          <span>
                            最小延迟
                            <b>
                              {stats.received ? number(stats.minMs) : "—"}{" "}
                              <small>ms</small>
                            </b>
                          </span>
                          <span>
                            最大延迟
                            <b>
                              {stats.received ? number(stats.maxMs) : "—"}{" "}
                              <small>ms</small>
                            </b>
                          </span>
                        </div>
                      </section>
                    </div>
                    <ProtocolDetails session={matching} />
                    <DiagnosticAdvice session={matching}/>
                    <section className="panel result-panel">
                      <div className="panel-topline">
                        <div className="panel-title">
                          响应明细{" "}
                          <span className="count-chip">
                            {matching?.samples?.length || 0}
                          </span>
                        </div>
                        <span className="subtle">
                          最近 500 条 · 新响应在顶部
                        </span>
                      </div>
                      <div className="table-scroll">
                        <table>
                          <thead>
                            <tr>
                              <th>序号</th>
                              <th>时间</th>
                              <th>响应地址</th>
                              <th>协议</th>
                              <th>延迟</th>
                              <th>状态 / 说明</th>
                            </tr>
                          </thead>
                          <tbody>
                            {[...(matching?.samples || []).slice(-500)]
                              .reverse()
                              .map((s, i) => (
                                <tr key={`${s.seq}-${i}`}>
                                  <td className="mono dim">
                                    {String(s.seq).padStart(3, "0")}
                                  </td>
                                  <td className="mono dim">{time(s.time)}</td>
                                  <td className="mono">
                                    {s.address || "—"}
                                    {s.hostname && (
                                      <small className="interface-index">
                                        {s.hostname}
                                      </small>
                                    )}
                                  </td>
                                  <td>
                                    <span className="protocol-chip">
                                      {s.protocol?.toUpperCase()}
                                    </span>
                                    {s.fallback && (
                                      <small className="fallback-tag">
                                        TCP 补充 :{s.fallbackPort}
                                      </small>
                                    )}
                                  </td>
                                  <td
                                    className={`mono ${successful(s) ? "text-green" : "text-amber"}`}
                                  >
                                    {successful(s)
                                      ? `${number(s.rttMs)} ms`
                                      : "—"}
                                  </td>
                                  <td>
                                    <span
                                      className={`result-status ${successful(s) ? "good" : "bad"}`}
                                    >
                                      <span className="status-dot" />
                                      {statusNames[s.status] || s.status}
                                    </span>
                                    {s.error && (
                                      <span className="row-error">
                                        {s.error}
                                      </span>
                                    )}
                                    {s.httpStatus && (
                                      <span className="row-error">
                                        HTTP {s.httpStatus}
                                        {s.keywordMatched === false
                                          ? " · 关键词未命中"
                                          : ""}
                                      </span>
                                    )}
                                    {s.answers?.length ? (
                                      <span className="row-error">
                                        {s.answers.join(" · ")}
                                      </span>
                                    ) : null}
                                  </td>
                                </tr>
                              ))}
                          </tbody>
                        </table>
                        {!matching?.samples?.length && (
                          <Empty
                            icon="pulse"
                            title="还没有探测记录"
                            text="开始后，每一次真实响应都会显示在这里。"
                          />
                        )}
                      </div>
                    </section>
                  </>
                ) : (
                  <>
                    <MTRSummary session={mtrView} />
                    <section className="panel mtr-panel">
                      <div className="panel-topline">
                        <div className="panel-title">
                          <Icon name="route" size={18} /> 路由节点{" "}
                          <span className="count-chip">
                            {mtrView?.hops?.length || 0}
                          </span>
                        </div>
                        <span className="subtle">{played?"回放第 "+played.round+" 轮 · ":""}逐跳延迟 · 单位 ms</span>
                      </div>
                      <div className="mtr-note">
                        <Icon name="info" size={16} /> 中间节点可能限制 ICMP
                        响应。仅该跳丢包、后续节点正常时，不应判定该链路丢包。
                      </div>
                      <div className="table-scroll">
                        <table>
                          <thead>
                            <tr>
                              <th>跳数</th>
                              <th>响应地址</th>
                              <th>发送 / 收到</th>
                              <th>未响应</th>
                              <th>最近</th>
                              <th>平均</th>
                              <th>最小</th>
                              <th>最大</th>
                              <th>P95</th>
                              <th>状态</th>
                            </tr>
                          </thead>
                          <tbody>
                            {(mtrView?.hops || []).map((h) => (
                              <tr key={h.ttl} className={changedHops.includes(h.ttl)?"alpha-warn-row":""}>
                                <td>
                                  <span className="hop-number">{h.ttl}</span>
                                </td>
                                <td className="mono">{h.address || "*"}</td>
                                <td className="mono dim">
                                  {h.sent} / {h.received}
                                </td>
                                <td
                                  className={`mono ${h.lossPercent > 0 ? "text-amber" : "text-green"}`}
                                >
                                  {h.sent ? number(h.lossPercent) : "—"}%
                                </td>
                                <td className="mono">
                                  {h.received ? number(h.lastMs) : "—"}
                                </td>
                                <td className="mono">
                                  {h.received ? number(h.avgMs) : "—"}
                                </td>
                                <td className="mono dim">
                                  {h.received ? number(h.bestMs) : "—"}
                                </td>
                                <td className="mono dim">
                                  {h.received ? number(h.worstMs) : "—"}
                                </td>
                                <td className="mono dim">
                                  {h.received ? number(h.p95Ms) : "—"}
                                </td>
                                <td className="dim">
                                  {statusNames[h.status] || h.status || "等待"}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                        {!mtrView?.hops?.length && (
                          <Empty
                            icon="route"
                            title="等待发现路由节点"
                            text="开始追踪后，将逐跳展示真实响应。每轮耗时取决于跳数与超时设置。"
                          />
                        )}
                      </div>
                    </section>
                    <Playback key={matching?.id} session={matching} round={playedRound} changed={changedHops} onRound={setPlayedRound} onChanged={setChangedHops}/>
                  </>
                )}
              </>
            )}
            {mode === "environment" && (
              <EnvironmentView environment={environment} loading={envBusy} />
            )}
            {mode==="matrix"&&<MatrixPage analyze={()=>{setAssistantOpen(true);setAITrigger(n=>n+1)}}/>}{mode==="toolbox"&&<ToolboxPage selectedMAC={wakeMAC}/>}{mode==="baseline"&&<BaselinePage/>}{mode==="topology"&&<TopologyPage/>}
 {mode==="scanner"&&<AssetPage id={scanID} setID={setScanID} command={setOperationCommand} jump={v=>{setNicDraft(v);setMode("netcard")}}/>}
            {mode==="monitor"&&<MonitorPage/>}
            {mode==="netcard"&&<NetcardPage prefill={nicDraft} consume={()=>setNicDraft(undefined)}/>}
            {(mode === "sweep" || mode === "mtu" || mode === "size") && (
              <>
                <Operations
                  prefill={prefill}
                  mode={mode}
                  api={api}
                  session={viewed}
                  running={!!running}
                  onStart={async (id) => {
                    if (api) {
                      setSelected(undefined);
                      setSession(await api.GetSession(id));
                    }
                  }}
                  onStop={() => void stop()}
                  onNotice={notify}
                  onCommand={setOperationCommand}
                />
                {selected && matching && (
                  <div className="history-view-banner">
                    <Icon name="history" size={15} />
                    <span>正在回看历史 · {date(matching.startedAt)}</span>
                    <button
                      className="text-button"
                      onClick={() => setSelected(undefined)}
                    >
                      返回当前会话
                    </button>
                  </div>
                )}
              </>
            )}
            {mode === "history" && (
              <section className="panel history-panel">
                <div className="panel-topline">
                  <div className="panel-title">
                    <Icon name="history" size={18} /> 本地会话{" "}
                    <span className="count-chip">{history.length}</span>
                  </div>
                  <span className="subtle">点击记录查看详细结果</span>
                </div>
                <div className="table-scroll">
                  <table>
                    <thead>
                      <tr>
                        <th>目标</th>
                        <th>类型</th>
                        <th>开始时间</th>
                        <th>结束时间</th>
                        <th>状态</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {history.map((h) => (
                        <tr
                          key={h.id}
                          className="clickable"
                          onClick={() => void loadHistory(h.id)}
                        >
                          <td className="mono">{h.target}</td>
                          <td>
                            <span className="protocol-chip">
                              {h.kind.toUpperCase()}
                            </span>
                          </td>
                          <td className="dim">{date(h.startedAt)}</td>
                          <td className="dim">{date(h.finishedAt)}</td>
                          <td>
                            <span className="state-pill">
                              {stateNames[h.state] || h.state}
                            </span>
                          </td>
                          <td>
                            <button
                              className="text-button"
                              disabled={historyBusy}
                            >
                              查看 →
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {!history.length && (
                    <Empty
                      icon="folder"
                      title={historyBusy ? "正在读取历史…" : "暂无探测历史"}
                      text="完成或停止探测后，会话将自动保存在本机。"
                    />
                  )}
                </div>
              </section>
            )}
            <div className="scope-note">
              <span>NETPULSE · 0.2.0</span>
              包含多目标诊断与网卡管家。探测历史与配置备份保存在本机。
            </div>
          </div>
          <footer className="command-bar">
            <Icon name="terminal" size={16} />
            <span>等效操作</span>
            <code title={command}>{command}</code>
            <button
              className="text-button"
              onClick={() => {
                if(!navigator.clipboard?.writeText){notify("无法访问剪贴板，请从命令预览中选择并复制。");return;}
                void navigator.clipboard
                  .writeText(command)
                  .then(() => notify("等效命令已复制。", false))
                  .catch(() =>
                    notify("无法访问剪贴板，请从命令预览中选择并复制。"),
                  );
              }}
            >
              复制
            </button>
            <span className="command-local">
              <span className="status-dot green" />
              本地执行
            </span>
          </footer>
        </main>
        <Assistant open={assistantOpen} setOpen={setAssistantOpen} trigger={aiTrigger} page={mode} id={mode==="scanner"?scanID:matching?.id||""} round={playedRound||0} target={matching?.target||(mode==="ping"||mode==="mtr"?config.target:"")}
          jump={(page,id)=>{if(page==="scanner"){if(id)setScanID(id);setMode(page);return}if(id&&api)void api.GetSession(id).then(s=>{setSelected(s);setMode(page)}).catch(e=>notify(String(e)));else setMode(page)}}
          fill={(page,target,protocol,port)=>{setSelected(undefined);setMode(page);setPrefill({page,target});if(page==="ping"||page==="mtr")setConfig({...initial,target,protocol,port:port||(protocol==="dns"?53:protocol==="udp"?7:80)})}}/>
      </div>
    </GlossaryContext.Provider>
  );
}

function DiagnosticAdvice({session}:{session?:Session}) {
  const s=session?.samples?.slice(-1)[0];
  if(!s||(!s.cause&&!s.advice))return null;
  return <section className="panel diagnostic-advice"><div className="panel-title"><Icon name="info" size={17}/>最新探测解释</div>{s.cause&&<p><span>可能原因</span>{s.cause}</p>}{s.advice&&<p><span>排查建议</span>{s.advice}</p>}</section>;
}
function ProtocolDetails({ session }: { session?: Session }) {
  const s = session?.samples?.slice(-1)[0];
  if (!s || !["http", "dns", "udp"].includes(s.protocol)) return null;
  return (
    <section className="panel protocol-details">
      <div className="panel-topline">
        <div className="panel-title">
          {s.protocol === "http"
            ? "HTTP 响应分解"
            : s.protocol === "dns"
              ? "DNS 回应"
              : "UDP 回应说明"}
        </div>
        <span className="subtle">最新一条实际探测</span>
      </div>
      {s.protocol === "http" ? (
        <>
          <div className="phase-grid">
            {[
              { label: "DNS", value: s.dnsMs },
              { label: "TCP", value: s.tcpMs },
              { label: "TLS", value: s.tlsMs },
              { label: "首字节 TTFB", value: s.ttfbMs },
              { label: "总耗时", value: s.totalMs },
            ].map((p) => (
              <div key={p.label}>
                <span>{p.label}</span>
                <strong>
                  {number(p.value)}
                  <small> ms</small>
                </strong>
              </div>
            ))}
            <div>
              <span>HTTP 状态</span>
              <strong
                className={
                  s.httpStatus && s.httpStatus >= 400
                    ? "text-amber"
                    : "text-green"
                }
              >
                {s.httpStatus || "—"}
              </strong>
            </div>
          </div>
          <div className="http-meta">
            <span>
              证书颁发者 <b>{s.certIssuer || "— / 非 HTTPS"}</b>
            </span>
            <span>
              证书剩余 <b>{s.certIssuer ? `${s.certDays ?? "—"} 天` : "—"}</b>
            </span>
            <span>
              关键词{" "}
              <b>
                {s.keywordMatched === true
                  ? "已匹配"
                  : s.keywordMatched === false
                    ? "未匹配"
                    : "未检查"}
              </b>
            </span>
          </div>
        </>
      ) : s.protocol === "dns" ? (
        <div className="dns-answers">
          {s.answers?.length ? (
            s.answers.map((answer, i) => <code key={i}>{answer}</code>)
          ) : (
            <span>本次未返回地址记录，请结合响应状态判断。</span>
          )}
        </div>
      ) : (
        <p className="protocol-note">
          UDP
          没有连接握手，仅服务真实回应才计入成功；通用载荷未获回应不能证明端口关闭或设备离线。
        </p>
      )}
    </section>
  );
}
function MTRSummary({ session }: { session?: Session }) {
  return (
    <>
      <section className="panel route-map">
        <div className="panel-topline">
          <div className="panel-title">路径概览</div>
          <span className="subtle">
            第 {session?.round || 0} 轮 · {session?.routeChanges?.length || 0}{" "}
            次地址变化
          </span>
        </div>
        <div className="route-nodes">
          <div className="route-node source">
            <span className="hop-number">
              <Icon name="network" size={13} />
            </span>
            <b>本机</b>
            <small>探测起点</small>
          </div>
          {(session?.hops || []).map((h) => (
            <React.Fragment key={h.ttl}>
              <span className="route-connector" />
              <div className={`route-node ${h.received ? "responding" : ""}`}>
                <span className="hop-number">{h.ttl}</span>
                <b>{h.address || "*"}</b>
                <small>{h.received ? `${number(h.avgMs)} ms` : "未回应"}</small>
              </div>
            </React.Fragment>
          ))}
          {!session?.hops?.length && (
            <span className="route-wait">开始后逐跳绘制实际响应路径</span>
          )}
        </div>
      </section>
      {session?.loopDetected && (
        <div className="banner warning">
          <Icon name="info" size={16} />
          <span>
            发现重复路由地址，可能存在环路或设备响应策略，需结合持续追踪验证。
          </span>
        </div>
      )}
    </>
  );
}
function NumberField({
  label,
  help,
  value,
  min,
  max,
  onChange,
  disabled,
}: {
  label: string;
  help: string;
  value: number;
  min: number;
  max: number;
  onChange: (value: number) => void;
  disabled: boolean;
}) {
  return (
    <label>
      <span>
        {label} <Help text={help} field={label} />
      </span>
      <input
        type="number"
        min={min}
        max={max}
        step={1}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(Number(e.target.value))}
      />
    </label>
  );
}
function Stat({
  label,
  value,
  unit,
  note,
  accent = "",
}: {
  label: string;
  value: string;
  unit: string;
  note: string;
  accent?: string;
}) {
  return (
    <section className={`stat-card ${accent}`}>
      <div className="stat-label">
        {label}
        <span className="stat-marker" />
      </div>
      <div className="stat-value">
        {value}
        <small>{unit}</small>
      </div>
      <div className="stat-note">{note}</div>
    </section>
  );
}
function Empty({
  icon,
  title,
  text,
}: {
  icon: string;
  title: string;
  text: string;
}) {
  return (
    <div className="empty-state">
      <span className="empty-icon">
        <Icon name={icon} size={27} />
      </span>
      <strong>{title}</strong>
      <p>{text}</p>
    </div>
  );
}
function savedInterval(s: Session|undefined,fallback:number){try{return Number(JSON.parse(s?.config||"{}").intervalMs)||fallback}catch{return fallback}}
function LatencyChart({ samples,robust }: { samples: Sample[];robust:boolean }) {
  const visible = samples.slice(-90),
    valid = visible.filter(successful),
    max = chartCeiling(valid.map(s=>s.rttMs),robust);
  const width = 800,
    height = 340,
    left = 42,
    right = 14,
    top = 16,
    bottom = 28;
  const x = (i: number) =>
    left + (i / Math.max(1, visible.length - 1)) * (width - left - right);
  const y = (n: number) =>
    height - bottom - (Math.min(n,max) / max) * (height - top - bottom);
  const segments: string[] = [];
  let current = "";
  visible.forEach((s, i) => {
    if (successful(s)) {
      current += `${current ? " L" : "M"}${x(i)},${y(s.rttMs)}`;
    } else if (current) {
      segments.push(current);
      current = "";
    }
  });
  if (current) segments.push(current);
  return (
    <section className="panel latency-panel">
      <div className="panel-topline">
        <div className="panel-title">
          延迟趋势 <span className="live-tag">最近 90 次</span>
        </div>
        <div className="chart-legend">
          <span>
            <i className="legend-line" />
            往返延迟
          </span>
          <span>
            <i className="legend-dot" />
            未响应
          </span>
        </div>
      </div>
      <div className="chart-wrap">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          role="img"
          aria-label={
            samples.length ? "最近探测的延迟曲线" : "等待真实探测数据"
          }
          preserveAspectRatio="none"
        >
          <defs>
            <linearGradient id="chartFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="#36d6ac" stopOpacity=".17" />
              <stop offset="100%" stopColor="#36d6ac" stopOpacity="0" />
            </linearGradient>
          </defs>
          {[0, 0.25, 0.5, 0.75, 1].map((t) => (
            <g key={t}>
              <line
                x1={left}
                x2={width - right}
                y1={y(max * t)}
                y2={y(max * t)}
                stroke="#263238"
                strokeDasharray="3 5"
              />
              <text
                x={left - 10}
                y={y(max * t) + 4}
                textAnchor="end"
                fill="#6d7d83"
                fontSize="10"
              >
                {(max * t).toFixed(max<10?2:0)}
              </text>
            </g>
          ))}
          {[0, 0.25, 0.5, 0.75, 1].map((t) => (
            <line
              key={t}
              x1={left + t * (width - left - right)}
              x2={left + t * (width - left - right)}
              y1={top}
              y2={height - bottom}
              stroke="#202c32"
            />
          ))}
          {segments.map((s, i) => (
            <React.Fragment key={i}>
              <path
                d={`${s} L${s.split(" L").slice(-1)[0]?.split(",")[0].replace("M", "")},${height - bottom} L${s.split(" ")[0].split(",")[0].replace("M", "")},${height - bottom} Z`}
                fill="url(#chartFill)"
              />
              <path
                d={s}
                fill="none"
                stroke="#40dfb6"
                strokeWidth="2"
                vectorEffect="non-scaling-stroke"
              />
            </React.Fragment>
          ))}
          {visible.map((s, i) =>
            successful(s) ? (
              <circle
                key={i}
                cx={x(i)}
                cy={y(s.rttMs)}
                r={visible.length < 35 ? 2.5 : 1.5}
                fill={s.rttMs>max?"#efbc77":"#53e1bc"}
              >
                <title>
                  #{s.seq} · {number(s.rttMs)} ms · {time(s.time)}
                </title>
              </circle>
            ) : (
              <g key={i}>
                <line
                  x1={x(i)}
                  x2={x(i)}
                  y1={height - bottom - 8}
                  y2={height - bottom}
                  stroke="#e2ab60"
                  strokeWidth="3"
                >
                  <title>
                    #{s.seq} · {statusNames[s.status] || s.status}
                  </title>
                </line>
              </g>
            ),
          )}
          <text x={left} y={height - 7} fill="#6d7d83" fontSize="10">
            {visible.length ? time(visible[0].time) : "时间"}
          </text>
          <text
            x={width - right}
            y={height - 7}
            textAnchor="end"
            fill="#6d7d83"
            fontSize="10"
          >
            {visible.length
              ? time(visible[visible.length - 1].time)
              : "等待响应"}
          </text>
        </svg>
        {!samples.length && (
          <div className="chart-empty">
            <Icon name="pulse" size={28} />
            <span>开始探测后生成实时曲线</span>
          </div>
        )}
      </div>
      <div className="chart-bottom">
        <span>
          RTT <b>ms</b>
        </span>
        <span>底部标出未响应请求，橙点标出超量程峰值。悬停可看实际时延。</span>
      </div>
    </section>
  );
}
function EnvironmentView({
  environment: e,
  loading,
}: {
  environment?: Environment;
  loading: boolean;
}) {
  return (
    <>
      <div className="env-summary">
        <section className="panel env-overview">
          <span className="overview-icon">
            <Icon name="shield" size={32} />
          </span>
          <div>
            <span className="eyebrow">LOCAL ENVIRONMENT</span>
            <h2>
              {loading
                ? "正在检查本机环境…"
                : e
                  ? "基础能力检查完成"
                  : "等待桌面环境检查"}
            </h2>
            <p>
              {e
                ? `${e.hostname} · ${e.os} / ${e.arch} · ${e.admin ? "管理员权限" : "普通用户权限"}`
                : "连接桌面后端后即可查看真实环境信息。"}
            </p>
          </div>
          <span className="check-time">{e ? time(e.checkedAt) : "—"}</span>
        </section>
      </div>
      <div className="capability-grid">
        {(
          [
            { key: "icmp", label: "原生 ICMP", icon: "pulse" },
            { key: "tcp", label: "TCP 连接", icon: "network" },
            { key: "http", label: "HTTP / HTTPS", icon: "bolt" },
            { key: "mtr", label: "MTR 路由", icon: "route" },
          ] as const
        ).map((c) => (
          <section className="panel capability-card" key={c.key}>
            <Icon name={c.icon} size={22} />
            <div>
              <strong>{c.label}</strong>
              <span className={e?.capabilities?.[c.key] ? "text-green" : "dim"}>
                {e
                  ? e.capabilities?.[c.key]
                    ? "可用"
                    : "当前不可用"
                  : "待检查"}
              </span>
            </div>
            <span
              className={`status-dot ${e?.capabilities?.[c.key] ? "green" : "muted"}`}
            />
          </section>
        ))}
      </div>
      <section className="panel checks-panel">
        <div className="panel-topline">
          <div className="panel-title">能力与依赖</div>
          <span className="subtle">可选组件缺失时自动降级</span>
        </div>
        {(e?.checks || []).map((c, i) => (
          <div className="check-row" key={i}>
            <span className={`check-state ${c.status}`}>
              <Icon name={c.status === "ok" ? "check" : "info"} size={16} />
            </span>
            <strong>{c.name}</strong>
            <span>{c.detail}</span>
            <span className={`check-badge ${c.status}`}>
              {c.status === "ok"
                ? "就绪"
                : c.status === "warn"
                  ? "提示"
                  : "信息"}
            </span>
          </div>
        ))}
        {!e && (
          <Empty
            icon="shield"
            title="暂无环境结果"
            text="体检只读取本机信息，不会更改网络配置。"
          />
        )}
      </section>
      <section className="panel interfaces-panel">
        <div className="panel-topline">
          <div className="panel-title">
            本机网络接口{" "}
            <span className="count-chip">{e?.interfaces?.length || 0}</span>
          </div>
          <span className="subtle">只读展示</span>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>接口</th>
                <th>IP 地址</th>
                <th>MAC 地址</th>
                <th>默认网关</th>
                <th>链路速率</th>
                <th>MTU</th>
                <th>状态</th>
              </tr>
            </thead>
            <tbody>
              {(e?.interfaces || []).map((n) => (
                <tr key={n.index}>
                  <td>
                    <strong>{n.name}</strong>
                    <small className="interface-index">接口 #{n.index}</small>
                  </td>
                  <td className="mono">
                    {(n.addresses || []).map((a, i) => (
                      <div key={i}>{a}</div>
                    ))}
                  </td>
                  <td className="mono dim">{n.mac || "—"}</td>
                  <td className="mono dim">
                    {n.gateways?.length
                      ? n.gateways.map((g, i) => <div key={i}>{g}</div>)
                      : "—"}
                  </td>
                  <td className="mono dim">
                    {n.linkSpeedMbps ? `${n.linkSpeedMbps} Mbps` : "未知"}
                  </td>
                  <td className="mono dim">{n.mtu}</td>
                  <td>
                    <span className={`result-status ${n.up ? "good" : "dim"}`}>
                      <span className="status-dot" />
                      {n.up ? "已启用" : "未启用"}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!e?.interfaces?.length && (
            <Empty
              icon="network"
              title="暂无网卡信息"
              text="连接桌面环境后自动读取本机接口。"
            />
          )}
        </div>
      </section>
      {e && (
        <div className="data-location">
          <Icon name="folder" size={16} />
          <span>本地数据目录</span>
          <code>{e.dataDir || "—"}</code>
        </div>
      )}
    </>
  );
}

createRoot(document.getElementById("root")!).render(<App />);
