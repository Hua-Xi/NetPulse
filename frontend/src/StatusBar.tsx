import {activityText,useTaskControls} from "./activityDisplay";
import { presentedText } from "./sharePrivacy";
import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import type { Environment, Mode } from "./types";
import { Dialog } from "./Dialog";
import { Icon } from "./Icon";
import { SentinelToggle } from "./Netcard";
import { routes } from "./navigation";
export type Activity = { id: string; kind: string; target: string; startedAt?:number; progress?:string };
import {VoiceToggle} from "./VoiceToggle";
export function useActivity() {
  const [rows, set] = useState<Activity[]>([]);
  useEffect(() => {
    if (!window.go?.main?.App) return;
    let live = true,
      t = 0;
    async function poll() {
      try {
        const v = await api.UIActivity();
        if (live) set(v || []);
      } catch {
      } finally {
        if (live) t = window.setTimeout(poll, 1000);
      }
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, []);
  return rows;
}
export function StatusBar({
  masked,
  env,
  rows,
  command,
  notify,
}: {
  masked: boolean;
  env?: Environment;
  rows: Activity[];
  command: string;
  notify: (s: string, error?: boolean) => void;
}) {
  const [opened, open] = useState(false),
    [showCmd, cmd] = useState(false);
  const nic = env?.preferredLink;
  return (
    <footer className="global-status">
      <span className="ready-status">
        <i />
        离线就绪
      </span>
      <span title="本机主机名">{masked ? "本机" : env?.hostname || "主机待检测"}</span>
      <span className="active-nic" title={nic?.name}>
        {nic?.name || "网卡待检测"}
        {nic?.speed ? " · " + nic.speed + " Mbps" : ""}
      </span>
      <button className="status-tasks" onClick={() => open(true)}>
        <Icon name="pulse" size={14} />
        {rows.length} 个任务
      </button>
      <button aria-expanded={showCmd} onClick={() => cmd(!showCmd)}>
        <Icon name="terminal" size={14} />
        命令预览
      </button>
      <VoiceToggle/><SentinelToggle />
      {showCmd && (
        <div className="command-pop">
          <code>{command || "等待填写本页参数"}</code>
          <button
            onClick={() =>
              void navigator.clipboard
                .writeText(presentedText(command))
                .then(() => notify("已复制命令", false))
                .catch((e) => notify(String(e)))
            }
          >
            复制
          </button>
          <button aria-label="关闭命令预览" onClick={() => cmd(false)}>
            ×
          </button>
        </div>
      )}
      {opened && (
        <Dialog title="后台运行任务" close={() => open(false)}>
          {rows.length ? (
            rows.map((r) => (
              <div className="task-line" key={r.kind + r.id}>
                <span>
                  <strong>
                    {routes[r.kind as keyof typeof routes]?.title || r.kind}
                  </strong>
                  <small>{masked?"目标已打码":r.target}</small>
                </span>
                <button onClick={() => void stopTask(r,notify)}>停止</button>
              </div>
            ))
          ) : (
            <p>当前没有运行中的任务。</p>
          )}
        </Dialog>
      )}
    </footer>
  );
}

async function stopTask(r: Activity,notify:(s:string,error?:boolean)=>void) {
    try {
      switch (r.kind) {
        case "overnight":await api.SentinelStop();break;
        case "watchdiag":
        case "watchdiag-segment":
          await api.WatchDiagStop();
          break;
        case "lanbench":await api.LanBenchStop();break;
        case "lanbench-rx":await api.LanBenchStopReceiver();break;
        case "routeload":await api.RouteLoadStop();break;
        case "routeload-rx":await api.RouteLoadStopReceiver();break;
        case "sink":await api.StopSessionSink(Number(r.id));break;
        case "bench":await api.StopSessionProbe(Number(r.id));break;
        case "video":window.dispatchEvent(new Event("netpulse-wall-stop"));await api.StopFieldAudit(r.id);break;
        case "power":case "capture":await api.StopFieldAudit(r.id);break;
        case "l3":await api.StopL3Inventory();break;
        case "drop":await api.DropStop();break;
        case "ghostloss":await api.StopFieldAudit("ghostloss");break;
        case "discovery":
          await api.StopDiscovery();
          break;
        case "scanner":
          await api.CancelServiceCheck();
          break;
        case "monitor":
          await api.StopMonitor();
          break;
        case "ai":
          await api.AIControl(Number(r.id), "stop", "");
          break;
        default:
          await api.StopSession(r.id);
      }
      notify("已请求停止任务", false);
    } catch (e) {
      notify(String(e));
    }
  }
export function ActiveTaskBar({rows,go,notify,masked,mode,currentID}:{rows:Activity[];go:(mode:Mode,tab?:string,id?:string)=>void;notify:(s:string,error?:boolean)=>void;masked:boolean;mode:Mode;currentID?:string}){
  const controls=useTaskControls();
  const mapping:Record<string,[Mode,string,string]>={
    overnight:["monitor","segments","过夜哨兵"],watchdiag:["home","watchdiag","整网监控诊断"],"watchdiag-segment":["monitor","segments","分段丢包诊断"],
    "lanbench":["perf","lanbench","内网测速"],"lanbench-rx":["perf","lanbench","测速接收端"],
    routeload:["perf","routeload","路由负载测试"],"routeload-rx":["perf","routeload","路由负载接收端"],
    power:["cctv","batch","设备上电计时"],bench:["perf","sessionbench","会话诊断"],sink:["perf","sessionbench","会话接收端"],capture:["capture","","抓包"],
    video:["cctv","wall","监控预览"],l3:["scanner","","三层透视"],drop:["lanlink","","局域网快传"],ghostloss:["monitor","ghost","断网取证"],ping:["ping","","Ping"]
  };
  const sessionKinds=["ping","mtr","mtu","size","sweep"];
  const owners=["capture","monitor","scanner","discovery","ai"];
  const visible=rows.filter(r=>(r.kind.indexOf("lanbench")===0 || r.kind.indexOf("routeload")===0 || controls.indexOf(r.kind)<0) &&
    !(r.kind===mode && (owners.indexOf(mode)>=0 || (sessionKinds.indexOf(mode)>=0 && currentID===r.id))));
  if(!visible.length)return null;
  return <aside className="background-tasks" aria-label="运行中任务">{visible.map(r=>{
    const [page,tab,label]=mapping[r.kind] || [r.kind in routes?r.kind as Mode:"history","",routes[r.kind as Mode]?.title||"诊断会话"];
    async function open() {
      if (r.kind === "routeload") {
        try {
          const status = await api.RouteLoadStatus();
          if (status.client.result?.method === "single") {
            go("perf", "gateway-speed");
            return;
          }
        } catch { /* The paired page offers the connection status on retry. */ }
      }
      go(page, tab, sessionKinds.indexOf(r.kind)>=0 ? r.id : undefined);
      if (r.kind === "l3") setTimeout(()=>window.dispatchEvent(new Event("netpulse-open-l3")),0);
    }
    return <span key={r.kind+r.id}><button onClick={()=>void open()}>{activityText(label,r.target,r.progress,r.startedAt||Date.now(),masked)}</button>
      {controls.indexOf(r.kind)<0&&<button aria-label={"停止"+label} onClick={()=>void stopTask(r,notify)}>停止</button>}</span>;
  })}</aside>;
}
