// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useRef, useState } from "react";
import { AskAIButton, scrubAIText } from "./aiHandoff";
import { normalizeNetworkInput } from "./networkInput";
import "./routeload.css";

export type Method = "paired" | "single";
type Scenario = "light" | "office" | "heavy" | "upload";
type Mode = "low" | "extreme";
type Step = { devices: number; rttMs?: number; lossPct?: number; feel: string };

export type RouteLoadConfig = {
  method: Method;
  source: string;
  target: string;
  pin: string;
  scenario: Scenario;
  mode: Mode;
  guard: string;
  confirmed: boolean;
  limitMbps?: number;
};

export type RouteLoadResult = {
  method: Method;
  limitMbps?: number;
  scenario?: Scenario;
  mode?: Mode;
  stable?: number;
  atLeast?: boolean;
  current?: number;
  ended?: string;
  confirming?: boolean;
  reason?: string;
  advice?: string;
  conclusion?: string;
  warnings?: string[];
  rows?: Step[];
  downloadMbps?: number;
  downloadedBytes?: number;
  elapsedMs?: number;
  gatewayBaselineMs?: number;
  gatewayP90Ms?: number;
  gatewaySamples?: number;
  gatewayLoss?: number;
  gatewayAvailable?: boolean;
  limited?: boolean;
};

export type RouteLoadStatus = {
  addresses: string[];
  listener?: { address: string; pin: string; busy: boolean; ports?: number[] };
  client: {
    running: boolean;
    stage?: number;
    total?: number;
    error?: string;
    result?: RouteLoadResult;
  };
  baseline?: RouteLoadResult;
};

export type RouteLoadAPI = {
  status(): Promise<RouteLoadStatus>;
  start(config: RouteLoadConfig): Promise<unknown>;
  stop(): Promise<unknown>;
  receive(source: string): Promise<unknown>;
  stopReceiver(): Promise<unknown>;
  copy(text: string): Promise<unknown>;
  saveBaseline?(result: RouteLoadResult): Promise<unknown>;
};

const scenarios: Array<{ id: Scenario; label: string }> = [
  { id: "light", label: "轻度办公（网页、微信、邮件）" },
  { id: "office", label: "标准办公（文档、会议、视频）" },
  { id: "heavy", label: "重度办公 / 监控预览" },
  { id: "upload", label: "上行传大文件 / 监控上云" },
];
const retestHint = "上一轮才结束，建议等 15 秒让路由器释放旧连接。仍要继续，可再点一次开始。";
const feelings = ["流畅", "有点卡", "明显卡顿", "丢包停机", "未完成"];
const networkInput = { type: "text", autoCapitalize: "off", autoCorrect: "off", spellCheck: false } as const;
const methodText = (method: Method) => method === "paired" ? "双端测" : "单机测";
const scenarioText = (scenario?: Scenario) => scenarios.find(item => item.id === scenario)?.label || "标准办公";
const modeText = (mode?: Mode) => mode === "extreme" ? "狂暴模式" : "低压模式";
const format = (n: number | undefined, unit: string, decimals = 1) =>
  typeof n === "number" && isFinite(n) && n >= 0 ? n.toFixed(decimals) + unit : "—";
const feelText = (step: Step) => feelings.indexOf(step.feel) >= 0 ? step.feel : "未完成";

function reportValue(result: RouteLoadResult): string {
  if (result.method === "single") {
    if (result.limited) return "远端限流";
    return result.downloadedBytes ? format(result.downloadMbps, " Mbps") : "未读到有效测速数据";
  }
  if (!result.stable) return "未测得稳定档";
  return result.atLeast ? "≥ " + result.stable + " 台" : "稳定约 " + result.stable + " 台";
}

function limitText(result: RouteLoadResult) {
  if (result.limitMbps === undefined) return "限速未记录";
  if (result.limitMbps > 0) return "已设限速 " + result.limitMbps + " Mbps";
  return result.method === "paired" ? "未设置额外限速" : "未设置用户限速（下载上限 500 Mbps）";
}

