import { AI_HANDOFF_EVENT, clearRecentHandoffs, scrubAIText, type HandoffDraft } from "./aiHandoff";
import version from "../../VERSION?raw";
import { keepFocusedInputVisible } from "./focusInput";
import { APIPAHome } from "./APIPA";
import { apipaTreeName, interfaceScope, type LocalOrigin } from "./apipaModel";
import {activePin,pinContext,type DevicePin} from "./pinnedDevice";
import SessionBench from "./SessionBench";
import type {SwitchLink,SwitchProposal} from "./aiSwitch";
import {useSharedRecoveryXML} from "./SharedRecoveryXML";
import CameraRecovery from "./CameraRecovery";
import QrImage from "./QrImage";
import RootPanel from "./RootPanel";
import LanLink from "./LanLink";
import BranchTree from "./BranchTree";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Activity,
  ArrowLeft,
  GitBranch,
  KeyRound,
  ChartNoAxesColumnIncreasing,
  Eye,
  EyeOff,
  MapPin,
  Moon,
  Network as NetworkIcon,
  Sun,
  Wrench,
} from "lucide-react";
import Assist from "./Assist";
import Fabric from "./Fabric";
import FieldTools from "./FieldTools";
import { WatchDiag } from "./WatchDiag";
import { SpeedTabs, gatewaySpeedTab } from "./SpeedTabs";
import { routeLoadStatus } from "./RouteLoad";
import Blackbox from "./Blackbox";
import BatchPing from "./BatchPing";
import RunningWork from "./RunningWork";
import Diagnostics from "./Diagnostics";
import Wireless from "./Wireless";
import SiteMap from "./SiteMap";
import Remote from "./Remote";
import Cctv from "./Cctv";
import Switchboard from "./Switchboard";
import { Budget, Fiber } from "./Calculators";
import { resetFieldObservations } from "./scanObservation";
import { forgetDraft } from "./Rectifications";
import { Handoff } from "./Handoff";
import { OpenSourceNotice, openSourcePreference } from "./OpenSourceNotice";
import { message, request } from "./api";
import { readFieldNetwork, selectFieldAdapter } from "./field";
import { Notice, Tabs, time } from "./ui";
import type { Device, Network, Project, Report } from "./types";
import "./tokens.css";
import "./layout.css";

function pref(k: string) {
  try {
    return window.NetPulseNative?.getPreference?.(k) || localStorage.getItem(k);
  } catch {
    return "";
  }
}
function persist(k: string, v: string) {
  try {
    window.NetPulseNative?.setPreference?.(k, v);
    localStorage.setItem(k, v);
  } catch {
    /* Theme and masking stay active in memory. */
  }
}
const emptyReports: Report[] = [];
const labels = ["现场诊断", "无线与扫描", "交换机 / 监控", "工具与交接"];
const icons = [Activity, ChartNoAxesColumnIncreasing, NetworkIcon, Wrench];
const taskNames = { "forgot-password": "忘记密码", playbooks: "分支排障树", watchdiag:"一键整网监控诊断", handover:"交接与整改" };
type Task = keyof typeof taskNames;
type DeviceSelection = {context:string;devices:Device[];pinned?:boolean};
function taskFromURL(): Task | null {
  const hash = window.location.hash;
  return hash === "#handover" ? "handover" : hash === "#forgot-password" ? "forgot-password" : hash === "#playbooks" ? "playbooks" : hash === "#watchdiag" ? "watchdiag" : null;
}

