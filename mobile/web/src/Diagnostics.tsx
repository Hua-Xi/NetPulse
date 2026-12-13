import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import { InterfaceEvidence } from "./APIPA";
import type { LocalOrigin } from "./apipaModel";
import { adapterKey } from "./field";
import { useEffect, useRef, useState } from "react";
import {
  Activity,
  ArrowRight,
  AudioLines,
  Cable,
  Camera,
  ChevronDown,
  Network as NetworkIcon,
  RadioTower,
  RefreshCw,
  Volume2,
  Waves,
  Wifi,
} from "lucide-react";
import { message, native, request } from "./api";
import { gatewayUrl, httpTargetHost, linkHelp, probeConclusion, stageEvidence } from "./diagnosis";
import type { Adapter, Network, Probe, Stage } from "./types";
import { Action, Card, Field, Metric, Notice, time, useJob } from "./ui";
import type { Log } from "./ui";

function speak(text: string) {
  if (
    "speechSynthesis" in window &&
    typeof SpeechSynthesisUtterance !== "undefined" &&
    window.speechSynthesis.getVoices().some((v) => /^zh/i.test(v.lang))
  ) {
    window.speechSynthesis.cancel();
    const speech = new SpeechSynthesisUtterance(text);
    speech.lang = "zh-CN";
    window.speechSynthesis.speak(speech);
  } else {
    try {
      native().speak(text);
    } catch {
      /* Speech is optional on field testers. */
    }
  }
}
function traceState(result: Probe) {
  if (result.unavailable) return "暂时无法探测";
  if (result.detail === "主机回应，端口拒绝连接") return "主机可达，端口拒绝连接";
  return result.online ? "线路连通" : "未收到回应";
}

function Tracer({
  bound, host,
  port,
  masked,
  close,
  log,
  audio,
}: {
  bound?:Adapter; host: string;
  port?: number;
  masked: boolean;
  close: () => void;
  log: Log;
  audio: AudioContext | null;
}) {
  const [result, setResult] = useState<Probe | null>(null),
    [error, setError] = useState(""),
    [count, setCount] = useState(0);
  const report = useRef(log);
  useEffect(() => {
    let stopped = false,
      timer = 0,
      pending: XMLHttpRequest | undefined,
      last: string | undefined;
    const stop = () => {
      stopped = true;
      clearTimeout(timer);
      pending?.abort();
    };
    const tick = async () => {
      if (stopped) return;
      try {
        const v = await request<Probe>("probe", { host, port,adapter:bound?.name,ip:bound?.ip,networkID:bound?.networkId }, xhr => { pending = xhr; });
        if (stopped) return;
        setResult(v);
        setCount((n) => n + 1);
        const state = traceState(v);
        if (last !== state) {
          last = state;
          report.current("声光寻线", host + " " + state, state);
          if (!v.unavailable && audio && audio.state === "running") {
            const tone = audio.createOscillator(),
              gain = audio.createGain();
            tone.frequency.value = v.online ? 920 : 340;
            gain.gain.value = 0.12;
            tone.connect(gain);
            gain.connect(audio.destination);
            tone.start();
            tone.stop(audio.currentTime + 0.16);
          }
          speak(state);
        }
        timer = window.setTimeout(tick, 350);
      } catch (e) {
        if (!stopped) {
          setError(message(e));
          report.current("声光寻线", message(e), "探针暂停，请检查目标地址与当前网络。");
        }
      }
    };
    const visibility = () => {
      if (document.hidden) {
        stop();
        close();
      }
    };
    document.addEventListener("visibilitychange", visibility);
    void tick();
    return () => {
      stop();
      document.removeEventListener("visibilitychange", visibility);
      if (audio) void audio.close();
      window.speechSynthesis?.cancel();
      window.NetPulseNative?.stopSpeech();
    };
  }, [host, port, audio]);
  return (
    <div
      className={"tracer " + (result && !result.online && !result.unavailable ? "disconnected" : "")}
      role="dialog"
      aria-modal="true"
      aria-label="声光寻线"
    >
      <Volume2 size={36} />
      <h1>
        {error
          ? "探针暂停"
          : result
            ? traceState(result)
            : "正在探测"}
      </h1>
      <p>
        {masked ? "目标已打码" : host} · 第 {count} 次
      </p>
      {result && (
        <p>
          {result.method}{result.online ? " · " + result.ms + " ms" : ""}
        </p>
      )}
      <Notice>{error && masked ? "连接失败，请检查当前网络。" : error}</Notice>
      <button onClick={close} autoFocus>
        结束寻线
      </button>
    </div>
  );
}

