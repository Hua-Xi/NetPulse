import { summarizeReadings } from "./aiReadings";
import { AI_HANDOFF_EVENT, AskAIButton, askHandoff, type HandoffDraft } from "./aiHandoff";
import "./field080.css";
import {GhostPanel} from "./GhostPanel";
import {TracePanel,AuditPanel} from "./SwitchChecks";
import {SessionPanel,DNSPanel,CertificatePanel} from "./InternetChecks";
import "./final070.css";
import { HealPanel, SentinelNotice } from "./HealPanel";
import { RemoteGuard } from "./RemoteGuard";
import { FieldKit, DriverLinks } from "./FieldKit";
import { FieldServices, Blackbox, About } from "./OnsitePages";
import "./share.css";
import { CableLocator } from "./CableLocator";
import { SiteSelector, IPAMPage, BlamePage } from "./SiteTools";
import { ShareActions } from "./ShareActions";
import { presentedText, useSharePrivacy } from "./sharePrivacy";
import { Fragment, lazy, Suspense, useEffect, useRef, useState } from "react";
import { DecisionProvider } from "./Dialog";
import { OpenSourceNotice } from "./OpenSourceNotice";
import {
  Sidebar,
  GroupTabs,
  Home,
  ToolHub,
  CommandSearch,
} from "./WorkspaceNav";
import DropNotices from "./DropNotices";
import {DropNotices as readDropNotices,DropDecide} from "../wailsjs/go/main/App";
import { ActiveTaskBar, StatusBar, useActivity } from "./StatusBar";
import { applyTheme, getTheme } from "./preferences";
import { routes, groups, evidencePage } from "./navigation";
import { GlossaryContext } from "./glossary";
import { useWorkbench } from "./useWorkbench";
import { Icon } from "./Icon";
import { PageActions } from "./PageActions";
import { Notices } from "./Notices";
import { EnvironmentView } from "./EnvironmentPage";
import { HistoryPage } from "./HistoryPage";
import { ProbePage } from "./ProbePage";
import { WatchDiag } from "./WatchDiag";
import { MonitorPage } from "./Advanced";
import { NetcardPage } from "./Netcard";
import {
  MatrixPage,
  BaselinePage,
  TopologyPage,
  ToolboxPage,
} from "./ReleasePages";
import { Assistant, assistant } from "./Assistant";
import { pagePacket } from "./evidence";
import { api } from "./format";
import { TableLinks } from "./TableLinks";
import type { Mode } from "./types";

import type { RecoveryOrigin } from "./CameraRecovery";
const HandoverPage = lazy(() => import("./HandoverPage").then(({ HandoverPage }) => ({ default: HandoverPage })));
const AssetPage = lazy(() => import("./AssetPage").then(({ AssetPage }) => ({ default: AssetPage })));
const CapturePage = lazy(() => import("./ConsolePages").then(({ CapturePage }) => ({ default: CapturePage })));
const SwitchPage = lazy(() => import("./ConsolePages").then(({ SwitchPage }) => ({ default: SwitchPage })));
const LanLinkPanel = lazy(() => import("./LanLinkPanel").then(({ LanLinkPanel }) => ({ default: LanLinkPanel })));
const FiberPage = lazy(() => import("./FiberPage").then(({ FiberPage }) => ({ default: FiberPage })));
const PrinterPage = lazy(() => import("./OfficeRelease").then(({ PrinterPage }) => ({ default: PrinterPage })));
const OfficePage = lazy(() => import("./OfficeRelease").then(({ OfficePage }) => ({ default: OfficePage })));
const TimelinePanel = lazy(() => import("./OfficeRelease").then(({ TimelinePanel }) => ({ default: TimelinePanel })));
const DHCPPanel = lazy(() => import("./OfficeRelease").then(({ DHCPPanel }) => ({ default: DHCPPanel })));
const FieldAudit = lazy(() => import("./FieldAudits").then(({ FieldAudit }) => ({ default: FieldAudit })));
const WirelessPage = lazy(() => import("./WirelessPage").then(({ WirelessPage }) => ({ default: WirelessPage })));
const FirewallPanel = lazy(() => import("./WirelessPage").then(({ FirewallPanel }) => ({ default: FirewallPanel })));
const ProbeOperations = lazy(() => import("./ProbeOperations").then(({ ProbeOperations }) => ({ default: ProbeOperations })));
const CameraRecovery = lazy(() => import("./CameraRecovery").then(({ CameraRecovery }) => ({ default: CameraRecovery })));
const NetworkTool = lazy(() => import("./NetworkTools").then(({ NetworkTool }) => ({ default: NetworkTool })));