function App() {
  useEffect(keepFocusedInputVisible, []);
  useEffect(() => {
    // The native host keeps its loading panel until the first screen commits.
    window.NetPulseNative?.workbenchReady?.();
  }, []);
  const [pin,setPin] = useState<DevicePin>();
  const [sharedXML,dismissSharedXML]=useSharedRecoveryXML();
  const openedShare=useRef("");
  const [task, setTask] = useState<Task | null>(taskFromURL);
  const originScroll = useRef(0);
  const originButton = useRef<HTMLElement | null>(null);
  const backPending = useRef(false);
  const taskTitle = useRef<HTMLHeadingElement>(null);
  const [editingPlaybook, setEditingPlaybook] = useState(false);
  const [page, setPage] = useState(0),
    [switchTab, setSwitchTab] = useState(0),
    [tool, setTool] = useState(0),
    [deliveryTab, openDeliveryTab] = useState(0),
    [diagnosticTab, setDiagnosticTab] = useState(0),
    [speedTab, setSpeedTab] = useState(0),
    [lossTab, setLossTab] = useState(0),
    [layerEntry, setLayerEntry] = useState(0),
    [batchInput, setBatchInput] = useState(""),
    [cameraImport, setCameraImport] = useState<DeviceSelection>(),
    [benchEntry,setBenchEntry] = useState({tab:0}),
    [wirelessTab, setWirelessTab] = useState(0),
    [switchGroup, setSwitchGroup] = useState(0),
    [fabricTab, setFabricTab] = useState(0),
    [switchLink,setSwitchLink]=useState<SwitchLink>(),
    [switchProposal,setSwitchProposal]=useState<SwitchProposal>(),
    [recoveryCandidates,setRecoveryCandidates] = useState<DeviceSelection>(),
    [toolSub, setToolSub] = useState(0),
    [aiHandoff, setAIHandoff] = useState<HandoffDraft>(),
    [transferPlaybook,setTransferPlaybook]=useState(""),
    [jumpTarget, setJumpTarget] = useState(""),
    [focusIP,setFocusIP] = useState(""),
    [light, setLight] = useState(pref("theme") === "light"),
    [mask, setMask] = useState(pref("mask") === "true");
  const [showOpenSourceNotice, setShowOpenSourceNotice] = useState(() => pref(openSourcePreference) !== "seen");
  const dismissOpenSourceNotice = useCallback(() => {
    persist(openSourcePreference, "seen");
    setShowOpenSourceNotice(false);
  }, []);
  const [network, setNetwork] = useState<Network>({ interfaces: [], dns: [] }),
    [chosen, setChosen] = useState(""),
    [project, setProject] = useState<Project | null>(null),
    [reportLog, setReportLog] = useState<{key:string; rows:Report[]}[]>([]),
    [siteGeneration, setSiteGeneration] = useState(0),
    [scanEntry, setScanEntry] = useState(false),
    [error, setError] = useState(""),
    [projectError, setProjectError] = useState(""),
    [networkError, setNetworkError] = useState(""),
    [loadingCore, setLoadingCore] = useState(false);
  const latestNetworkRead = useRef(0);
  const siteRevision = useRef(0);
  const coreReadPending = useRef(false);
  const retryDelay = useRef(2000);
  const refresh = useCallback(async () => {
    const id = ++latestNetworkRead.current;
    try {
      const raw = window.NetPulseNative?.getNetwork?.();
      let snapshot: unknown;
      if (raw) {
        try { snapshot = JSON.parse(raw); }
        catch { throw Error("网卡资料格式不完整，请重新读取网卡。"); }
      } else {
        setNetwork({interfaces:[],dns:[]});
        snapshot = await request<Network>("interfaces");
      }
      const result = readFieldNetwork(snapshot);
      if (latestNetworkRead.current === id) {
        setNetwork(result);
        setNetworkError("");
      }
    } catch (e) {
      if (latestNetworkRead.current === id) {
        setNetwork({interfaces:[],dns:[]});
        setNetworkError("当前网卡未能确认。" + message(e));
      }
    }
  }, []);
  const load = useCallback(async () => {
    if (coreReadPending.current) return;
    coreReadPending.current = true;
    setLoadingCore(true);
    const startRevision = siteRevision.current;
    const readProject = request<Project>("project").then(value => {
      if (startRevision !== siteRevision.current) return;
      setProject(value);
      setProjectError("");
    }, e => { if(startRevision===siteRevision.current) setProjectError(message(e)); });
    try { await Promise.all([refresh(), readProject]); }
    finally { coreReadPending.current = false; setLoadingCore(false); }
  }, [refresh]);
  useEffect(() => {
    if (!projectError && !networkError) {
      retryDelay.current = 2000;
      return;
    }
    if (loadingCore) return;
    const timer = window.setTimeout(() => {
      retryDelay.current = Math.min(30000, retryDelay.current * 2);
      void load();
    }, retryDelay.current);
    return () => clearTimeout(timer);
  }, [projectError, networkError, loadingCore, load]);
  useEffect(() => {
    void load();
    const fn = (e: Event) => setError(String((e as CustomEvent).detail));
    const networkChanged = () => {
      setPin(old=>old && !old.networkId ? {...old,stale:true} : old);
      void refresh();
    };
    window.addEventListener("netpulse-error", fn);
    window.addEventListener("netpulse-network", networkChanged);
    return () => {
      window.removeEventListener("netpulse-error", fn);
      window.removeEventListener("netpulse-network", networkChanged);
    };
  }, []);
  useEffect(() => {
    document.documentElement.dataset.theme = light ? "light" : "dark";
    const legacyLight = document.getElementById("legacy-light-theme");
    if (legacyLight && !window.CSS?.supports?.("color", "var(--ink)")) {
      legacyLight.setAttribute("media", light ? "all" : "not all");
    }
    persist("theme", light ? "light" : "dark");
    const m = document.querySelector("meta[name=theme-color]");
    m?.setAttribute("content", light ? "#f2f4ec" : "#101b1c");
  }, [light]);
  useEffect(() => persist("mask", String(mask)), [mask]);
  const adapter = selectFieldAdapter(network.interfaces, chosen);
  const apipaKey = interfaceScope(adapter, project?.id || project?.name);
  const [apipaOrigin, setAPIPAOrigin] = useState<LocalOrigin>("unknown");
  const [verifiedScope, setVerifiedScope] = useState("");
  const [apipaEntry, setAPIPAEntry] = useState("");
  const [evidenceEntry, showEvidence] = useState(0);
  const localOrigin = verifiedScope === apipaKey ? apipaOrigin : "unknown";
  useEffect(()=>{setAPIPAOrigin("unknown");setVerifiedScope("");},[apipaKey]);
  function confirmOrigin(v:LocalOrigin){setAPIPAOrigin(v);setVerifiedScope(apipaKey);}
  function openAPIPATree(){if(adapter)openTask("playbooks",apipaKey);}
  function openInterfaceEvidence(){setDiagnosticTab(0);nav(0);showEvidence(i=>i+1);}

  const contextKey = pinContext(project?.id || project?.name || "",adapter);
  const currentPin = activePin(pin,contextKey);
  useEffect(()=>{
    setPin(old=>old && old.context!==contextKey ? {...old,stale:true} : old);
    setJumpTarget("");
  },[contextKey]);
  useEffect(()=>{setRecoveryCandidates(undefined); setCameraImport(undefined);},[contextKey]);
  const linkKey = JSON.stringify([contextKey, adapter?.dns ?? network.dns, siteGeneration]);
  const recentLink = useRef(linkKey);
  useLayoutEffect(() => {
    if (recentLink.current === linkKey) return;
    recentLink.current = linkKey;
    clearRecentHandoffs();
    setAIHandoff(undefined);
  }, [linkKey]);
  // Keep recent checks on the site and interface that produced them. A stale
  // asynchronous completion must not enter a replacement site with the same ID.
  const reportKey = JSON.stringify([contextKey,project?.createdAt,siteGeneration]);
  const reports = reportLog.find(v => v.key === reportKey)?.rows || emptyReports;
  const assistReports = useMemo(() => reports.slice(-12),[reports]);
  const log = useCallback((title: string, text: string, publicText: string) => {
    if (siteRevision.current !== siteGeneration) return;
    const row = {title:scrubAIText(title,true),text,publicText:scrubAIText(publicText,true),at:time()};
    setReportLog(old => {
      if (siteRevision.current !== siteGeneration) return old;
      const prior = old.find(v=>v.key===reportKey)?.rows || [];
      return [{key:reportKey,rows:[...prior,row].slice(-100)},...old.filter(v=>v.key!==reportKey)].slice(0,8);
    });
  }, [reportKey, siteGeneration]);
  const save = (p: Project, imported: boolean) => {
    setProject(p);
    setProjectError("");
    if (!imported) return;
    setSiteGeneration(++siteRevision.current);
    resetFieldObservations();
    forgetDraft();
    clearRecentHandoffs();
    setAIHandoff(undefined);
    setSwitchLink(undefined);
    setSwitchProposal(undefined);
    setPin(undefined);
    setJumpTarget("");
    setReportLog([]);
    setBatchInput("");
    setCameraImport(undefined);
    setRecoveryCandidates(undefined);
    setFocusIP("");
    setTransferPlaybook("");
    setVerifiedScope("");
  };
  function nav(i: number, scanner=false) {
    setScanEntry(scanner);
    setPage(i);
    window.scrollTo(0, 0);
  }
  function openTask(name: Task, apipa = "") {
    setAPIPAEntry(apipa);
    if (task === name) return;
    originScroll.current = window.pageYOffset;
    originButton.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    window.history.pushState({ netpulseTask: name }, "", "#" + name);
    setTask(name);
  }
  useEffect(()=>{
    if(!sharedXML || editingPlaybook || openedShare.current===sharedXML.id) return;
    openedShare.current=sharedXML.id;
    if(task!=="forgot-password") setRecoveryCandidates(undefined);
    openTask("forgot-password");
  },[sharedXML,editingPlaybook]);
  function leaveTask() {
    if (task && !backPending.current) {
      backPending.current = true;
      window.history.back();
    }
  }
  useEffect(() => {
    // A link opened directly needs an in-app destination for the first Back press.
    const initial = taskFromURL();
    if (initial && window.history.state?.netpulseTask !== initial) {
      window.history.replaceState(null, "", window.location.pathname + window.location.search);
      window.history.pushState({ netpulseTask: initial }, "", "#" + initial);
    }
  }, []);
  useEffect(() => {
    const editorHandlesBack = () => task === "playbooks" &&
      !window.dispatchEvent(new CustomEvent("netpulse-leave-playbook", { cancelable: true }));
    const onPopState = () => {
      backPending.current = false;
      const next = taskFromURL();
      if (task === next) return;
      if (editorHandlesBack()) {
        window.history.pushState({ netpulseTask: task }, "", "#" + task);
        return;
      }
      if (!task) originScroll.current = window.pageYOffset;
      setTask(next);
      if (!next) window.requestAnimationFrame(() => {
        originButton.current?.focus();
        window.scrollTo(0, originScroll.current);
      });
    };
    const onHardwareBack = (e: Event) => {
      if (showOpenSourceNotice) {
        e.preventDefault();
        dismissOpenSourceNotice();
        return;
      }
      if (!task) return;
      e.preventDefault();
      if (!editorHandlesBack()) leaveTask();
    };
    window.addEventListener("popstate", onPopState);
    window.addEventListener("netpulse-hardware-back", onHardwareBack);
    return () => {
      window.removeEventListener("popstate", onPopState);
      window.removeEventListener("netpulse-hardware-back", onHardwareBack);
    };
  }, [task, showOpenSourceNotice, dismissOpenSourceNotice]);
  useEffect(() => {
    if (task && !showOpenSourceNotice) {
      taskTitle.current?.focus();
      window.scrollTo(0, 0);
    }
  }, [task, showOpenSourceNotice]);
  const siteId = project ? project.id || "legacy." + project.name : undefined;
  const layerKey = project && adapter ? "diag." + JSON.stringify([siteId, project.createdAt || ""]) : undefined;
  function openLayer() { setJumpTarget(""); setLayerEntry(v => v + 1); setDiagnosticTab(0); nav(0); }
  function openLoss(tab: number) { setLossTab(tab); setDiagnosticTab(2); nav(0); }
  const assist = (mode: "ai" | "playbook" | "recovery" | "handover") =>
    <Assist key={siteId+"."+siteGeneration+(mode==="ai"?linkKey:"")} mode={mode} masked={mask} reports={assistReports} siteId={siteId} openTool={openTool} handoffDraft={aiHandoff} switchLink={switchLink}
      onSwitchProposal={proposal=>{setSwitchProposal(proposal);setSwitchGroup(0);setSwitchTab(0);nav(2);}} />;
  function openRecovery(devices: Device[]) {
    setRecoveryCandidates({context:contextKey,devices:devices.length?devices:currentPin?[currentPin]:[],pinned:!devices.length && !!currentPin});
    openTask("forgot-password");
  }
  function openCamera() { setSwitchGroup(2); nav(2); }
  function openTool(id: string) {
    if (id === "camera") return openCamera();
    if (id === "wireless" || id === "topology") { setWirelessTab(id === "wireless" ? 0 : 1); nav(1); }
    else if (id === "switch") { setSwitchGroup(0); setSwitchTab(0); nav(2); }
    else { setJumpTarget(""); setDiagnosticTab(0); nav(0); }
  }
  function jump(kind: "probe" | "console", ip: string) {
    setJumpTarget(ip);
    if (kind === "console") { setSwitchGroup(0); setSwitchTab(0); nav(2); }
    else { setLayerEntry(0); setDiagnosticTab(0); nav(0); }
  }
  function goTool(index: number) {
    if(index===4){openDeliveryTab(0);openTask("handover");return;}
    setTool(index); setToolSub(0);
  }
  function leaveDelivery(index:number,scanner=false) {
    originScroll.current=0;
    originButton.current=null;
    nav(index,scanner);
    leaveTask();
  }
  function openTreeTool(index: number) {
    originScroll.current = 0;
    originButton.current = null;
    goTool(index);
    nav(3);
    leaveTask();
  }
  useEffect(() => {
    function handoff(e:Event) {
      const result=(e as CustomEvent<HandoffDraft>).detail;
      if (result && typeof result.plain === "string") { setAIHandoff(result); openTreeTool(1); }
    }
    window.addEventListener(AI_HANDOFF_EVENT,handoff);
    return () => window.removeEventListener(AI_HANDOFF_EVENT,handoff);
  });
  const fabric = (mode: "topology" | "baseline" | "trace" | "audit") =>
    <Fabric key={mode === "topology" ? siteId + JSON.stringify(network.interfaces) : siteId} mode={mode} siteId={siteId} masked={mask} onJump={jump} focusIP={mode==="topology"?focusIP:undefined} />;
  return (
    <div className={editingPlaybook ? "playbook-workspace-editing" : task ? "task-page" : undefined}>
      <header>
        <div className="topbar">
          {task ? <div className="task-heading">
            <button className="task-back" onClick={leaveTask}><ArrowLeft size={18}/>返回</button>
            <h1 ref={taskTitle} tabIndex={-1}>{taskNames[task]}</h1>
          </div> : <div className="brand" aria-label="NetPulse Mobile">
            <div className="brand-icon">
              <Activity size={23} strokeWidth={2.4} />
            </div>
            <div>
              <b>NetPulse</b>
              <span>MOBILE · {version.trim()}</span>
            </div>
          </div>}
          <div className="header-actions">
            <button
              className={"bare " + (mask ? "on" : "")}
              aria-label={mask ? "关闭外发打码" : "开启外发打码"}
              aria-pressed={mask}
              title="外发打码"
              onClick={() => setMask(!mask)}
            >
              {mask ? <EyeOff /> : <Eye />}
            </button>
            <button
              className="bare"
              aria-label={light ? "切换机房暗色" : "切换户外浅色"}
              title="切换主题"
              onClick={() => setLight(!light)}
            >
              {light ? <Moon /> : <Sun />}
            </button>
          </div>
        </div>
      <RunningWork masked={mask} hideDrop={mask||(!task&&page===3&&tool===6&&toolSub===0)} onOpen={group => {
          if(group==="watchdiag"){openTask("watchdiag");return;}
          if(group==="watchdiag-segment"||group==="overnight"){if(task)leaveTask();openLoss(1);return;}
          if(task)leaveTask();
          if(group==="routeload"){
            const open=(tab:number)=>{setSpeedTab(tab);setDiagnosticTab(1);nav(0);};
            void routeLoadStatus().then(status=>open(status.client.result?.method==="single" ? gatewaySpeedTab : 2),()=>open(2));
            return;
          }
          if(group==="routeload-rx"){setSpeedTab(2);setDiagnosticTab(1);nav(0);return;}
          if(group==="lanbench" || group==="lanbench-rx"){setSpeedTab(0);setDiagnosticTab(1);nav(0);return;}
          if(group==="speed" || group==="lan-server"){setSpeedTab(1);setDiagnosticTab(1);nav(0);return;}
          if(group==="drop"){setTransferPlaybook("");goTool(6);nav(3);return;}
          if(group==="sink"||group==="bench"){setBenchEntry({tab:group==="sink"?1:0});goTool(0);setToolSub(2);nav(3);return;}
          if(group==="capture"){goTool(7);nav(3);return;}
          if(group==="power"||group==="l3"){setWirelessTab(0);nav(1);if(group==="l3")setTimeout(()=>window.dispatchEvent(new Event("netpulse-open-l3")),0);return;}
          if(group==="video"){setSwitchGroup(2);nav(2);return;}
          if (group === "batch" || group === "ghost") openLoss(group === "batch" ? 1 : 0);
          else if (group === "share") { goTool(6); nav(3); requestAnimationFrame(()=>document.getElementById("web-file-share")?.scrollIntoView()); }
          else if (group === "morse") { goTool(0); nav(3); }
          else { setDiagnosticTab(2); nav(0); }
        }} />
      </header>
      <main>
        {pin && !editingPlaybook && <section className="pinned-device" aria-label="固定设备卡">
          <strong>{currentPin ? "固定设备" : "固定设备 · 来自上一个网络"}</strong>
          <small>{mask ? "设备资料已打码" : [pin.adapter,pin.device.ip,pin.device.name || "型号未获取",pin.device.mac || "MAC 未获取",pin.device.serial || "序列号未获取"].join(" · ")}</small>
          {currentPin && !mask && currentPin.ipConflict && <small>地址冲突，IP 探测结果仅归属地址。</small>}
          <button type="button" onClick={()=>setPin(undefined)}>取消固定</button>
        </section>}
        {!task && <div className="page-head">
          <div>
            <div className="site">
              <MapPin size={14} />
              {mask ? "现场已打码" : project?.name || "当前现场"}
            </div>
            <h1>{labels[page]}</h1>
          </div>
          {page===0 && <button type="button" className="np-to-handoff" onClick={()=>goTool(4)}>交接与整改</button>}
          <span className="mode-tag">
            <i />
            {light ? "户外模式" : "机房模式"}
          </span>
        </div>}
        {!task && (error || projectError || networkError) && (
          <Notice>
            {mask ? "操作未完成，请重试。" : error || projectError || networkError}
            <button disabled={loadingCore} onClick={() => { setError(""); void load(); }}>
              {loadingCore ? "正在重新连接…" : "重试连接"}
            </button>
          </Notice>
        )}
        
        {task && <div className="workspace-tools">
          {task === "handover" ? <>
            <Tabs labels={["现场交接","Excel 台账","现场图"]} value={deliveryTab} onChange={openDeliveryTab}/>
            {networkError && <Notice>当前网卡未能确认。<button disabled={loadingCore} onClick={()=>void load()}>重新读取网卡</button></Notice>}
            {projectError && <Notice>现场数据读取失败。<button disabled={loadingCore} onClick={()=>void load()}>重新读取现场</button></Notice>}
            {deliveryTab === 0 ?
              <Handoff key={siteGeneration} adapter={adapter} site={project} masked={mask} reports={reports} save={save}
                scan={()=>{setWirelessTab(0);leaveDelivery(1,true);}} check={()=>{setDiagnosticTab(0);setJumpTarget("");leaveDelivery(0);}}/> :
              deliveryTab === 1 ? assist("handover") :
              <SiteMap masked={mask} siteId={siteId} onTopology={ip=>{setFocusIP(ip);setWirelessTab(1);leaveDelivery(1);}}/>}
          </> : task === "watchdiag" ? <WatchDiag masked={mask} adapter={adapter} siteId={siteId}/> : task === "forgot-password" ?
            <CameraRecovery key={contextKey} sharedXML={sharedXML} dismissSharedXML={dismissSharedXML} adapter={adapter} incoming={recoveryCandidates?.context===contextKey && (!recoveryCandidates.pinned || !!currentPin) ? recoveryCandidates.devices : []} masked={mask}/> :
            <BranchTree initialTreeName={apipaEntry ? apipaTreeName : undefined} apipaStale={!!apipaEntry && apipaEntry!==apipaKey} maskInterface={mask} selectedDevice={currentPin} onEditingChange={setEditingPlaybook} onRoot={()=>openTreeTool(7)}
              key={siteId} siteId={siteId||"current"} adapter={adapter}
              onComputer={json=>{setTransferPlaybook(json);openTreeTool(6);setToolSub(1);}}/>}
        </div>}
        <div className={task ? undefined : "workspace-tools"} hidden={task !== null}>
        {page === 0 ? <>
          <APIPAHome adapter={adapter} masked={mask} origin={localOrigin} onTree={openAPIPATree} onEvidence={openInterfaceEvidence}/>
          <div className="task-shortcuts" aria-label="常用入口">
            <button onClick={()=>openRecovery([])}><KeyRound size={18}/><span>忘记密码</span></button>
            <button onClick={()=>openTask("playbooks")}><GitBranch size={18}/><span>分支排障树</span></button>
            <button aria-label="一键整网监控诊断" onClick={()=>openTask("watchdiag")}><NetworkIcon size={18}/><span><span>一键整网</span><span>监控诊断</span></span></button>
          </div>
          <div className="buttons symptom-quick" aria-label="按症状排查">
            <button onClick={openLayer}>网页打不开</button>
            <button onClick={openCamera}>摄像头没画面</button>
            <button onClick={() => openLoss(0)}>网络一阵一阵卡</button>
          </div>
          <Tabs labels={["定位与寻线","测速与外网","幽灵丢包与黑匣子"]} value={diagnosticTab} onChange={setDiagnosticTab}/>
          {diagnosticTab === 0
            ? <Diagnostics pinnedTarget={currentPin?.ip} pinConflict={currentPin?.ipConflict} apipaOrigin={localOrigin} onAPIPAOrigin={confirmOrigin} onAPIPATree={openAPIPATree} evidenceEntry={evidenceEntry} key={layerKey + linkKey + ":" + (jumpTarget || currentPin?.ip || "") + ":" + layerEntry} layerKey={layerKey} networkScope={linkKey} startLayer={layerEntry > 0} initialTarget={jumpTarget || (!mask && !layerEntry ? currentPin?.ip : "") || ""} network={network} nic={adapter} choose={setChosen}
                refresh={refresh} masked={mask} log={log} openCamera={openCamera} />
            : diagnosticTab === 1 ? <SpeedTabs masked={mask} preferred={adapter?.ip} tab={speedTab} change={setSpeedTab}/> : <>
                <Tabs labels={["4 点幽灵丢包", "批量长 Ping"]} value={lossTab} onChange={setLossTab}/>
                {lossTab === 0 ? <Blackbox masked={mask}/> : <><BatchPing masked={mask} input={batchInput} onInput={setBatchInput}/><WatchDiag segment masked={mask} adapter={adapter} siteId={siteId}/></>}
              </>}
        </> : page === 1 ? <>
          <Tabs labels={["Wi-Fi 与扫描","网络拓扑图","变动时光机"]} value={wirelessTab} onChange={setWirelessTab}/>
          {wirelessTab === 0 ? <Wireless startScanner={scanEntry} onPin={d=>{if(siteId && adapter)setPin({context:contextKey,adapter:adapter.name,networkId:adapter.networkId,device:d,stale:false});}} siteId={siteId} key={siteId} masked={mask} adapter={adapter} log={log} onProbe={(ip) => jump("probe", ip)}
              onBatch={(devices) => { setBatchInput(devices.map(d => d.ip).join("\n")); openLoss(1); }}
              onRecovery={openRecovery} onCameras={(devices) => { setCameraImport({context:contextKey,devices}); openCamera(); }}/> : fabric(wirelessTab === 1 ? "topology" : "baseline")}
        </> : page === 2 ? <>
          <Tabs labels={["串口与 SSH","SNMP 面板与溯源","监控墙与救砖"]} value={switchGroup} onChange={setSwitchGroup}/>
          {switchGroup === 0 ? null
           : switchGroup === 1 ? <><Tabs labels={["交换机端口","查设备接在哪"]} value={fabricTab} onChange={setFabricTab}/>
             {fabric(fabricTab === 0 ? "audit" : "trace")}</>
           : <><Cctv key={contextKey} pinned={mask?undefined:currentPin} siteId={siteId} adapter={adapter} mask={mask} log={log} incoming={cameraImport?.context===contextKey?cameraImport.devices:undefined} onRecovery={openRecovery} onImported={() => setCameraImport(undefined)}/></>}
        </> : <>
          <div className="tool-entries"><Tabs labels={["6 合 1 小工具","AI 指挥台","安防与光纤","排障步骤","交接与现场图","电脑遥控","跨端直传","设置"]}
            value={tool} onChange={goTool}/></div>
          {tool === 0 ? <><Tabs labels={["现场小工具","识图解二维码","NAT / 宽带会话"]} value={toolSub} onChange={setToolSub}/>{toolSub===0?<FieldTools mode="tools" adapter={adapter} masked={mask}/>:toolSub===1?<QrImage masked={mask}/>:<SessionBench entry={benchEntry} adapter={adapter} site={siteId||"current"} masked={mask}/>}</> :
           tool === 1 ? assist("ai") :
           tool === 2 ? <><Tabs labels={["安防算账","光纤工具"]} value={toolSub} onChange={setToolSub}/>
            {toolSub === 0 ? <Budget masked={mask} log={log}/> : <Fiber masked={mask} log={log}/>}</> :
           tool === 3 ? assist("playbook") :
           tool === 5 ? <Remote masked={mask}/> : tool === 7 ? <RootPanel adapter={adapter} masked={mask}/> : mask ? <Notice>关闭外发打码后可交换现场文档。</Notice> : <LanLink section={toolSub} onSection={setToolSub} openRecovery={()=>openTask("forgot-password")} adapter={adapter} onSite={site=>save(site,true)} playbook={transferPlaybook}/>}
        </>}
        <div hidden={page!==2||switchGroup!==0}>
          <Switchboard key={siteId+"."+siteGeneration} initialTarget={jumpTarget} tab={switchTab} setTab={setSwitchTab}
            siteId={siteId} masked={mask} adapter={adapter} log={log}
            proposal={switchProposal} takeProposal={()=>setSwitchProposal(undefined)} onLink={setSwitchLink}/>
        </div>
        </div>
      </main>
      {!task && <nav aria-label="主导航">
        <div>
          {labels.map((name, i) => {
            const Icon = icons[i];
            return (
              <button
                key={name}
                aria-current={i === page ? "page" : undefined}
                onClick={() => { if (i === 0) setJumpTarget(""); nav(i); }}
              >
                <Icon size={21} />
                <span>{name}</span>
              </button>
            );
          })}
        </div>
      </nav>}
      {showOpenSourceNotice && <OpenSourceNotice dismiss={dismissOpenSourceNotice} />}
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