type LastLayer = { url: string; stages: Stage[]; stamp: string; scope: string; networkScope?:string };
function validStages(stages: Stage[] | undefined): stages is Stage[] {
  return Array.isArray(stages) && stages.length === 4 &&
    stages.every(s => s && typeof s.name === "string" && typeof s.detail === "string"
      && typeof s.ok === "boolean" && typeof s.ms === "number");
}
function restoreLayer(key?: string, networkScope?:string): LastLayer | undefined {
  if (!key) return;
  try {
    const raw = window.NetPulseNative?.getPreference?.(key) || localStorage.getItem(key);
    if (!raw) return;
    const saved = JSON.parse(raw) as LastLayer;
    if (networkScope && saved.networkScope === networkScope &&
        typeof saved.url === "string" && typeof saved.stamp === "string" &&
        typeof saved.scope === "string" && validStages(saved.stages))
      return saved;
  } catch { /* Ignore malformed local state. */ }
}

function rememberLayer(key: string | undefined, saved?: LastLayer) {
  if (!key) return;
  const data = saved ? JSON.stringify(saved) : "";
  try { window.NetPulseNative?.setPreference?.(key, data); } catch { /* Browser cache is still available. */ }
  try { localStorage.setItem(key, data); } catch { /* Native preferences are still available. */ }
}

