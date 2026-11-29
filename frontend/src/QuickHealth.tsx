import { useEffect, useRef, useState } from "react";
import { HealCheck } from "../wailsjs/go/main/App";
import { Icon } from "./Icon";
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
  "能否查到网站地址",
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
export function QuickHealth({masked=false,openHosts}:{masked?:boolean;openHosts?:()=>void}={}) {
  const checkRepairs=useRef(false);
  const [state, setState] = useState<Progress>(),
    [error, say] = useState(""),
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
          if (s.running) t = window.setTimeout(poll, 140);
          else if(checkRepairs.current){checkRepairs.current=false;void HealCheck(s.linkIndex||0).catch(e=>{if(live)say(String(e))})}
        }
      } catch (e) {
        if (live) say(String(e));
      }
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [revision]);
  async function toggle() {
    const api = backend();
    if (!api || busy) return;
    wait(true);
    say("");
    try {
      if (state?.running){checkRepairs.current=false;await api.StopQuickHealth()}
      else {await api.StartQuickHealth();checkRepairs.current=true}
      refresh((n) => n + 1);
    } catch (e) {
      say(String(e));
    } finally {
      wait(false);
    }
  }
  const steps =
    state?.steps?.length === 5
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
  return (
    <section className="panel quick-health">
      <header>
        <div>
          <h2>五步网络体检</h2>
          <p>约 5 秒，从本机网线或无线信号一路查到百度网页。</p>
        </div>
        <button
          className="button primary"
          disabled={!backend() || busy}
          onClick={() => void toggle()}
        >
          <Icon name="pulse" size={16} />
          {state?.running ? "停止体检" : "一键五步体检"}
        </button>
      </header>
      <ol>
        {steps.map((s, i) => (
          <li key={s.title} data-state={s.status}>
            <span aria-hidden="true">{symbols[s.status]}</span>
            <b>
              {i + 1}. {labels[i]||s.title}
            </b>
            {s.detail && <small>{masked && state?.ssid ? s.detail.split(state.ssid).join("Wi-Fi #1") : s.detail}</small>}
            {i===2 && openHosts && <button type="button" className="hosts-shortcut" onClick={openHosts}>Hosts 速查</button>}
          </li>
        ))}
      </ol>
      {(error || state?.conclusion) && (
        <p role="status">{error || state?.conclusion}</p>
      )}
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