const toolNames = {
  ports: "端口",
  hosts: "Hosts",
  mac: "MAC",
  cidr: "CIDR",
  wol: "WOL",
};
export function AppShell() {
  return (
    <DecisionProvider>
      <Shell />
      <OpenSourceNotice />
    </DecisionProvider>
  );
}
function Shell() {
  const m = useWorkbench(),
    { mode } = m,
    r = routes[mode],
    activity = useActivity();
  const [theme, setTheme] = useState(getTheme),
    [search, setSearch] = useState(false),
    [compact, setCompact] = useState(false),
    [seed, setSeed] = useState(""),
    [wireIP, setWireIP] = useState(""),
    [draft, setDraft] = useState<{ text: string; seq: number; home?:boolean; handoff?:HandoffDraft }>(),
    [host, setHost] = useState<HTMLDivElement | null>(null);
  const [shareMask, setShareMask] = useState(() => {
    try {
      return localStorage.getItem("netpulse.shareMask") === "on";
    } catch {
      return false;
    }
  });
  useSharePrivacy(shareMask);
  useEffect(() => {
    try {
      localStorage.setItem("netpulse.shareMask", shareMask ? "on" : "off");
    } catch {}
  }, [shareMask]);
  useEffect(() => {
    let live = true;
    const app = window.go?.main?.App as
      | { StartupPage?: () => Promise<string> }
      | undefined;
    app
      ?.StartupPage?.()
      .then((page) => {
        if (live && page === "netcard") m.setMode("netcard");
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [m.setMode]);
  const replay = useRef<MutationObserver>();
  const replayTimer = useRef<ReturnType<typeof setTimeout>>();
  function cancelReplay() {
    replay.current?.disconnect();
    clearTimeout(replayTimer.current);
    replay.current = undefined;
  }
  useEffect(() => cancelReplay, [mode]);
  const last = useRef({
    page: "environment" as Mode,
    id: "",
    round: 0,
    target: "",
  });
  if (mode !== "ai")
    last.current = {
      page: evidencePage(mode),
      id: mode === "scanner" ? m.scanID : m.matching?.id || "",
      round: m.playedRound || 0,
      target:
        m.matching?.target ||
        (["ping", "mtr"].includes(mode) ? m.config.target : ""),
    };
  const ctx = last.current;
  const [preferredAdapterID, setPreferredAdapterID] = useState("");
  const [treeInterface, setTreeInterface] = useState<number>();
  const openAPIPATree = (index: number) => {
    setTreeInterface(index);
    go("branchTree", "169.254 自动地址排查");
  };
  const [linkSync,setLinkSync] = useState(false);
  const [destination, navigateTab]=useState({tab:"",seq:0});
  useEffect(() => {
    if (mode === "home" && destination.tab === "watchdiag") {
      document.querySelector(".watch-start")?.scrollIntoView({block:"start"});
    }
  }, [mode,destination]);
  const [recoveryOrigin, setRecoveryOrigin] = useState<RecoveryOrigin>();
  const [returnPage, setReturnPage] = useState<{page: Mode; tab: string}>({page: "home", tab: ""});
  // Keep the camera observer attached to the existing Go stream across navigation.
  const [keepCamera,setKeepCamera]=useState(false);
  useEffect(()=>{const change=(ev:Event)=>setKeepCamera(Boolean((ev as CustomEvent).detail));window.addEventListener("netpulse-wall-active",change);return ()=>window.removeEventListener("netpulse-wall-active",change);},[]);
  const cameraDestination=useRef(destination);
  if(mode==="cctv"){cameraDestination.current=destination;}
  const standalone = mode === "recovery" || mode === "branchTree";
  useEffect(() => {
    if (mode !== "recovery") setRecoveryOrigin(undefined);
  }, [mode]);
  function go(k: Mode, tab="", sessionID?:string) {
    void m.setMode(k, () => {
      if ((k === "recovery" || k === "branchTree") && !standalone) {
        setReturnPage({page: mode, tab: destination.tab});
      }
      if(k==="lanlink")setLinkSync(!!tab);
      navigateTab(v=>({tab,seq:v.seq+1}));
      if(sessionID && api) void api.GetSession(sessionID).then(s=>{m.setSelected(undefined);m.setSession(s);}).catch(e=>m.notify(String(e)));
      m.setAssistantOpen(false);
      setCompact(false);
      setSearch(false);
    });
  }
  useEffect(() => {
    function receive(e: Event) {
      const dest = (e as CustomEvent<string>).detail;
      if (dest === "camera") go("cctv", "batch");
      if (dest === "recovery") go("recovery");
      if (dest === "monitor") go("monitor");
    }
    function handoff(e:Event) {
      const result = (e as CustomEvent<HandoffDraft>).detail;
      if (!result || typeof result.plain !== "string") return;
      setDraft({text: shareMask ? result.masked : result.plain, seq: Date.now(), handoff: result});
      go("ai");
    }
    window.addEventListener(AI_HANDOFF_EVENT,handoff);
    window.addEventListener("netpulse-device-transfer", receive);
    return () => {window.removeEventListener("netpulse-device-transfer", receive);window.removeEventListener(AI_HANDOFF_EVENT,handoff)};
  });
  async function analyze() {
    try {
      if (!assistant) throw Error("桌面后端尚未连接");
      const packet = await pagePacket(ctx.page, ctx.id, ctx.round, assistant);
      const json = /```json\n([\s\S]+?)\n```/.exec(packet)?.[1];
      const summaryText = json && summarizeReadings(JSON.parse(json));
      if (!summaryText) { m.notify("当前页没有可带入的实测数据，请先完成一次检查。"); return; }
      askHandoff({moduleName: routes[mode].title, summaryText});
    } catch (error) {
      m.notify(String(error));
    }
  }
  async function copyPacket() {
    try {
      if (!assistant) throw Error("桌面后端尚未连接");
      await navigator.clipboard.writeText(
        presentedText(await pagePacket(ctx.page, ctx.id, ctx.round, assistant)),
      );
      m.notify("已复制本页诊断包", false);
    } catch (e) {
      m.notify(String(e));
    }
  }
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.isComposing || e.repeat) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        if (document.querySelector("dialog[open]") && !search) return;
        e.preventDefault();
        setSearch((s) => !s);
        return;
      }
      if (
        document.querySelector("dialog[open], [data-row-menu]") ||
        e.defaultPrevented
      )
        return;
      const focus = e.target as HTMLElement;
      if (
        focus.closest(".ai-drawer,textarea,[contenteditable=true]") ||
        e.altKey ||
        e.ctrlKey ||
        e.metaKey
      )
        return;
      if (e.key === "Escape") {
        cancelReplay();
        if (m.assistantOpen) {
          m.setAssistantOpen(false);
          return;
        }
        if (compact) {
          setCompact(false);
          return;
        }
        const stop = document.querySelector<HTMLButtonElement>(
          "[data-probe-stop]:not(:disabled)",
        );
        if (stop) stop.click();
        else if (m.running && m.session?.kind === mode) void m.stop();
        return;
      }
      const re = e.key === "F5";
      if (!re && e.key !== "Enter") return;
      if (
        !re &&
        focus.closest("form,button,select,summary,a,dialog,[role=button]")
      )
        return;
      if (re) e.preventDefault();
      if (mode === "ping" || mode === "mtr") {
        e.preventDefault();
        if (re && m.running) void m.stop().then(() => m.start(undefined, true));
        else if (!m.running) void m.start();
        return;
      }
      const run = document.querySelector<HTMLButtonElement>(
        "[data-probe-start]:not(:disabled)",
      );
      if (run) {
        e.preventDefault();
        run.click();
        return;
      }
      if (re) {
        const stop = document.querySelector<HTMLButtonElement>(
          "[data-probe-stop]:not(:disabled)",
        );
        if (!stop || replay.current) return;
        const root = document.querySelector(".content-inner");
        if (!root) return;
        replay.current = new MutationObserver(() => {
          const next = root.querySelector<HTMLButtonElement>(
            "[data-probe-start]:not(:disabled)",
          );
          if (next && !root.querySelector("[data-probe-stop]")) {
            cancelReplay();
            next.click();
          }
        });
        replay.current.observe(root, {
          subtree: true,
          childList: true,
          attributes: true,
          attributeFilter: ["disabled", "data-probe-start", "data-probe-stop"],
        });
        replayTimer.current = setTimeout(cancelReplay, 12000);
        stop.click();
      }
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  });
  const tool = toolNames[mode as keyof typeof toolNames];
  const cmd =
    (
      {
        printer: "netpulse-cli printer audit",
        office: "netpulse-cli mystery check",
        home: "netpulse-cli -h",
        ai: "netpulse-cli ai-tools",
        capture: "netpulse-cli capture -h",
        switchcli: "netpulse-cli switch ports",
        fiber: "netpulse-cli fiber specs",
        fieldserv: "netpulse-cli serve syslog -h",
        blackbox: "netpulse-cli blackbox events -hours 24",
        wifi:"netpulse-cli wifi scan",
        handover:"netpulse-cli handover -out handover.zip",
        about: "netpulse-cli version",
        cable: "在寻线页选择单个 IP 和探测节拍",
        inventory: "netpulse-cli inventory",
        ports: "netpulse-cli toolbox ports",
        hosts: "netpulse-cli toolbox hosts",
        mac: "netpulse-cli toolbox mac",
        cidr: "netpulse-cli toolbox cidr",
        wol: "在工具页选择目标 MAC 并确认唤醒",
      } as Partial<Record<Mode, string>>
    )[mode] ||
    (mode === "perf" ||
    mode === "traffic" ||
    mode === "cctv" ||
    mode === "radar" ||
    mode === "snmp" ||
    mode === "discovery" ||
    mode === "monitor"
      ? m.operationCommand
      : m.command);
  return (
    <GlossaryContext.Provider value={m.glossary}>
      <div
        className={
          "app-shell" + (compact && mode === "monitor" ? " compact-shell" : "")
        }
      >
        <Sidebar mode={mode} go={go} version={m.version} />
        <main className="workspace">
          <header className="workspace-bar">
            <SiteSelector notify={m.notify} />
            <span className="crumb">
              <Icon name={r.icon} size={16} />
              {groups.find((g) => g.id === r.group)?.title}
              {groups.find(g=>g.id===r.group)?.title !== r.title && " / " + r.title}
            </span>
            <div>
              <button
                aria-label="外发打码"
                title={
                  shareMask
                    ? "恢复显示设备地址"
                    : "隐藏 IP、MAC 和现场底图后截图"
                }
                aria-pressed={shareMask}
                onClick={() => setShareMask((v) => !v)}
              >
                <svg
                  className="eye-indicator"
                  viewBox="0 0 24 24"
                  width="17"
                  height="17"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.6"
                  aria-hidden="true"
                >
                  <path d="M2 12s3.8-7 10-7 10 7 10 7-3.8 7-10 7S2 12 2 12Z" />
                  <circle cx="12" cy="12" r="3" />
                  {shareMask && <path d="M3 3l18 18" />}
                </svg>
                <span className="eye-label">外发打码</span>
              </button>
              <button onClick={() => setSearch(true)} aria-label="全局快搜">
                <Icon name="search" size={16} />
                <kbd>Ctrl K</kbd>
              </button>
              <button
                onClick={() => {
                  const t = theme === "dark" ? "light" : "dark";
                  applyTheme(t);
                  setTheme(t);
                }}
                aria-label={
                  "切换至" + (theme === "dark" ? "户外浅色" : "机房暗色")
                }
              >
                <Icon name={theme === "dark" ? "sun" : "moon"} size={16} />
                {theme === "dark" ? "户外浅色" : "机房暗色"}
              </button>
              {mode !== "ai" && (
                <button
                  className="assistant-trigger"
                  onClick={() => m.setAssistantOpen(!m.assistantOpen)}
                >
                  <Icon name="spark" size={16} /> AI 助手
                </button>
              )}
            </div>
          </header>
          {(mode!=="lanlink"||linkSync)&&!shareMask&&activity.some(t=>t.kind==="drop")&&<DropNotices
             read={readDropNotices}
             decide={DropDecide} open={()=>go("lanlink")}/>}
          <ActiveTaskBar mode={mode} currentID={m.matching?.id} rows={activity} go={go} notify={m.notify} masked={shareMask}/>
          <section className="content">
            <div className="content-inner" key={mode}>
              {r.group === "toolbox" && mode !== "toolbox" && !standalone && (
                <button className="back-tool" onClick={() => go("toolbox")}>
                  ← 返回运维工具箱
                </button>
              )}
              {standalone && <button className="back-tool" onClick={() => go(returnPage.page, returnPage.tab)}>← 返回{routes[returnPage.page].title}</button>}
              {(mode==="printer" || mode==="office") && <button className="back-tool" onClick={()=>go("home")}>← 回首页选症状</button>}
              <div className="page-heading">
                <div>
                  <h1>{r.title}</h1>
                  <p>{r.sub}</p>
                </div>
                <div className="page-tools">
                  {(
                    [
                      "ping",
                      "mtr",
                      "mtu",
                      "size",
                      "sweep",
                      "environment",
                      "history",
                    ] as Mode[]
                  ).includes(mode) && <PageActions model={m} />}
                  {!standalone && ["ping","mtr","mtu","size","sweep","environment","history","netcard","monitor","scanner","discovery","inventory","matrix","topology","baseline","radar","snmp","blame","cable","ports","traffic"].includes(mode) && (
                    <>
                      <button
                        title="复制标准诊断包（Markdown）"
                        onClick={() => void copyPacket()}
                      >
                        <Icon name="copy" size={14} />
                        诊断包
                      </button>
                      <button onClick={analyze}>
                        <Icon name="spark" size={14} />交给 AI 分析
                      </button>
                    </>
                  )}
                </div>
              </div>
              <GroupTabs mode={mode} go={go} />
              <Notices model={m} />
              {[
                "ping",
                "mtr",
                "size",
                "mtu",
                "sweep",
                "scanner",
                "discovery",
                "monitor",
              ].includes(mode) &&
                !compact && (
                  <ShareActions
                    mode={mode}
                    title={r.title}
                    session={mode === "mtr" ? m.mtrView : m.matching}
                    scanID={m.scanID}
                    masked={shareMask}
                    notify={m.notify}
                  />
                )}
              {["scanner","capture","radar","traffic"].includes(mode) && <DriverLinks scanner={mode==="scanner"}/>} 
              {mode!=="netcard" && <RemoteGuard revision={0} refresh={async()=>{}}/>}
              {mode!=="home" && <SentinelNotice open={()=>go("home")}/>}
              {mode==="home" && destination.tab==="watchdiag" && <>
                <button className="back-tool watch-start" aria-label="返回首页工具" onClick={()=>go("home")}>← 返回首页工具</button>
                <WatchDiag masked={shareMask}/>
              </>}
              {mode === "home" && (
                <div className="home-workspace" hidden={destination.tab==="watchdiag"}>
                <Home
                  heal={<HealPanel/>}
                  preferredAdapterID={preferredAdapterID} openAPIPATree={openAPIPATree}
                  askAgent={text=>{setDraft({text,seq:Date.now(),home:true});go("ai")}}
                  env={m.environment}
                  go={go}
                  masked={shareMask}
                  onProbe={(s) => {
                    go("ping");
                    void m.start(s);
                  }}
                  history={m.history}
                  historyBusy={m.historyBusy}
                  historyError={m.historyError}
                  load={m.loadHistory}
                  active={activity.length}
                />
                </div>
              )}

              <Suspense fallback={<p role="status">正在打开本机工具…</p>}>
              {mode==="fiber" && <FiberPage analyze={analyze} masked={shareMask} notify={m.notify}/>}
              {mode==="printer" && <PrinterPage masked={shareMask}/>}
              {mode==="office" && <OfficePage/>}
              {(mode==="inventory" || mode==="matrix") && <TimelinePanel/>}
              {mode==="radar" && <DHCPPanel/>}
              {mode==="blame" && <button onClick={()=>go("monitor","ghost")}>偶发掉线？打开四点丢包取证</button>}
              {mode === "ai" && <div ref={setHost} id="ai-host" />}
              {["ping", "mtr"].includes(mode) && <ProbePage model={m} />}
              {["ping","mtr","mtu","size","sweep"].includes(mode) && m.matching?.stats.sent ? <AskAIButton
                moduleName={routes[mode].title} summaryText={[
                  "采样 "+m.matching.stats.sent+" 次 · 响应 "+m.matching.stats.received+" 次",
                  "丢包 "+m.matching.stats.lossPercent+"% · 平均延迟 "+m.matching.stats.avgMs+" ms",
                  m.matching.hops?.length ? "逐跳 "+m.matching.hops.length+" 跳" : "",
                  ...m.matching.sizeResults?.map(row=>"包长 "+row.size+" 字节 · 丢包 "+row.stats.lossPercent+"% · 平均延迟 "+row.stats.avgMs+" ms")||[],
                  m.matching.mtuResult ? "MTU "+m.matching.mtuResult.mtu+" · "+(m.matching.mtuResult.verified?"实测验证":"未完成验证") : "",
                ].filter(Boolean).join("\n")}/> : null}
              {["mtu", "size", "sweep"].includes(mode) && (
                <ProbeOperations model={m} />
              )}
              {((mode === "monitor" && !compact) || mode === "blackbox") && (
                <Fragment key={mode === "monitor" ? destination.seq : "blackbox"}>
                  <GhostPanel
                    expanded={mode === "monitor" && destination.tab === "ghost"}
                    masked={shareMask}
                    gateway={m.environment?.preferredLink?.gateway || ""}
                  />
                  {mode === "monitor" && (
                    <WatchDiag segment visible={destination.tab === "segments"} masked={shareMask} />
                  )}
                </Fragment>
              )}
              {mode === "monitor" && (
                <MonitorPage
                  command={m.setOperationCommand}
                  compact={compact}
                  changeCompact={setCompact}
                  seed={seed}
                />
              )}
              {(mode === "scanner" ||
                mode === "discovery" ||
                mode === "inventory") && (
                <AssetPage
                  section={mode}
                  openCamera={()=>go("cctv","wall")}
                  id={m.scanID}
                  setID={m.setScanID}
                  command={m.setOperationCommand}
                  jump={(v) => {
                    m.setNicDraft(v);
                    go("netcard");
                  }}
                />
              )}
              
              {(mode === "remote" ||
                mode === "morse" ||
                mode === "selfcheck" ||
                mode === "playbook" || mode === "branchTree") && (
                <FieldKit key={mode} mode={mode} initialTree={mode === "branchTree" ? destination.tab : ""} initialIndex={destination.tab === "169.254 自动地址排查" ? treeInterface : undefined} openTreeLink={name => go("lanlink", name)} masked={shareMask} openSelfcheck={()=>go("selfcheck")} openHandover={()=>go("handover")} />
              )}
              {mode === "matrix" && <MatrixPage analyze={analyze} />}
              {mode === "baseline" && <BaselinePage />}
              {mode === "inventory" && <button onClick={()=>go("handover")}>进入现场交付</button>}
              {mode === "handover" && <HandoverPage masked={shareMask} go={go}/>}
              {mode === "wifi" && <WirelessPage masked={shareMask}/>}
              {(mode==="ports"||mode==="traffic")&&<SessionPanel masked={shareMask}/>}

              {(mode==="snmp"||mode==="switchcli")&&<TracePanel/>}
              {mode==="switchcli"&&<AuditPanel/>}
              {mode==="ping" && ["http","dns"].includes(m.config.protocol)&&<><DNSPanel seed={m.config.protocol==="dns"?(m.config.dnsName||""):""}/><CertificatePanel seed={m.config.protocol==="http"?m.config.target:""}/></>}
              {mode === "ports" && <FirewallPanel masked={shareMask}/>}
              {mode === "topology" && <TopologyPage />}
              {mode === "ipam" && (
                <IPAMPage
                  wire={(ip) => {
                    setWireIP(ip);
                    go("cable");
                  }}
                  notify={m.notify}
                  ping={(ip) => {
                    go("ping");
                    m.setSelected(undefined);
                    m.setConfig((c) => ({
                      ...c,
                      target: ip,
                      protocol: "icmp",
                    }));
                  }}
                />
              )}
              {(mode === "radar" || mode === "snmp") && (
                <FieldAudit
                  key={mode}
                  mode={mode}
                  command={m.setOperationCommand}
                />
              )}
              {(mode === "perf" || mode === "traffic") && (
                <Suspense fallback={<p role="status">正在加载本地诊断工具…</p>}>
                  <NetworkTool preferred={m.environment?.preferredLink?.source} destination={destination} masked={shareMask} openNetcard={()=>go("netcard")}
                    openRecovery={origin => {
                      go("recovery");
                      setReturnPage({page: "cctv", tab: "batch"});
                      setRecoveryOrigin(origin);
                    }}
                    key={mode}
                    mode={mode}
                    command={m.setOperationCommand}
                  />
                </Suspense>
              )}
              {mode === "recovery" && <Suspense fallback={<p role="status">正在打开忘记密码…</p>}><CameraRecovery origin={recoveryOrigin} /></Suspense>}
              {mode === "cable" && <CableLocator seed={wireIP} />}
              {mode === "blame" && <BlamePage notify={m.notify} />}
              {mode === "capture" && <CapturePage />}
              {mode === "switchcli" && <SwitchPage notify={m.notify} />}
              {mode === "lanlink" && <LanLinkPanel sync={linkSync} onSync={setLinkSync} initialTree={destination.tab} masked={shareMask}/>}
              {mode === "fieldserv" && <FieldServices />}
              {mode === "blackbox" && <Blackbox />}
              {mode === "about" && <About version={m.version} />}
              {mode === "toolbox" && <ToolHub go={go} />}
              {mode === "netcard" && (
                <NetcardPage masked={shareMask} preferredAdapterID={preferredAdapterID}
                  onAdapterPicked={setPreferredAdapterID} openTree={openAPIPATree}
                  prefill={m.nicDraft}
                  consume={() => m.setNicDraft(undefined)}
                />
              )}
              {tool && <ToolboxPage tool={tool} selectedMAC={m.wakeMAC} />}
              {mode === "environment" && (
                <EnvironmentView
                  environment={m.environment}
                  loading={m.envBusy}
                />
              )}
              {mode === "history" && <HistoryPage model={m} />}
              </Suspense>
            </div>
          {(mode==="cctv"||keepCamera)&&<div className="content-inner" hidden={mode!=="cctv"}><Suspense fallback={<p role="status">正在加载本地诊断工具…</p>}>
                  <NetworkTool destination={cameraDestination.current} masked={shareMask} openNetcard={()=>go("netcard")}
                    openRecovery={origin => {
                      go("recovery");
                      setReturnPage({page: "cctv", tab: "batch"});
                      setRecoveryOrigin(origin);
                    }}
                    
                    mode="cctv"
                    command={m.setOperationCommand}
                  />
                </Suspense></div>}
          </section>
        </main>
        <StatusBar masked={shareMask}
          env={m.environment}
          rows={activity}
          command={cmd}
          notify={m.notify}
        />
        {search && <CommandSearch close={() => setSearch(false)} go={go} />}
        <TableLinks
          action={(page, ip, mac) => {
            if (page === "ai") {
              setDraft({
                text:
                  "请帮我分析这个设备 " + [ip, mac].filter(Boolean).join(" / "),
                seq: Date.now(),
              });
              m.setAssistantOpen(true);
              return;
            }
            if (page === "cable") setWireIP(ip);
            if (page === "monitor") setSeed(ip);
            if (page === "wol") m.setWakeMAC(mac);
            if (ip && ["ping", "mtr"].includes(page)) {
              m.setSelected(undefined);
              m.setConfig((c) => ({ ...c, target: ip, protocol: "icmp" }));
            }
            go(page);
          }}
        />
        <Assistant
          full={mode === "ai"}
          host={host}
          draft={draft}
          masked={shareMask}
          open={mode === "ai" || m.assistantOpen}
          setOpen={m.setAssistantOpen}
          trigger={m.aiTrigger}
          {...ctx}
          jump={(p, id) => {
            go(p);
            if (p === "scanner") {
              if (id) m.setScanID(id);
            } else if (id && api)
              void api
                .GetSession(id)
                .then(m.setSelected)
                .catch((e) => m.notify(String(e)));
          }}
          fill={(page, target, protocol, port) => {
            go(page);
            m.setSelected(undefined);
            m.setPrefill({ page, target });
            if (page === "monitor") setSeed(target);
            if (page === "ping" || page === "mtr")
              m.setConfig((c) => ({
                ...c,
                target,
                protocol,
                port:
                  port ||
                  (protocol === "dns" ? 53 : protocol === "udp" ? 7 : 80),
              }));
          }}
        />
      </div>
    </GlossaryContext.Provider>
  );
}
