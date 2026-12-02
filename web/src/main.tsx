import SessionBench from "./SessionBench";
import type {SwitchLink,SwitchProposal} from "./aiSwitch";
import CameraRecovery, {recoveryNetworkKey} from "./CameraRecovery";
import QrImage from "./QrImage";
import RootPanel from "./RootPanel";
import LanLink from "./LanLink";
import BranchTree from "./BranchTree";
import { useCallback, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Activity,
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
import SpeedMeasure from "./SpeedMeasure";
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
import { Handoff } from "./Handoff";
import { message, request } from "./api";
import { selectFieldAdapter } from "./field";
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
const labels = ["现场诊断", "无线与扫描", "交换机 / 监控", "工具与交接"];
const icons = [Activity, ChartNoAxesColumnIncreasing, NetworkIcon, Wrench];
function App() {
  const [editingPlaybook, setEditingPlaybook] = useState(false);
  const [page, setPage] = useState(0),
    [switchTab, setSwitchTab] = useState(0),
    [tool, setTool] = useState(0),
    [diagnosticTab, setDiagnosticTab] = useState(0),
    [lossTab, setLossTab] = useState(0),
    [layerEntry, setLayerEntry] = useState(0),
    [batchInput, setBatchInput] = useState(""),
    [cameraImport, setCameraImport] = useState<Device[]>([]),
    [wirelessTab, setWirelessTab] = useState(0),
    [switchGroup, setSwitchGroup] = useState(0),
    [fabricTab, setFabricTab] = useState(0),
    [cameraTab, setCameraTab] = useState(0),
    [switchLink,setSwitchLink]=useState<SwitchLink>(),
    [switchProposal,setSwitchProposal]=useState<SwitchProposal>(),
    [recoveryCandidates,setRecoveryCandidates] = useState<{network:string;devices:Device[]}>(),
    [toolSub, setToolSub] = useState(0),
    [aiQuestion, setAiQuestion] = useState(""),
    [transferPlaybook,setTransferPlaybook]=useState(""),
    [jumpTarget, setJumpTarget] = useState(""),
    [focusIP,setFocusIP] = useState(""),
    [light, setLight] = useState(pref("theme") === "light"),
    [mask, setMask] = useState(pref("mask") === "true");
  const [network, setNetwork] = useState<Network>({ interfaces: [], dns: [] }),
    [chosen, setChosen] = useState(""),
    [project, setProject] = useState<Project | null>(null),
    [reports, setReports] = useState<Report[]>([]),
    [error, setError] = useState("");
  async function refresh() {
    setError("");
    try {
      const raw = window.NetPulseNative?.getNetwork?.();
      const links = raw ? (JSON.parse(raw) as Network | null) : null;
      setNetwork(links && Array.isArray(links.interfaces) && Array.isArray(links.dns)
        ? links : await request<Network>("interfaces"));
    } catch (e) {
      setError(message(e));
    }
  }
  async function load() {
    await refresh();
    try {
      setProject(await request<Project>("project"));
    } catch (e) {
      setError(message(e));
    }
  }
  useEffect(() => {
    void load();
    const fn = (e: Event) => setError(String((e as CustomEvent).detail));
    const networkChanged = () => { void refresh(); };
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
  const linkKey = JSON.stringify([adapter?.name, adapter?.ip, adapter?.gateway, adapter?.dns ?? network.dns]);
  const log = useCallback(
    (title: string, text: string, publicText: string) =>
      setReports((r) => [
        ...r.slice(-11),
        { title, text, publicText, at: time() },
      ]),
    [],
  );
  const save = (p: Project, imported: boolean) => {
    setProject(p);
    if (imported) { setReports([]); setBatchInput(""); setCameraImport([]); setRecoveryCandidates(undefined); }
  };
  function nav(i: number) {
    setPage(i);
    window.scrollTo(0, 0);
  }
  const siteId = project ? project.id || "legacy." + project.name : undefined;
  const layerKey = project ? "diag." + JSON.stringify([siteId, project.createdAt || ""]) : undefined;
  function openLayer() { setJumpTarget(""); setLayerEntry(v => v + 1); setDiagnosticTab(0); nav(0); }
  function openLoss(tab: number) { setLossTab(tab); setDiagnosticTab(2); nav(0); }
  const assist = (mode: "ai" | "playbook" | "recovery" | "handover") =>
    <Assist key={siteId} mode={mode} masked={mask} reports={reports} siteId={siteId} openTool={openTool} initialQuestion={aiQuestion} switchLink={switchLink}
      onSwitchProposal={proposal=>{setSwitchProposal(proposal);setSwitchGroup(0);setSwitchTab(0);nav(2);}} />;
  function openRecovery(devices: Device[]) { setRecoveryCandidates({network:recoveryNetworkKey(adapter),devices});setSwitchGroup(2);setCameraTab(1);nav(2); }
  function openCamera() { setSwitchGroup(2); setCameraTab(0); nav(2); }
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
  function goTool(index: number) { setTool(index); setToolSub(0); }
  const fabric = (mode: "topology" | "baseline" | "trace" | "audit") =>
    <Fabric key={mode === "topology" ? siteId + JSON.stringify(network.interfaces) : siteId} mode={mode} siteId={siteId} masked={mask} onJump={jump} focusIP={mode==="topology"?focusIP:undefined} />;
  return (
    <div className={editingPlaybook ? "playbook-workspace-editing" : undefined}>
      <header>
        <div className="topbar">
          <div className="brand" aria-label="NetPulse Mobile">
            <div className="brand-icon">
              <Activity size={23} strokeWidth={2.4} />
            </div>
            <div>
              <b>NetPulse</b>
              <span>MOBILE</span>
            </div>
          </div>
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
      </header>
      <main>
        <div className="page-head">
          <div>
            <div className="site">
              <MapPin size={14} />
              {mask ? "现场已打码" : project?.name || "当前现场"}
            </div>
            <h1>{labels[page]}</h1>
          </div>
          <span className="mode-tag">
            <i />
            {light ? "户外模式" : "机房模式"}
          </span>
        </div>
        {error && (
          <Notice>
            {mask ? "操作未完成，请重试。" : error}
            <button onClick={() => void load()}>重试连接</button>
          </Notice>
        )}
        <RunningWork onOpen={group => {
          if (group === "batch" || group === "ghost") openLoss(group === "batch" ? 1 : 0);
          else if (group === "share") { goTool(3); nav(3); }
          else if (group === "morse") { goTool(0); nav(3); }
          else { setDiagnosticTab(group === "lan" ? 1 : 2); nav(0); }
        }} />
        <div className="workspace-tools">
        {page === 0 ? <>
          <div className="buttons symptom-quick" aria-label="按症状排查">
            <button onClick={openLayer}>网页打不开</button>
            <button onClick={openCamera}>摄像头没画面</button>
            <button onClick={() => openLoss(0)}>网络一阵一阵卡</button>
          </div>
          <Tabs labels={["甩锅与寻线","测速与外网","幽灵丢包与黑匣子"]} value={diagnosticTab} onChange={setDiagnosticTab}/>
          {diagnosticTab === 0
            ? <Diagnostics key={layerKey + linkKey + ":" + jumpTarget + ":" + layerEntry} layerKey={layerKey} startLayer={layerEntry > 0} initialTarget={jumpTarget} network={network} nic={adapter} choose={setChosen}
                refresh={refresh} masked={mask} log={log} openCamera={openCamera} />
            : diagnosticTab === 1 ? <SpeedMeasure masked={mask}/> : <>
                <Tabs labels={["4 点幽灵丢包", "批量长 Ping"]} value={lossTab} onChange={setLossTab}/>
                {lossTab === 0 ? <Blackbox masked={mask}/> : <BatchPing masked={mask} input={batchInput} onInput={setBatchInput}/>}
              </>}
        </> : page === 1 ? <>
          <Tabs labels={["Wi-Fi 与扫描","网络拓扑图","变动时光机"]} value={wirelessTab} onChange={setWirelessTab}/>
          {wirelessTab === 0 ? <Wireless key={siteId} masked={mask} adapter={adapter} log={log} onProbe={(ip) => jump("probe", ip)}
              onBatch={(devices) => { setBatchInput(devices.map(d => d.ip).join("\n")); openLoss(1); }}
              onRecovery={openRecovery} onCameras={(devices) => { setCameraImport(devices); openCamera(); }}/> : fabric(wirelessTab === 1 ? "topology" : "baseline")}
        </> : page === 2 ? <>
          <Tabs labels={["串口与 SSH","SNMP 面板与溯源","监控墙与救砖"]} value={switchGroup} onChange={setSwitchGroup}/>
          {switchGroup === 0 ? null
           : switchGroup === 1 ? <><Tabs labels={["交换机端口","查设备接在哪"]} value={fabricTab} onChange={setFabricTab}/>
             {fabric(fabricTab === 0 ? "audit" : "trace")}</>
           : <><Tabs labels={["监控施工台","摄像头恢复向导"]} value={cameraTab} onChange={setCameraTab}/>
              {cameraTab === 0 ? <Cctv siteId={siteId} adapter={adapter} mask={mask} log={log} incoming={cameraImport} onRecovery={openRecovery} onImported={() => setCameraImport([])}/> : <CameraRecovery adapter={adapter} incoming={recoveryCandidates?.network===recoveryNetworkKey(adapter) ? recoveryCandidates.devices : []} masked={mask}/>}</>}
        </> : <>
          <div className="tool-entries"><Tabs labels={["6 合 1 小工具","AI 指挥台","安防与光纤","传文件与 SOP","交接与现场图","电脑遥控","跨端直传","设置"]}
            value={tool} onChange={goTool}/></div>
          {tool === 0 ? <><Tabs labels={["现场小工具","识图解二维码","NAT / 宽带会话"]} value={toolSub} onChange={setToolSub}/>{toolSub===0?<FieldTools mode="tools" adapter={adapter} masked={mask}/>:toolSub===1?<QrImage masked={mask}/>:<SessionBench adapter={adapter} site={siteId||"current"} masked={mask}/>}</> :
           tool === 1 ? assist("ai") :
           tool === 2 ? <><Tabs labels={["安防算账","光纤工具"]} value={toolSub} onChange={setToolSub}/>
            {toolSub === 0 ? <Budget masked={mask} log={log}/> : <Fiber masked={mask} log={log}/>}</> :
           tool === 3 ? <><Tabs labels={["临时传文件","排障步骤","分支排障树"]} value={toolSub} onChange={setToolSub}/>
            {toolSub === 0 ? <FieldTools mode="share" adapter={adapter} masked={mask}/> : toolSub === 1 ? assist("playbook") : <BranchTree onEditingChange={setEditingPlaybook} onRoot={()=>goTool(7)} key={siteId} siteId={siteId||"current"} adapter={adapter} onAI={text=>{setAiQuestion(text);goTool(1);}} onComputer={json=>{setTransferPlaybook(json);goTool(6)}}/>}</> :
           tool === 4 ? <><Tabs labels={["现场交接","Excel 台账","现场图"]} value={toolSub} onChange={setToolSub}/>
            {toolSub === 0 ? <Handoff site={project} masked={mask} reports={reports} save={save}/> :
             toolSub === 1 ? assist("handover") : <SiteMap masked={mask} siteId={siteId} onTopology={ip=>{setFocusIP(ip);setWirelessTab(1);nav(1);}}/>}</>  : tool === 5 ? <Remote masked={mask}/> : tool === 7 ? <RootPanel adapter={adapter} masked={mask}/> : mask ? <Notice>关闭外发打码后可交换现场文档。</Notice> : <LanLink adapter={adapter} onSite={site=>save(site,true)} playbook={transferPlaybook}/>}
        </>}
        <div hidden={page!==2||switchGroup!==0}>
          <Switchboard key={siteId} initialTarget={jumpTarget} tab={switchTab} setTab={setSwitchTab}
            siteId={siteId} masked={mask} adapter={adapter} log={log}
            proposal={switchProposal} takeProposal={()=>setSwitchProposal(undefined)} onLink={setSwitchLink}/>
        </div>
        </div>
      </main>
      <nav aria-label="主导航">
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
      </nav>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