function matchesBaseline(result: RouteLoadResult, baseline?: RouteLoadResult): baseline is RouteLoadResult {
  return !!baseline && result.method === baseline.method && result.limitMbps === baseline.limitMbps &&
    (result.method === "single" || result.scenario === baseline.scenario && result.mode === baseline.mode);
}

// The result contains metrics and backend-generated findings only. Keep credentials
// and the target address out of both clipboard reports and AI handoffs.
function reportSummary(result: RouteLoadResult, baseline?: RouteLoadResult) {
  const title = result.method === "paired" ? "路由器混合负载测试" : "单机测速 + 网关带载";
  const lines = ["NetPulse " + title + " · " + methodText(result.method), limitText(result)];
  if (result.method === "paired") {
    lines.push(scenarioText(result.scenario) + " · " + modeText(result.mode), reportValue(result));
    if (result.atLeast) lines.push("本轮未测到路由器上限。");
    for (const row of result.rows || []) {
      lines.push(row.devices + " 台 · " + format(row.rttMs, " ms") +
        " · 丢包 " + format(row.lossPct, "%") + " · " + feelText(row));
    }
  } else {
    lines.push("结果反映路由器和宽带出口综合表现", result.downloadedBytes && !result.limited ? "实测下行 " + reportValue(result) : reportValue(result));
    if (result.gatewayAvailable) lines.push("网关延迟 P90 " + format(result.gatewayBaselineMs, " ms") +
      " → " + format(result.gatewayP90Ms, " ms"));
    if (result.conclusion) lines.push(result.conclusion);
  }
  if (result.warnings?.length) lines.push("测前提醒 · " + result.warnings.join("；"));
  if (result.reason) lines.push(result.reason);
  if (result.advice) lines.push(result.advice);
  if (matchesBaseline(result, baseline))
    lines.push("改前 " + reportValue(baseline) + " → 本轮 " + reportValue(result));
  return lines.join("\n");
}

function RTTTable({ rows }: { rows: Step[] }) {
  return <table className="routeload-table">
    <thead><tr><th scope="col">台数</th><th scope="col">延迟</th><th scope="col">丢包</th><th scope="col">体感</th></tr></thead>
    <tbody>{rows.map(row => <tr key={row.devices}>
      <td>{row.devices}</td><td>{format(row.rttMs, " ms")}</td><td>{format(row.lossPct, "%")}</td>
      <td>{feelText(row)}</td>
    </tr>)}</tbody>
  </table>;
}

