import { AskAIButton } from "./aiHandoff";
import { useEffect, useRef, useState } from "react";
import { HealCheck } from "../wailsjs/go/main/App";
import { SymptomVerdict, type Verdict } from "./SymptomVerdict";
import { Icon } from "./Icon";
import { errorText } from "./format";
import type { Session } from "./types";
import "./quick-health.css";
type Link = {
  index: number;
  name: string;
  wireless: boolean;
  wifi?: { ssid: string; band: string; signal: number };
  note?: string;
};
type Step = { title: string; status: string; detail: string };
type Progress = {
  wifiAdvice?: string;
  linkIndex?: number;
  ssid?: string;
  running: boolean;
  steps: Step[];
  conclusion: string;
};
type API = {
  CurrentWiFi(): Promise<Link>;
  QuickHealthProgress(): Promise<Progress>;
  StartQuickHealth(): Promise<void>;
  StopQuickHealth(): Promise<void>;
};
const labels = [
  "网线或无线信号",
  "能否连到路由器",
  "代理和本机网址规则",
  "网站地址解析",
  "能否打开百度",
];
function backend() {
  return typeof window === "undefined"
    ? undefined
    : (window.go?.main?.App as unknown as API | undefined);
}
export function WiFiStatus({masked=false}:{masked?:boolean}={}) {
  const [link, setLink] = useState<Link>();
  const [last, setLast] = useState<Progress>();
  useEffect(() => {
    let live = true;
    const read = async () => {
      try {
        const v = await backend()?.CurrentWiFi();
        if (live) setLink(v);
        if (v?.wireless) {
          const s = await backend()?.QuickHealthProgress();
          if (live) setLast(s);
        }
      } catch {
        if (live) setLink(undefined);
      }
    };
    void read();
    return () => {
      live = false;
    };
  }, []);
  if (!link?.wireless) return null;
  const w = link.wifi;
  const advice =
    w?.signal !== undefined && w.signal < 50
      ? "无线信号较弱，靠近 AP 后复测"
      : w && last?.linkIndex === link.index && last.ssid === w.ssid
        ? last.wifiAdvice
        : "";
  return (
    <div className={"overview-bar " + (w && w.signal < 50 ? "warn" : "info")}>
      <Icon name="wifi" size={17} />
      <strong>
        {link.name} · {masked && w?.ssid ? "Wi-Fi #1" : w?.ssid || "无线网络"}
      </strong>
      <span>
        {w
          ? [w.band || "频段未知", "信号 " + w.signal + "%", advice]
              .filter(Boolean)
              .join(" · ")
          : link.note}
      </span>
    </div>
  );
}
export function QuickHealth({masked=false,openHosts,request=0}:{request?:number;masked?:boolean;openHosts?:()=>void}={}) {
  const checkRepairs=useRef(false);
  const [state, setState] = useState<Progress>(),
    [error, say] = useState(""),
    [pollError, setPollError] = useState(""),
    [busy, wait] = useState(false),
    [revision, refresh] = useState(0);
  useEffect(() => {
    let live = true,
      t = 0;
    async function poll() {
      try {
        const s = await backend()?.QuickHealthProgress();
        if (live && s) {
          setState(s);
          setPollError("");
          if (s.running) t = window.setTimeout(poll, 140);
          else if(checkRepairs.current){checkRepairs.current=false;void HealCheck(s.linkIndex||0).catch(e=>{if(live)say(String(e))})}
        }
      } catch (e) {
        if (live) {
          setPollError(errorText(e));
          t = window.setTimeout(poll, 1000);
        }
      }
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [revision]);
  const lock=useRef(false), seen=useRef(0);
  async function toggle(startOnly=false) {
    const api = backend();
    if (!api || lock.current) return;
    lock.current=true;
    wait(true);
    say("");
    try {
      if(startOnly && (await api.QuickHealthProgress()).running){refresh(n=>n+1);return}
      if (!startOnly && state?.running){checkRepairs.current=false;await api.StopQuickHealth()}
      else {await api.StartQuickHealth();checkRepairs.current=true}
      refresh((n) => n + 1);
    } catch (e) {
      say(String(e));
    } finally {
      lock.current=false;wait(false);
    }
  }
  useEffect(()=>{if(request!==seen.current){seen.current=request;void toggle(true)}},[request]);
  const steps =
    !pollError && state?.steps?.length === 5
      ? state.steps
      : labels.map((title) => ({ title, status: "pending", detail: "" }));
  const symbols: Record<string, string> = {
    pending: "○",
    running: "◉",
    ok: "✓",
    warn: "!",
    fail: "×",
    skipped: "—",
  };
  const fail=steps.findIndex(s=>s.status==="fail"),warn=steps.findIndex(s=>s.status==="warn");
  const finished=steps.every(s=>["ok","warn","fail"].includes(s.status));
  const web=steps[4].status==="ok";
  const proxy=/(?:已开启系统代理|已启用.*代理|手动代理已启用)/.test(steps[2].detail);
  const onlyProxy=web && proxy && !/建议核对 \d+ 条映射|读取失败/.test(steps[2].detail) && steps.every((s,i)=>i===2 || s.status==="ok");
  const v:Verdict={
    tone:state?.running?"idle":fail>=0?"fail":onlyProxy?"ok":warn>=0?"warn":finished?"ok":"idle",
    title:pollError?"暂时无法读取体检进度":state?.running?"正在从这台电脑一路查到外网":fail>=0?labels[fail]+"这一步没通过":onlyProxy?"当前可以上网，系统代理已开启":warn>=0?"有一项设置值得看看："+labels[warn]:finished?"当前可以正常上网":"先看问题出在电脑、路由器还是外网",
    reason:pollError?"正在重新连接本机体检服务。":onlyProxy?"如果你正在用代理软件，网页能打开就可以忽略这条提示；网页打不开时再去核对代理设置。":fail>=0?"先从第一处没通过的检查着手，再看后面的结果。":warn>=0?"点开详情看看提示，再决定是否调整。":finished?"从本机到百度的五步检查均已通过。":"约 5 秒，依次检查网线或无线信号、路由器、系统设置和网页。",
    checks:steps.map((s,i)=>labels[i]+({ok:"绿",warn:"黄",fail:"红"}[s.status]||"未完成")).join(" · "),
    action:state?.running?"停止体检":fail>=0?"查看修复建议":"一键五步体检"
  };
  return (
    <section className="panel quick-health">
      <h2>五步网络体检</h2>
      <SymptomVerdict page="五步体检" v={v} disabled={!backend()||busy||!!pollError&&!state?.running} act={()=>{if(!state?.running && fail>=0)document.querySelector(".heal-panel")?.scrollIntoView({block:"start"});else void toggle()}}/>
      <ol>
        {steps.map((s, i) => (
          <li key={s.title} data-state={s.status}>
            <span aria-hidden="true">{symbols[s.status]}</span>
            <b>
              {i + 1}. {labels[i]||s.title}
            </b>
          </li>
        ))}
      </ol>
      {!state?.running && steps.some(s=>["ok","warn","fail"].includes(s.status)) && <AskAIButton moduleName="首页五步网络体检"
        summaryText={[v.title,...steps.map((s,i)=>labels[i]+"："+({ok:"正常",warn:"待核对",fail:"未通过"}[s.status]||"未测"))].join("\n")}/>}
      <details><summary>展开专业详情（给网管看）</summary>
        {steps.map((s,i)=><p key={i}><b>{labels[i]}</b> · {masked && state?.ssid ? s.detail.split(state.ssid).join("Wi-Fi #1") : s.detail||"未测"}</p>)}
        {openHosts&&<button onClick={openHosts}>Hosts 速查</button>}
        {fail>=0&&<button disabled={busy} onClick={()=>void toggle(true)}>重新体检</button>}
      </details>{pollError && <p role="alert">{pollError}</p>}{error && <p role="alert">{error}</p>}
    </section>
  );
}
export function DualStackHint({ session }: { session?: Session }) {
  const sample = session?.samples?.find(
    (s) => (s as { dualStackHint?: string }).dualStackHint,
  ) as { dualStackHint?: string } | undefined;
  return sample?.dualStackHint ? (
    <div className="overview-bar warn" role="status">
      <Icon name="info" size={17} />
      <strong>{sample.dualStackHint}</strong>
    </div>
  ) : null;
}