export default function Diagnostics({
  apipaOrigin="unknown", onAPIPAOrigin, onAPIPATree, evidenceEntry=0,
  initialTarget = "", pinnedTarget,pinConflict,
  layerKey,
  networkScope,
  startLayer = false,
  network,
  nic,
  choose,
  refresh,
  openCamera,
  masked,
  log,
}: {
  apipaOrigin?:LocalOrigin; onAPIPAOrigin?:(v:LocalOrigin)=>void; onAPIPATree?:()=>void; evidenceEntry?:number;
  network: Network;
  nic?: Adapter;
  choose: (v: string) => void;
  refresh: () => void;
  initialTarget?: string; pinnedTarget?:string; pinConflict?:boolean;
  layerKey?: string;
  networkScope?: string;
  startLayer?: boolean;
  openCamera?: () => void;
  masked: boolean;
  log: Log;
}) {
  useEffect(()=>{
    if(!evidenceEntry)return;
    const panel=document.getElementById("apipa-interface-evidence");
    if(panel){panel.setAttribute("open",""); panel.scrollIntoView();}
  },[evidenceEntry]);
  const [lastLayer, setLastLayer] = useState(() => restoreLayer(layerKey,networkScope));
  const [mode, setMode] = useState(initialTarget ? "quick" : startLayer || lastLayer ? "layer" : ""),
    [host, setHost] = useState(initialTarget),
    [port, setPort] = useState(""),
    [url, setUrl] = useState(lastLayer?.url || ""),
    [probe, setProbe] = useState<Probe>(),
    [stages, setStages] = useState<Stage[]>(initialTarget ? [] : lastLayer?.stages || []),
    [stamp, setStamp] = useState(initialTarget ? "" : lastLayer?.stamp || ""),
    [failure, setFailure] = useState({ text: "", safe: "" }),
    [scope, setScope] = useState(initialTarget ? "" : lastLayer?.scope || ""),
    [probedGateway, setProbedGateway] = useState(false),
    [tracing, setTracing] = useState(false),
    [audio, setAudio] = useState<AudioContext | null>(null);
  const job = useJob(),
    panel = useRef<HTMLDivElement | null>(null);
  const mounted = useRef(true);
  const pending = useRef<XMLHttpRequest | null>(null);
  const track = (xhr: XMLHttpRequest) => { pending.current = xhr; };
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      pending.current?.abort();
    };
  }, []);
  useEffect(() => {
    if (startLayer && !initialTarget) panel.current?.scrollIntoView({ block: "start" });
  }, [startLayer, initialTarget]);
  const gateway = nic?.gateway || "",
    target = host.trim() || gateway;
  const cellular = nic?.transport === "cellular";
  const paused = !nic && network.mobilePaused === true;
  const guidance = paused
    ? "手机暂时无法使用移动数据。等信号恢复，或连接现场 Wi-Fi、插上网线后重试。"
    : cellular
    ? "当前用的是移动数据。要查家里的路由器或摄像头，请先连接它所在的 Wi-Fi 或插上网线。"
    : linkHelp(!!nic);
  const revision = useRef(0);
  function invalidate(clearLayer=false) {
    revision.current++;
    pending.current?.abort();
    pending.current = null;
    setProbe(undefined);
    setProbedGateway(false);
    setFailure({ text:"", safe:"" });
    setStamp("");
    setScope("");
    setStages([]);
    if (clearLayer) {
      setLastLayer(undefined);
      rememberLayer(layerKey);
    }
  }
  const select = (next: string) => {
    invalidate();
    setScope(next === "layer" ? lastLayer?.scope || "" : "");
    setMode(next);
    setStages(next === "layer" ? lastLayer?.stages || [] : []);
    setStamp(next === "layer" ? lastLayer?.stamp || "" : "");
    setTimeout(() => panel.current?.scrollIntoView({ block: "start" }), 50);
  };
  const run = (selectedMode = mode) =>
    job.run(async () => {
      invalidate(selectedMode === "layer");
      const ticket = revision.current;
      const current = () => mounted.current && ticket === revision.current;
      const title = selectedMode === "layer" ? "分层诊断" : selectedMode === "trace" ? "声光寻线" : "轻体检";
      const fail = (safe: string, detail = safe) => {
        if (!current()) return;
        setFailure({ text: detail, safe });
        log(title, detail, safe);
      };
      const scopeForGateway = cellular
        ? "仅检测了移动网络的网关，尚未验证能否上网。"
        : "仅检测了手机到路由器的连接，尚未验证能否上网。";
      if (selectedMode === "layer") {
        const address = url.trim() || gatewayUrl(gateway);
        if (!address) return fail(guidance);
        const targetHost = httpTargetHost(address);
        if (!targetHost) return fail("请输入完整的网址，以 http:// 或 https:// 开头。");
        const scopeText = targetHost === gateway
          ? scopeForGateway : "结果仅适用于本次填写的网址。";
        try {
          const response = await request<{ stages: Stage[] }>("diagnose?selectedLink=1", {
            url: address,
            gateway,
            dnsServers: Array.isArray(nic?.dns) ? nic.dns : undefined,
            dns: !Array.isArray(nic?.dns) ? network.dns?.[0] : undefined,
          }, track);
          if (!current()) return;
          if (!validStages(response?.stages)) return fail("分层诊断结果不完整，请重新检测。");
          const date = new Date().toLocaleString();
          const saved = { url: address, stages: response.stages, stamp: date, scope: scopeText, networkScope };
          setUrl(address);
          setStages(response.stages);
          setScope(scopeText);
          setStamp(date);
          setLastLayer(saved);
          rememberLayer(layerKey, saved);
          const summary = response.stages.map(s => s.name + " · " + stageEvidence(s).text).join(" / ") + "。" + scopeText;
          log(title, summary, summary);
        } catch (e) {
          fail("检测未完成，请检查网址和当前网络后重试。", message(e));
        }
        return;
      }
      if (!target) return fail(guidance);
      const n = port === "" ? undefined : Number(port);
      if (n !== undefined && (!Number.isInteger(n) || n < 1 || n > 65535))
        return fail("端口请输入 1 至 65535 的整数。");
      if (selectedMode === "trace") {
        let ctx: AudioContext | null = null;
        try {
          ctx = new AudioContext();
          void ctx.resume().catch(() => {});
        } catch {
          /* Keep visual and speech feedback. */
        }
        setAudio(ctx);
        setTracing(true);
        return;
      }
      try {
        const bound = target===pinnedTarget ? nic : undefined;
        const r = await request<Probe>("probe", { host: target, port: n, adapter:bound?.name,ip:bound?.ip,networkID:bound?.networkId }, track);
        if (!current()) return;
        if (!r || typeof r.online !== "boolean" || typeof r.method !== "string" || typeof r.ms !== "number")
          return fail("轻体检结果不完整，请重新检测。");
        const isGateway = target === gateway;
        const scopeText = pinConflict && target===pinnedTarget ? "该 IP 有冲突，本次应答仅归属地址，具体设备待核对。" : isGateway ? scopeForGateway : "结果仅适用于本次填写的地址。";
        setProbe(r);
        setProbedGateway(isGateway);
        setScope(scopeText);
        setStamp(time());
        const timing = r.online ? " · " + r.ms + " ms" : "";
        const summary = probeConclusion(r, isGateway) + " · " + r.method + timing + "。" + scopeText;
        log(title, target + " " + summary, summary);
      } catch (e) {
        fail("未能探测目标。请核对设备地址，并确认手机连着设备所在的网络。", message(e));
      }
    });
  return (
    <>
      <div className="diagnostics-overview">
        <section className="network-card">
          <div className="grid-paper"></div>
          <div className="hero-content">
            <div className="row">
              <span className="tag">
                <b className={"dot " + (!nic ? "idle" : "")}></b>
                {nic ? "接口已连接" : paused ? "移动网络已暂停" : "等待网络接口"}
              </span>
              <button
                title="重新读取网卡"
                aria-label="重新读取网卡"
                className="bare"
                onClick={refresh}
              >
                <RefreshCw size={18} /> {(!gateway || cellular) && "重新读取网卡"}
              </button>
            </div>
            <div className="row">
              <div className="ip-block">
                <small>{nic ? (nic.ip.includes(":") ? "本机 IPv6" : "本机 IPv4") : "本机 IP"}</small>
                <strong>
                  {nic ? (masked ? "已打码" : nic.ip) : "—"}
                </strong>
              </div>
              <div className="port-icon">
                {nic?.name?.startsWith("wlan") ? (
                  <Wifi size={32} />
                ) : (
                  <Cable size={32} />
                )}
              </div>
            </div>
            <div className="data-strip">
              <Metric label="当前网卡" value={masked && nic ? "已打码" : nic?.name || "—"} />
              <Metric
                label="网关地址"
                value={gateway ? (masked ? "已打码" : gateway) : "未获取"}
              />
            </div>
            {(!gateway || cellular) && <p>{guidance}</p>}
            <AskAIButton moduleName="首页网卡体检" disabled={!nic} summaryText={nic ? [
              "当前网络类型 "+(nic.transport==="wifi"?"Wi-Fi":cellular?"移动网络":"有线或其他接口"),
              "本机记录 "+network.interfaces.length+" 个接口 · "+(gateway?"已读取默认网关":"未读取默认网关"),
              nic.ip.indexOf("169.254.")===0?"本机使用 169.254 链路本地地址，需核对 DHCP": "",
              network.interfaces.some(a=>/^198\.(?:18|19)\./.test(a.ip)||/^(?:Meta|Wintun|tun)/i.test(a.name))?"检测到可能的代理虚拟网卡":"",
            ].filter(Boolean).join("\n") : ""}/>
            {(!nic || cellular) && typeof window.NetPulseNative?.openWifiSettings === "function" && (
              <div className="row">
                <button className="bare" onClick={() => window.NetPulseNative?.openWifiSettings?.()}>
                  打开 Wi-Fi 设置
                </button>
              </div>
            )}
            {onAPIPATree && onAPIPAOrigin && <InterfaceEvidence adapter={nic} masked={masked} origin={apipaOrigin}
              onTree={onAPIPATree} onOrigin={onAPIPAOrigin}/>}
            {network.interfaces.length > 1 && (
              <Field label="切换网卡">
                <select value={nic ? adapterKey(nic) : ""} onChange={(e) => choose(e.target.value)}>
                  {network.interfaces.map((v, i) => (
                    <option key={adapterKey(v)} value={adapterKey(v)}>
                      {masked ? "网卡 " + (i + 1) : v.name + " " + v.ip}
                    </option>
                  ))}
                </select>
              </Field>
            )}
          </div>
        </section>
        <section className="quick">
          <h2>现场快检</h2>
          <button
            className="featured"
            disabled={job.busy}
            onClick={() => {
              select("quick");
              void run("quick");
            }}
          >
            <Activity />
            <span>
              <b>一键轻体检</b>
              <small>测网关或指定设备的通断与时延</small>
            </span>
            <ArrowRight size={19} />
          </button>
          <Action
            icon={<NetworkIcon />}
            title="网络分层诊断"
            sub="网关、DNS、TCP/TLS 与首字节"
            onClick={() => select("layer")}
          />
          {openCamera && <Action
            icon={<Camera />}
            title="摄像头没画面"
            sub="查找摄像头、查看画面"
            onClick={openCamera}
          />}
          <Action
            icon={<AudioLines />}
            title="声光寻线"
            sub="持续探测，通断切换时中文播报"
            onClick={() => select("trace")}
          />
        </section>
      </div>
      {mode && (
        <div ref={panel} className="panel">
          <Card
            title={
              mode === "layer"
                ? "分层诊断"
                : mode === "trace"
                  ? "声光寻线"
                  : "轻体检目标"
            }
            extra={
              <button
                className="bare"
                onClick={() => { invalidate(); setMode(""); }}
                aria-label="收起"
              >
                <ChevronDown />
              </button>
            }
          >
            {mode === "layer" ? (
              <Field label="HTTP(S) 目标">
                <input
                  {...networkTextInput}
                  type={masked ? "password" : "text"}
                  placeholder={
                    masked
                      ? "输入现场服务地址"
                      : gateway
                        ? gatewayUrl(gateway)
                        : "https://现场域名"
                  }
                  value={url}
                  onChange={(e) => { invalidate(true); setUrl(e.target.value); }}
                />
              </Field>
            ) : (
              <div className="fields">
                <Field label="目标 IP 或主机名">
                  <input
                    {...networkTextInput}
                    type={masked ? "password" : "text"}
                    value={host}
                    placeholder={
                      masked ? "输入目标或使用网关" : gateway || "输入目标地址"
                    }
                    onChange={(e) => { invalidate(); setHost(normalizeNetworkInput(e.target.value)); }}
                  />
                </Field>
                <Field label="TCP 端口（选填）">
                  <input
                    inputMode="numeric"
                    placeholder="自动"
                    value={port}
                    onChange={(e) => { invalidate(); setPort(normalizeNetworkInput(e.target.value)); }}
                  />
                </Field>
              </div>
            )}
            {mode === "trace" && (
              <p className="muted">
                断线时全屏红闪，系统减少动画设置可关闭闪动。
              </p>
            )}
            <button
              className="primary"
              disabled={job.busy}
              onClick={() => run()}
            >
              {mode === "trace" ? <RadioTower /> : <Waves />}
              {job.busy
                ? "检测中…"
                : mode === "trace"
                  ? "开始寻线"
                  : "开始检测"}
            </button>
            <Notice>{masked ? failure.safe : failure.text}</Notice>
            {probe && (
              <div className="result">
                <b>{probeConclusion(probe, probedGateway)}</b>
                <p>
                  {probe.method}{probe.online ? " · " + probe.ms + " ms" : ""}
                </p>
                {!masked && <p>{probe.detail}</p>}
              </div>
            )}
            {stages.map((s, i) => {
              const { status, text } = stageEvidence(s);
              const passed = status === "passed", failed = status === "failed";
              return (
                <div className="stage" key={i}>
                  <b className={passed ? "good" : failed ? "bad" : "muted"}>{passed ? "✓" : failed ? "!" : "–"}</b>
                  <div>
                    <strong>{s.name}</strong>
                    <small>{text}</small>
                    {!masked && s.detail !== text && <small>{s.detail}</small>}
                  </div>
                  {(passed || failed) && <code>{s.ms} ms</code>}
                </div>
              );
            })}
            {scope && <p className="muted">{scope}</p>}
            {probe?.online && probedGateway && (
              <p>手机能连到路由器。把打不开的网址填进「网络分层诊断」，继续检测。</p>
            )}
            {mode === "layer" && stages[0]?.ok && stages.some(s => !s.ok) && (
              <p>手机能连到网关。网页仍打不开时，填入完整网址，再看 DNS 和网页响应结果。</p>
            )}
            {scope && target!==pinnedTarget && network.interfaces.length > 1 && <p className="muted">访问目标时，手机会按当前路由选择网络。</p>}
            {!job.busy && <AskAIButton moduleName={mode==="layer"?"网络与业务分锅诊断":"Ping 与端口探测"}
              summaryText={stages.length ? stages.map(s=>s.name+" · "+stageEvidence(s).text+" · "+s.ms+" ms").join("\n") :
                probe ? probeConclusion(probe, probedGateway)+" · "+probe.method+" · "+probe.ms+" ms" : failure.safe}
              privateValues={[host,nic?.name||"",nic?.ip||""]}/>}
            {stamp && <small className="muted">检测于 {stamp}</small>}
          </Card>
        </div>
      )}
      {tracing && (
        <Tracer bound={target===pinnedTarget?nic:undefined}
          host={target}
          port={port ? Number(port) : undefined}
          masked={masked}
          log={log}
          close={() => setTracing(false)}
          audio={audio}
        />
      )}
    </>
  );
}