export function RouteLoadPanel({ api, method, preferred = "", masked = false, siteKey = "" }:
  { api: RouteLoadAPI; method: Method; preferred?: string; masked?: boolean; siteKey?: string }) {
  const paired = method === "paired";
  const title = paired ? "路由器混合负载测试" : "单机测速 + 网关带载";
  const [mode, setMode] = useState<Mode>("low");
  const [scenario, setScenario] = useState<Scenario>("office");
  const [targetInput, setTargetInput] = useState("");
  const [limitInput, setLimitInput] = useState(paired ? "0" : "50");
  const [pin, setPIN] = useState("");
  const [guard, setGuard] = useState("");
  const [source, setSource] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [view, setView] = useState<RouteLoadStatus>();
  const [localBaseline, setLocalBaseline] = useState<RouteLoadResult>();
  const [action, setAction] = useState("");
  const [error, setError] = useState("");
  const [statusError, setStatusError] = useState("");
  const [notice, setNotice] = useState("");
  const actionLock = useRef(false);
  const refreshOrder = useRef(0);
  const mounted = useRef(false);
  const storageKey = "netpulse.route-load.before." + (siteKey || "current");

  useEffect(() => {
    setLocalBaseline(undefined);
    if (api.saveBaseline) return;
    try {
      const record = localStorage.getItem(storageKey);
      if (record) setLocalBaseline(JSON.parse(record) as RouteLoadResult);
    } catch { /* The current run is usable without local storage. */ }
  }, [api.saveBaseline, storageKey]);

  async function refresh() {
    const id = ++refreshOrder.current;
    try {
      const snapshot = await api.status();
      if (mounted.current && id === refreshOrder.current) {
        setView(snapshot);
        setStatusError("");
      }
    } catch {
      if (mounted.current && id === refreshOrder.current) setStatusError("暂时读不到路由负载测试状态。");
    }
  }

  useEffect(() => {
    mounted.current = true;
    let open = true;
    let timer = 0;
    async function poll() {
      await refresh();
      if (open) timer = window.setTimeout(poll, 500);
    }
    void poll();
    return () => {
      open = false;
      mounted.current = false;
      refreshOrder.current++;
      clearTimeout(timer);
    };
  }, [api]);

  async function run(label: string, request: () => Promise<unknown>, done = "") {
    if (actionLock.current) return;
    actionLock.current = true;
    setAction(label);
    setError("");
    setNotice("");
    try {
      await request();
      if (!mounted.current) return;
      if (done) setNotice(done);
      await refresh();
    } catch (err) {
      if (mounted.current) setError(err instanceof Error ? err.message : String(err));
    } finally {
      actionLock.current = false;
      if (mounted.current) setAction("");
    }
  }

  const addresses = view?.addresses || [];
  const selected = addresses.indexOf(source) >= 0 ? source : addresses.indexOf(preferred) >= 0 ? preferred : addresses[0] || "";
  const listener = view?.listener;
  const client = view?.client;
  const latest = client?.result;
  const result = latest?.method === method ? latest : undefined;
  const baseline = view?.baseline || localBaseline;
  const running = !!client?.running && !!result;
  const otherRun = !!client?.running && !result;
  const resultError = result ? client?.error : "";
  const showResult = !!result && (running || paired || !!result.downloadedBytes || result.limited || !(resultError || error));
  const statusMessage = notice === retestHint ? notice : error || resultError || statusError || notice;
  const ready = !action && !client?.running;
  const taskControls = [running ? "routeload" : "", paired && listener ? "routeload-rx" : ""].filter(Boolean).join(" ");
  const requiresConfirmation = !paired || mode === "extreme";
  const target = targetInput.trim();
  const readyTarget = paired ? /^(?:[0-9]{1,3}\.){3}[0-9]{1,3}:[0-9]{1,5}$/.test(target) && /^[0-9]{4}$/.test(pin) :
    /^https?:\/\/[^\s/?#]+(?:[/?#]|$)/i.test(target);
  const limitMbps = limitInput === "" ? undefined : Number(limitInput);
  const validLimit = limitMbps === undefined || (/^[0-9]+$/.test(limitInput) && limitMbps <= 500);
  const canStart = validLimit && ready && !listener && !!selected && readyTarget && (!requiresConfirmation || confirmed);

  function start() {
    if (!canStart) return;
    setError("");
    if (latest?.ended && Date.now() - Date.parse(latest.ended) < 15000 && notice !== retestHint) {
      setNotice(retestHint);
      return;
    }
    void run("start", () => api.start({
      method, source: selected, target, pin: paired ? pin : "", scenario,
      mode: paired ? mode : "low", guard: paired ? guard.trim() : "", confirmed, limitMbps,
    }));
  }

  function saveBefore(report: RouteLoadResult) {
    void run("before", async () => {
      if (api.saveBaseline) {
        await api.saveBaseline(report);
      } else {
        localStorage.setItem(storageKey, JSON.stringify(report));
        setLocalBaseline(report);
      }
    }, "已存为改前记录。复测时请使用同一接线、对端和设置。");
  }

  const sourceSelect = (
    <label>本机接口<select value={selected} onChange={event => {setSource(event.target.value);setConfirmed(false);}} disabled={!ready}>
      {!addresses.length && <option value="">{view ? "未找到局域网 IPv4" : "读取接口中…"}</option>}
      {addresses.map(address => <option key={address} value={address}>{masked ? "接口 " + (addresses.indexOf(address) + 1) : address}</option>)}
    </select></label>
  );

  return <section className="routeload" aria-label={title} data-task-controls={taskControls || undefined}>
    {otherRun && <p role="status">另一个测速入口有任务正在运行，可从任务栏返回或停止。</p>}

    {paired ? <details className="routeload-card routeload-receiver">
      <summary>{listener ? "接收端已开启" : "作为接收端开启"}</summary>
      {listener ? <>
        <p>{masked ? "已打码" : listener.address} · 校验码 <strong>{masked ? "••••" : listener.pin}</strong> · {listener.busy ? "正在测试" : "等待对端"}</p>
        {!masked && !!listener.ports?.length && <small>监听端口 {listener.ports.join("、")}，开启后空闲 30 分钟自动关闭。</small>}
        <div className="routeload-actions">
          <button type="button" disabled={!!action || masked} onClick={() => void run("copy", () => api.copy(listener.address + " · 校验码 " + listener.pin), "已复制接收地址与校验码。")}>复制地址与校验码</button>
          <button type="button" disabled={!!action} onClick={() => void run("receiver-stop", api.stopReceiver)}>停止接收端</button>
        </div>
      </> : <div className="routeload-actions routeload-receive-form">
        {sourceSelect}<button type="button" disabled={!ready || !selected} onClick={() => void run("receiver", () => api.receive(selected))}>开启接收端</button>
      </div>}
    </details> : <p className="routeload-help">限量下载您管理或获准使用的测速文件，同时观察网关。本轮反映路由器和宽带出口的综合表现。
      测百兆以上宽带建议填写至少 50 MB 的直链文件（如参数 bytes=50000000）。高速线路可适当调低限速，留出 3～4 秒采集网关样本。</p>}

    <form className="routeload-card" aria-label={paired ? "发起路由负载测试" : "发起单机测速"} onSubmit={event => {event.preventDefault();start();}}>
      {paired && <div className="routeload-fields">
        <label>场景<select value={scenario} disabled={!ready} onChange={event => {setScenario(event.target.value as Scenario);setConfirmed(false);}}>
          {scenarios.map(item => <option value={item.id} key={item.id}>{item.label}</option>)}
        </select></label>
        <label>力度<select value={mode} disabled={!ready} onChange={event => {setMode(event.target.value as Mode);setConfirmed(false);}}>
          <option value="low">低压模式 · 上班安全测</option>
          <option value="extreme">狂暴模式 · 极限摸底</option>
        </select></label>
      </div>}
      <div className="routeload-fields">
        {paired ? <>
          <label>接收端 IP:端口<input {...networkInput} required value={targetInput} placeholder="192.168.1.20:37932" disabled={!ready}
            onChange={event => {setTargetInput(normalizeNetworkInput(event.target.value));setConfirmed(false);}} /></label>
          <label className="routeload-pin">四位校验码<input type="text" inputMode="numeric" autoComplete="off" maxLength={4} required pattern="[0-9]{4}" value={pin} disabled={!ready}
            onChange={event => {setPIN(event.target.value);setConfirmed(false);}} /></label>
        </> : <label>自有测速文件网址<input {...networkInput} required placeholder="http://192.168.1.20/test.bin 或 https://…" value={targetInput} disabled={!ready}
          onChange={event => {setTargetInput(event.target.value);setConfirmed(false);}} /></label>}
        <label className="routeload-limit">限速 Mbps（0 = 不限）<input type="number" min={0} max={500} step={1} value={limitInput}
          disabled={!ready} aria-invalid={!validLimit} onChange={event => {
            setLimitInput(event.target.value);
            setConfirmed(false);
          }} /></label>
      </div>
      {!validLimit && <small role="status">请填写 0 至 500 的整数。</small>}
      <details className="routeload-advanced">
        <summary>{paired ? "接口与伴随盯防（选填）" : "选择本机接口"}</summary>
        <div className="routeload-fields">
          {sourceSelect}
          {paired && <label>盯防 IP<input {...networkInput} value={guard} placeholder="电视墙或业务设备 IPv4" disabled={!ready}
            onChange={event => setGuard(normalizeNetworkInput(event.target.value))} /></label>}
        </div>
      </details>
      {paired && <small>测主路由时，把接收端插在光猫空闲的网口，发起端插主路由的 LAN 口。两台在同一网段时只测局域网交换。</small>}
      {requiresConfirmation && <label className={paired ? "routeload-consent routeload-risk" : "routeload-consent"}>
        <input type="checkbox" checked={confirmed} disabled={!ready} onChange={event => setConfirmed(event.target.checked)} />
        <span>{paired ? "狂暴模式可能导致在用路由器短暂卡顿或断流。我确认当前是下班窗口或独立测试环境。" :
          "我确认该测速地址由我管理或已获准用于测速。"}</span>
      </label>}
      {listener && <small>本机接收端开启时不能发起测试。请先在「路由负载」停止接收端。</small>}
      <div className="routeload-start">
        {running ? <button type="button" className="primary" disabled={!!action} onClick={() => void run("stop", api.stop)}>立即停止</button> :
          <button type="submit" className="primary" disabled={!canStart}>{action === "start" ? "正在启动…" : "开始测试"}</button>}
      </div>
    </form>

    {statusMessage && <p role="status">{statusMessage}</p>}

    {showResult && <section className="routeload-card routeload-results" aria-label={paired ? "路由负载测试结果" : "单机测速结果"}>
      {!!result?.warnings?.length && <p className="routeload-warning">测前提醒 · {result.warnings.join("；")}</p>}
      {running && <p role="status">{result?.confirming ? "当前档指标触线，正在追加观察…" :
        result?.current ? "正在测试 " + result.current + " 台" :
          !paired ? "正在限量下载并观察网关…" : "正在核对空载基线…"}</p>}
      {result && <>
        {!running && <>
          <h3>{reportValue(result)}</h3>
          <p>{limitText(result)}</p>
          {result.method === "paired" && result.atLeast && <p>本轮未测到路由器上限。</p>}
          {result.method === "single" && <>
            <p>单机结果包含路由器和宽带出口性能。</p>
            {result.conclusion && <p>{result.conclusion}</p>}
            {result.gatewayAvailable && <p>网关 P90 延迟 {format(result.gatewayBaselineMs, " ms")} → {format(result.gatewayP90Ms, " ms")}</p>}
          </>}
          {result.reason && result.reason !== result.conclusion && <p>{result.reason}</p>}
          {result.advice && <p>{result.advice}</p>}
          {matchesBaseline(result, baseline) && <p>改前 <strong>{reportValue(baseline)}</strong> → 本轮 <strong>{reportValue(result)}</strong></p>}
          <div className="routeload-actions">
            <button type="button" disabled={!!action || (result.method === "paired" ? !result.stable : !result.downloadedBytes)}
              onClick={() => saveBefore(result)}>存为改前对比</button>
            <button type="button" disabled={!!action} onClick={() => {
              const summary = reportSummary(result, baseline);
              void run("copy", () => api.copy(scrubAIText(summary, masked)), "已复制本轮结果。");
            }}>一键复制发群</button>
            <AskAIButton moduleName={title} summaryText={reportSummary(result, baseline)}
              suggestedQuestion="请按测试方式和各阶段表现判断瓶颈，并给出复核建议。" />
          </div>
        </>}
        {!!result.rows?.length && <RTTTable rows={result.rows} />}
      </>}
    </section>}
  </section>;
}
