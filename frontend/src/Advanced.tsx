import { readBatch } from "./DeviceSelection";
import { ScopeCursor, latencyTone } from "./ScopeCursor";
import { useEffect, useRef, useState } from "react";
import { ChartFrame } from "./ChartFrame";
import type { RescueAPI } from "./netcardRescue";
import type { DesktopAPI } from "./types";

type Target = {
  ip: string;
  name: string;
  group: string;
  protocol: string;
  port: number;
  role: string;
};
export type Workspace = {
  name: string;
  targets: Target[];
  payload: number;
  burst: number;
  camera: boolean;
  privacy: boolean;
  evidence: boolean;
  toast: boolean;
  sound: boolean;
  spikeMs: number;
  lossRounds: number;
};
type Metrics = {
  sent: number;
  received: number;
  loss: number;
  jitter: number;
  p95: number;
  median: number;
  min: number;
  max: number;
  mos: number;
  grade: string;
};
type Reading = { target: number; label: string; metrics: Metrics };
type Frame = { time: number; readings: Reading[]; findings: string[] };
type Mark = { time: number; note: string };
type Alert = {
  time: number;
  target: number;
  kind: string;
  message: string;
  evidence?: string;
};
type MonitorView = {
  workspace: Workspace;
  totals?: { sent:number; lost:number; currentMs:number; averageMs:number; lossPercent:number; lastDown:number; recentLoss:boolean }[];
  running: boolean;
  frames: Frame[];
  events: Alert[];
  marks: Mark[];
};
type Comparison = {
  target: number;
  label: string;
  before: Metrics;
  after: Metrics;
};
type Address = { ip: string; prefix: number; skip: boolean };
type Metric = { family: string; value: number; automatic: boolean };
type Route = {
  index: number;
  destination: string;
  nextHop: string;
  metric: number;
  interfaceMetric: number;
  protocol: string;
};
type Adapter = {
  ipv4Evidence?: {ip: string; prefix: number; prefixOrigin: string; suffixOrigin: string; addressState: string; classification: string}[];
  index: number;
  id: string;
  name: string;
  mac: string;
  status: string;
  speedMbps: number;
  duplex: string;
  wired: boolean;
  ipv4: boolean;
  dhcp: boolean;
  addresses: Address[];
  liveAddresses: string[];
  metrics: Metric[];
  gateways: Route[];
  dns: string[];
};
type Inventory = { admin: boolean; adapters: Adapter[]; routes: Route[] };
type Profile = {
  name: string;
  dhcp: boolean;
  addresses: Address[];
  gateway: string;
};
type Backup = { id: string; adapter: Adapter; time: string; mode: string };
type Change = {
  index: number;
  id: string;
  mode: string;
  profile?: Profile;
  metric?: Metric;
  target?: string;
  prefix?: number;
  backup?: string;
};
type SentinelView = {
  running: boolean;
  results: {
    time: string;
    name: string;
    level: string;
    message: string;
    smallRtt: number;
    largeRtt: number;
  }[];
};
export type AdvancedAPI = DesktopAPI & RescueAPI & {
  ImportMonitorIPs(text: string): Promise<Target[]>;
  ImportMonitor(text: string): Promise<Target[]>;
  MonitorGatewayExample(): Promise<string>;
  WorkspaceNames(): Promise<string[]>;
  SaveWorkspace(w: Workspace): Promise<void>;
  LoadWorkspace(name: string): Promise<Workspace>;
  MonitorPreset(
    kind: string,
    ip: string,
    dns: string,
    port: number,
  ): Promise<Workspace>;
  StartMonitor(w: Workspace): Promise<void>;
  StopMonitor(): Promise<void>;
  MonitorView(since: number): Promise<MonitorView>;
  MonitorPrivacy(enabled: boolean): Promise<void>;
  MonitorMark(note: string): Promise<Mark>;
  MonitorCompare(at: number, minutes: number): Promise<Comparison[]>;
  ExportMonitorPNG(target: number): Promise<string>;
  NetcardInventory(): Promise<Inventory>;
  NetcardProfiles(): Promise<Profile[]>;
  NetcardSaveProfile(p: Profile): Promise<void>;
  NetcardBackups(): Promise<Backup[]>;
  NetcardChange(c: Change, confirmed: boolean): Promise<Backup>;
  SetSentinel(enabled: boolean): Promise<void>;
  SentinelStatus(): Promise<SentinelView>;
  TestNotification(sound: boolean): Promise<void>;
};
export const advancedAPI = window.go?.main?.App as AdvancedAPI | undefined;
const empty: Workspace = {
  name: "现场监控",
  targets: [],
  payload: 1400,
  burst: 1,
  camera: false,
  privacy: true,
  evidence: false,
  toast: false,
  sound: false,
  spikeMs: 100,
  lossRounds: 3,
};
const date = (sec: number) => new Date(sec * 1000).toLocaleTimeString("zh-CN");
const fmt = (n: number) => n.toFixed(2);
function Fault({ error }: { error: string }) {
  return error ? (
    <div role="alert" className="banner warning">
      {error}
    </div>
  ) : null;
}
function Panel({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section className="panel alpha-panel">
      <div className="panel-title">{title}</div>
      {children}
    </section>
  );
}
function Toggle({
  label,
  value,
  change,
  disabled,
}: {
  label: string;
  value: boolean;
  change: (v: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <label className="alpha-toggle">
      <input
        type="checkbox"
        checked={value}
        onChange={(e) => change(e.target.checked)}
        disabled={disabled}
      />
      {label}
    </label>
  );
}

export function MonitorPage({
  command,
  seed = "",
  compact = false,
  changeCompact = () => {},
}: {
  command?: (s: string) => void;
  seed?: string;
  compact?: boolean;
  changeCompact?: (v: boolean) => void;
} = {}) {
  const api = advancedAPI;
  const [draft, setDraft] = useState<Workspace>(empty);
  const draftTouched = useRef(false);
  const lastAlert = useRef(Math.floor(Date.now() / 1000));
  const [view, setView] = useState<MonitorView>();
  const [names, setNames] = useState<string[]>([]);
  const [paste, setPaste] = useState("");
  const [plainIPs, setPlainIPs] = useState(() => readBatch("monitor").map(d=>d.ip).join("\n"));
  const [statusSort,setStatusSort] = useState(true);
  const [hideBatchIPs,setHideBatchIPs] = useState(false);
  const [ip, setIP] = useState("");
  const [publicDNS, setPublicDNS] = useState("1.1.1.1");
  const [port, setPort] = useState(554);
  const [error, setError] = useState("");
  const [ok, setOK] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState("");
  const [minutes, setMinutes] = useState(2);
  const [comp, setComp] = useState<Comparison[]>([]);
  const [compareAt, setCompareAt] = useState<number>();
  const [span, setSpan] = useState(120);
  const [pin, setPin] = useState<number>();
  const [pngTarget, setPNGTarget] = useState(0);
  const cursor = useRef(0);
  const generation = useRef(0);
  const running = !!view?.running;
  useEffect(() => {
    const ip = draft.targets[0]?.ip;
    if (command)
      command(
        ip
          ? "netpulse-cli monitor -target '" +
              ip.replaceAll("'", "''") +
              "' -seconds 5"
          : "netpulse-cli monitor -h",
      );
  }, [command, draft.targets]);
  useEffect(() => {
    if (!seed || running) return;
    draftTouched.current = true;
    setDraft((v) =>
      v.targets.some((t) => t.ip === seed)
        ? v
        : {
            ...v,
            targets: [
              ...v.targets,
              {
                ip: seed,
                name: seed,
                group: "现场",
                protocol: "icmp",
                port: 0,
                role: "",
              },
            ],
          },
    );
  }, [seed, running]);
  const set = <K extends keyof Workspace>(key: K, value: Workspace[K]) =>
    setDraft((v) => ({ ...v, [key]: value }));
  async function act(fn: () => Promise<void>) {
    draftTouched.current = true;
    setBusy(true);
    setError("");
    setOK("");
    try {
      await fn();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    if (!api) return;
    let active = true,
      timer: number;
    void api
      .WorkspaceNames()
      .then(async (v) => {
        if (!active) return;
        setNames(v || []);
        if (v?.length || draftTouched.current) return;
        const ip = await api.MonitorGatewayExample();
        if (!active || !ip || draftTouched.current) return;
        setDraft((d) =>
          d.targets.length
            ? d
            : {
                ...d,
                targets: [
                  {
                    ip,
                    name: "默认网关",
                    group: "本机出口",
                    protocol: "icmp",
                    port: 0,
                    role: "gateway",
                  },
                ],
              },
        );
      })
      .catch(() => {});
    const poll = async () => {
      try {
        const requested = generation.current;
        const next = await api.MonitorView(cursor.current);
        if (!active) return;
        if (requested === generation.current) {
          const newest = next.events?.[next.events.length - 1];
          if (newest && newest.time > lastAlert.current) {
            lastAlert.current = newest.time;
            window.dispatchEvent(new Event("netpulse-monitor-alert"));
          }

          const added = next.frames || [];
          if (added.length) cursor.current = added[added.length - 1].time;
          setView((old) => ({
            ...next,
            frames: [...(old?.frames || []), ...added]
              .filter((f, i, a) => i === 0 || f.time > a[i - 1].time)
              .slice(-3600),
          }));
          if (next.running) setDraft(next.workspace);
        }
      } catch (e) {
        if (active) setError(String(e));
      }
      if (active) timer = window.setTimeout(poll, 950);
    };
    void poll();
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [api]);
  useEffect(() => {
    if (!api || compareAt === undefined) return;
    let live = true;
    void api
      .MonitorCompare(compareAt, minutes)
      .then((v) => {
        if (live) setComp(v || []);
      })
      .catch((e) => {
        if (live) setError(String(e));
      });
    return () => {
      live = false;
    };
  }, [api, compareAt, minutes, view?.frames.length, view?.frames.at(-1)?.time]);
  if (!api)
    return (
      <Panel title="多目标同屏监控">
        <p>连接桌面后端后可用。</p>
      </Panel>
    );
  const locked = busy || running;
  const marks = view?.marks || [];
  const frames = view?.frames || [];
  const last = frames.at(-1);
  const focusFrame =
    pin === undefined ? last : frames.find((f) => f.time === pin);
  const timeTo =
    pin === undefined
      ? last?.time || Math.floor(Date.now() / 1000)
      : pin + Math.floor(span / 2);
  const timeFrom = timeTo - span + 1;
  const active = view?.workspace?.targets?.length ? view.workspace : draft;
  const hidden = (t: Target | undefined, index: number) =>
    !t
      ? "目标 " + (index + 1)
      : active.privacy
        ? "目标 " + (index + 1)
        : (t.name && t.name !== t.ip ? t.name + " · " + t.ip : t.ip);
  const toggle = (
    key: "privacy" | "evidence" | "toast" | "sound",
    label: string,
  ) => (
    <Toggle
      label={label}
      value={draft[key]}
      change={(v) => set(key, v)}
      disabled={locked}
    />
  );
  if (compact) {
    const latest = view?.frames?.at(-1);
    const rows = (
      view?.workspace?.targets?.length ? view.workspace.targets : draft.targets
    )
      .map((t, i) => ({
        t,
        i,
        m: latest?.readings.find((r) => r.target === i && r.label === "主探测")
          ?.metrics,
      }))
      .sort(
        (a, b) =>
          (b.m?.loss || 0) - (a.m?.loss || 0) ||
          (b.m?.median || 0) - (a.m?.median || 0),
      );
    return (
      <section className="compact-monitor">
        <header>
          <h2>监控挂机视图</h2>
          <span>
            {running ? "正在监控" : "监控已停止"} · {rows.length} 个目标
          </span>
          <button onClick={() => changeCompact(false)}>返回完整视图</button>
        </header>
        {rows.map(({ t, i, m }) => (
          <div
            key={i}
            className="watch-line"
            data-tone={m ? latencyTone(m.median, m.loss > 0) : "muted"}
          >
            <i />
            <strong>{hidden(t, i)}</strong>
            <b>{m?.received ? fmt(m.median) + " ms" : "—"}</b>
            <progress max="100" value={m?.loss || 0} />
            <span>{m ? fmt(m.loss) + "% 丢包" : "待采样"}</span>
          </div>
        ))}
        {!rows.length && <p>请在完整视图中添加监控目标。</p>}
      </section>
    );
  }
  return (
    <div className="alpha-stack">
      <div className="monitor-mode">
        <button onClick={() => changeCompact(true)}>精简挂机视图 ↗</button>
      </div>
      <Panel title="批量长 Ping">
        <label>目标 IP（最多 24 台）
          <textarea rows={3} value={plainIPs} disabled={locked} onChange={e=>setPlainIPs(e.target.value)} placeholder="每行一个 IP，也可用空格、逗号或 192.168.2.10-30"/>
        </label>
        <div className="alpha-controls"><button className="primary" disabled={locked || !plainIPs.trim()} onClick={()=>void act(async()=>{
          const targets=await api.ImportMonitorIPs(plainIPs);
          const workspace={...draft,name:"批量长 Ping",targets,payload:32,burst:1,camera:false,privacy:hideBatchIPs};
          await api.StartMonitor(workspace);
          cursor.current=0;generation.current++;setDraft(workspace);
          setView({workspace,running:true,frames:[],events:[],marks:[]});
          setPin(undefined);setCompareAt(undefined);setComp([]);
        })}>开始批量长 Ping</button>
        <button disabled={!running || busy} onClick={()=>void act(async()=>{await api.StopMonitor();setView(v=>v && {...v,running:false})})}>停止批量长 Ping</button>
        <label><input type="checkbox" disabled={locked} checked={hideBatchIPs} onChange={e=>setHideBatchIPs(e.target.checked)}/>本次隐藏目标地址</label></div>
        {!!view?.totals?.length && <>
          <label><input type="checkbox" checked={statusSort} onChange={e=>setStatusSort(e.target.checked)}/>按状态排序，丢包置顶</label>
          <div className="table-scroll"><table><thead><tr>{["目标","状态","当前延迟","平均延迟","累计丢包","丢包率","最近断线"].map(s=><th key={s}>{s}</th>)}</tr></thead><tbody>
          {view.totals.map((stats,i)=>({stats,i})).sort((a,b)=>statusSort ? Number(b.stats.recentLoss)-Number(a.stats.recentLoss) || b.stats.lossPercent-a.stats.lossPercent || a.i-b.i : a.i-b.i).map(({stats:s,i})=><tr key={i} style={s.recentLoss?{color:"var(--danger)"}:undefined}>
            <td>{hidden(active.targets[i],i)}</td><td>{!s.sent?"等待回包":s.currentMs<0?"无响应":s.recentLoss?"本轮丢包":"在线"}</td>
            <td>{s.sent && s.currentMs>=0 ? fmt(s.currentMs)+" ms":"—"}</td><td>{s.sent>s.lost?fmt(s.averageMs)+" ms":"—"}</td>
            <td>{s.lost} / {s.sent}</td><td>{fmt(s.lossPercent)}%</td><td>{s.lastDown?date(s.lastDown):"—"}</td>
          </tr>)}</tbody></table></div>
        </>}
      </Panel>
      <Panel title="工作区">
        <div className="alpha-controls">
          <label>
            名称{" "}
            <input
              value={draft.name}
              onChange={(e) => set("name", e.target.value)}
              disabled={locked}
            />
          </label>
          <label>
            已保存{" "}
            <select
              value=""
              disabled={locked}
              onChange={(e) => {
                const name = e.target.value;
                if (name)
                  void act(async () => setDraft(await api.LoadWorkspace(name)));
              }}
            >
              <option value="">选择工作区</option>
              {names.map((n) => (
                <option key={n}>{n}</option>
              ))}
            </select>
          </label>
          <button
            disabled={locked}
            onClick={() =>
              void act(async () => {
                await api.SaveWorkspace(draft);
                setNames(await api.WorkspaceNames());
                setOK("工作区已保存");
              })
            }
          >
            保存工作区
          </button>
          <button
            data-probe-start={running ? undefined : true}
            data-probe-stop={running ? true : undefined}
            className="alpha-primary"
            disabled={busy || (!running && !draft.targets.length)}
            onClick={() =>
              void act(async () => {
                if (running) {
                  await api.StopMonitor();
                  setView((v) => v && { ...v, running: false });
                  return;
                }
                await api.StartMonitor(draft);
                cursor.current = 0;
                generation.current++;
                setView({
                  workspace: draft,
                  running: true,
                  frames: [],
                  events: [],
                  marks: [],
                });
                setPin(undefined);
                setCompareAt(undefined);
                setComp([]);
              })
            }
          >
            {running ? "停止监控" : "开始监控"}
          </button>
          {!running && !draft.targets.length && (
            <span role="status" className="text-amber">
              请先导入目标或选择已有工作区，再开始监控。
            </span>
          )}
          <Toggle
            label="隐私打码"
            value={draft.privacy}
            change={(v) => {
              set("privacy", v);
              if (running)
                void api
                  .MonitorPrivacy(v)
                  .then(() =>
                    setView(
                      (old) =>
                        old && {
                          ...old,
                          workspace: { ...old.workspace, privacy: v },
                        },
                    ),
                  )
                  .catch((e) => setError(String(e)));
            }}
            disabled={busy}
          />
        </div>
        <details open={!running} className="alpha-workspace-options">
          <summary>目标、阈值与告警设置</summary>
          <details open={!running}>
            <summary>导入 CSV 或表格文本</summary>
            <label className="alpha-block">
              CSV 列顺序：IP、名称、分组、协议、端口
              <textarea
                rows={4}
                disabled={locked}
                value={paste}
                onChange={(e) => setPaste(e.target.value)}
                placeholder={
                  "IP,名称,分组,协议,端口\n192.168.1.20,摄像头1,北区光口,icmp,\n192.168.1.1,核心管理,核心,tcp,443"
                }
              />
            </label>
            <label className="alpha-block">
              打开 CSV / TSV{" "}
              <input
                type="file"
                accept=".csv,.tsv,.txt"
                disabled={locked}
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  e.target.value = "";
                  if (!file) return;
                  void act(async () => {
                    if (file.size > 96 * 1024) throw new Error("导入文件过大");
                    setPaste(await file.text());
                  });
                }}
              />
            </label>
            <button
              disabled={locked || !paste.trim()}
              onClick={() =>
                void act(async () => {
                  set("targets", await api.ImportMonitor(paste));
                  set("camera", false);
                  setOK("目标已导入");
                })
              }
            >
              导入到当前工作区
            </button>
            <p className="subtle">
              最多 24 个单播 IP。ICMP、TCP、DNS 可混合使用。汇聚 /
              核心管理目标的分组名请包含「汇聚」或「核心」。
            </p>
          </details>
          {!!draft.targets.length && (
            <button
              disabled={locked}
              onClick={() => {
                draftTouched.current = true;
                set("targets", []);
              }}
            >
              清空草稿目标
            </button>
          )}
          {!!draft.targets.length && (
            <div className="table-scroll alpha-targets">
              <table>
                <thead>
                  <tr>
                    <th>目标</th>
                    <th>分组</th>
                    <th>协议 / 端口</th>
                  </tr>
                </thead>
                <tbody>
                  {draft.targets.map((t, i) => (
                    <tr key={i}>
                      <td>
                        {draft.privacy
                          ? "目标 " + (i + 1)
                          : (t.name && t.name !== t.ip ? t.name + " · " + t.ip : t.ip)}
                      </td>
                      <td>{draft.privacy ? "分组已隐藏" : t.group}</td>
                      <td>
                        {t.protocol.toUpperCase()} {t.port || ""}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <div className="alpha-controls">
            <label>
              ICMP 载荷 B{" "}
              <input
                type="number"
                min={1}
                max={1400}
                value={draft.payload}
                disabled={locked || draft.camera}
                onChange={(e) => set("payload", +e.target.value)}
              />
            </label>
            <label>
              每秒突发包数{" "}
              <input
                type="number"
                min={1}
                max={8}
                value={draft.burst}
                disabled={locked}
                onChange={(e) => set("burst", +e.target.value)}
              />
            </label>
            <label>
              尖峰阈值 ms{" "}
              <input
                type="number"
                min={1}
                max={5000}
                value={draft.spikeMs}
                disabled={locked}
                onChange={(e) => set("spikeMs", +e.target.value)}
              />
            </label>
            <label>
              连续丢包轮数{" "}
              <input
                type="number"
                min={1}
                max={30}
                value={draft.lossRounds}
                disabled={locked}
                onChange={(e) => set("lossRounds", +e.target.value)}
              />
            </label>
          </div>
          <div className="alpha-controls">
            {toggle("toast", "Windows Toast")}
            {toggle("sound", "提示音")}
            {toggle("evidence", "异常时保存 PNG + MTR")}
            <button
              disabled={busy}
              onClick={() =>
                void act(async () => {
                  await api.TestNotification(draft.sound);
                  setOK("已提交测试通知，请查看 Windows 通知中心");
                })
              }
            >
              测试通知
            </button>
          </div>
        </details>
      </Panel>
      {!running && (
        <Panel title="一键卡顿专查">
          <div className="alpha-controls">
            <label>
              业务目标 / 摄像头 IP{" "}
              <input
                value={ip}
                onChange={(e) => setIP(e.target.value)}
                placeholder="单播 IPv4"
              />
            </label>
            <label>
              公网 DNS{" "}
              <input
                value={publicDNS}
                onChange={(e) => setPublicDNS(e.target.value)}
              />
            </label>
            <label>
              监控端口{" "}
              <select value={port} onChange={(e) => setPort(+e.target.value)}>
                {[554, 80, 8000, 37777].map((p) => (
                  <option key={p}>{p}</option>
                ))}
              </select>
            </label>
            {(
              [
                ["office", "上网 / 办公卡顿专查"],
                ["dnsweb", "网页打不开 / DNS 专查"],
                ["camera", "监控摄像头 / 视频流卡顿专查"],
              ] as const
            ).map(([key, label]) => (
              <button
                disabled={locked || (key !== "dnsweb" && !ip.trim())}
                key={key}
                onClick={() =>
                  void act(async () => {
                    const preset = await api.MonitorPreset(
                      key,
                      ip,
                      publicDNS,
                      port,
                    );
                    const w = {
                      ...preset,
                      privacy: draft.privacy,
                      toast: draft.toast,
                      sound: draft.sound,
                      evidence: draft.evidence,
                    };
                    await api.StartMonitor(w);
                    setDraft(w);
                    setView({
                      workspace: w,
                      running: true,
                      frames: [],
                      events: [],
                      marks: [],
                    });
                    setPin(undefined);
                    setCompareAt(undefined);
                    setComp([]);
                    cursor.current = 0;
                    generation.current++;
                  })
                }
              >
                {label}
              </button>
            ))}
          </div>
          <p className="subtle">
            办公室专查会探测所填公网 DNS。摄像头专查并行发送 DF 大包、64B
            小包和所选 TCP 握手。DNS 专查同时测试网关、系统 / 阿里 / 腾讯 DNS
            和百度 HTTPS。
          </p>
        </Panel>
      )}
      <Fault error={error} />
      {ok && (
        <p role="status" className="text-green">
          {ok}
        </p>
      )}
      <ChartFrame title="对齐时间轴">
        <div className="alpha-panel">
          <div className="alpha-controls">
            <label>
              范围{" "}
              <select value={span} onChange={(e) => setSpan(+e.target.value)}>
                {[60, 120, 300, 900, 3600].map((n) => (
                  <option key={n} value={n}>
                    {n / 60} 分钟
                  </option>
                ))}
              </select>
            </label>
            {pin !== undefined && (
              <button onClick={() => setPin(undefined)}>返回实时</button>
            )}
            <input
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder="例如：拔掉 3 号光纤"
              maxLength={80}
            />
            <button
              disabled={!running || busy}
              onClick={() =>
                void act(async () => {
                  const m = await api.MonitorMark(note);
                  setCompareAt(m.time);
                  setNote("");
                })
              }
            >
              打标记
            </button>
            <label>
              证据目标{" "}
              <select
                value={pngTarget}
                onChange={(e) => setPNGTarget(+e.target.value)}
              >
                {(active.targets || []).map((t, i) => (
                  <option key={i} value={i}>
                    {hidden(t, i)}
                  </option>
                ))}
              </select>
            </label>
            <button
              disabled={!last || busy}
              onClick={() =>
                void act(async () => {
                  const p = await api.ExportMonitorPNG(pngTarget);
                  if (p) setOK("波形已保存到 " + p);
                })
              }
            >
              导出 PNG
            </button>
          </div>
          {last && (
            <div className="alpha-axis">
              <span>{date(timeFrom)}</span>
              <span>{date(timeTo)}</span>
            </div>
          )}
          {last && (
            <p className="subtle">
              绿线：中位延迟 · 蓝色虚线：抖动 · 红线：丢包 · 黄色竖线：标记
              {active.camera
                ? " · 紫线：1400B 高频 · 淡蓝线：64B · 橙线：TCP"
                : ""}
            </p>
          )}
          {!!last &&
            active.targets.map((t, i) => (
              <div className="alpha-series" key={i}>
                <div>
                  <strong>{hidden(t, i)}</strong>
                  {!active.privacy && (
                    <span className="subtle"> · {t.group}</span>
                  )}
                </div>
                <MonitorChart
                  frames={frames}
                  from={timeFrom}
                  to={timeTo}
                  target={i}
                  marks={marks}
                />
                <div className="alpha-values">
                  {(focusFrame?.readings || [])
                    .filter((r) => r.target === i)
                    .map((r) => (
                      <span
                        key={r.label}
                        data-tone={latencyTone(
                          r.metrics.median,
                          r.metrics.loss > 0,
                        )}
                      >
                        {r.label} · 丢包 {fmt(r.metrics.loss)}% · 抖动{" "}
                        {fmt(r.metrics.jitter)}ms · P95 {fmt(r.metrics.p95)}ms ·
                        MOS {fmt(r.metrics.mos)}
                      </span>
                    ))}
                </div>
              </div>
            ))}
          {!last && (
            <p className="subtle">
              开始监控后，各目标在同一秒对齐显示。红色竖线表示丢包，黄色竖线表示操作标记。
            </p>
          )}
          {(focusFrame?.findings || []).map((f, i) => (
            <div className="banner alpha-danger" key={i}>
              {active.privacy && f.includes(" 同秒")
                ? f.slice(f.indexOf(" 同秒") + 1)
                : f}
            </div>
          ))}
        </div>
      </ChartFrame>
      <Panel title="操作标记 A/B 对比">
        <div className="alpha-controls">
          <label>
            标记{" "}
            <select
              value={compareAt ?? ""}
              onChange={(e) =>
                setCompareAt(e.target.value ? +e.target.value : undefined)
              }
            >
              <option value="">选择标记</option>
              {marks.map((m, i) => (
                <option key={i} value={m.time}>
                  {date(m.time)} {m.note}
                </option>
              ))}
            </select>
          </label>
          <label>
            前后各{" "}
            <input
              type="number"
              min={1}
              max={30}
              value={minutes}
              onChange={(e) =>
                setMinutes(Math.min(30, Math.max(1, +e.target.value)))
              }
            />{" "}
            分钟
          </label>
        </div>
        {compareAt !== undefined && (
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>目标</th>
                  <th>前：丢包 / 抖动 / P95 / MOS</th>
                  <th>后：丢包 / 抖动 / P95 / MOS</th>
                </tr>
              </thead>
              <tbody>
                {comp.map((c, i) => (
                  <tr key={i}>
                    <td>
                      {hidden(active.targets[c.target], c.target)} · {c.label}
                    </td>
                    <td>{metricsLine(c.before)}</td>
                    <td>{metricsLine(c.after)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
      <Panel title="异常事件">
        <ul className="alpha-events">
          {[...(view?.events || [])].reverse().map((a, i) => (
            <li key={i}>
              <button onClick={() => setPin(a.time)}>
                {date(a.time)} · {hidden(active.targets[a.target], a.target)}
              </button>{" "}
              <span
                className={
                  a.kind === "recovered"
                    ? "text-green"
                    : a.kind === "arp" || a.kind === "loss"
                      ? "alpha-level-red"
                      : "text-amber"
                }
              >
                {a.message}
              </span>
              {a.evidence && (
                <small className="alpha-block">{a.evidence}</small>
              )}
            </li>
          ))}
        </ul>
        {!view?.events?.length && (
          <p className="subtle">暂无达到阈值的事件。</p>
        )}
      </Panel>
    </div>
  );
}

function metricsLine(m: Metrics) {
  return m.sent
    ? fmt(m.loss) +
        "% / " +
        fmt(m.jitter) +
        "ms / " +
        fmt(m.p95) +
        "ms / " +
        fmt(m.mos) +
        "（" +
        m.sent +
        " 包）"
    : "等待采样";
}
function MonitorChart({
  frames,
  from,
  to,
  target,
  marks,
}: {
  frames: Frame[];
  from: number;
  to: number;
  target: number;
  marks: Mark[];
}) {
  const points = frames.filter((f) => f.time >= from && f.time <= to);
  const width = 1000,
    height = 340,
    x = (t: number) => (width * (t - from)) / Math.max(1, to - from);
  const maxValue = Math.max(
    1,
    ...points.map((f) =>
      Math.max(
        0,
        ...f.readings
          .filter((r) => r.target === target)
          .map((r) => r.metrics.max),
      ),
    ),
  );
  const y = (ms: number) => 278 - (256 * ms) / maxValue;
  const keys = ["主探测", "64B", "TCP", "1400B 高频"];
  const colors = [
    "var(--accent)",
    "var(--info)",
    "var(--warning)",
    "var(--pink)",
  ];
  let jitterPath = "",
    previous = -2;
  for (const f of points) {
    const r = f.readings.find(
      (v) => v.target === target && v.label === "主探测",
    );
    if (!r || !r.metrics.received) {
      previous = -2;
      continue;
    }
    jitterPath +=
      (f.time === previous + 1 ? "L" : "M") +
      x(f.time) +
      " " +
      y(r.metrics.jitter) +
      " ";
    previous = f.time;
  }
  return (
    <svg
      preserveAspectRatio="none"
      className="alpha-chart"
      viewBox={"0 0 " + width + " " + height}
      role="img"
      aria-label="同秒对齐的目标延迟和丢包"
    >
      {[22, 108, 193, 278, 317].map((n) => (
        <line key={n} x1={0} x2={width} y1={n} y2={n} stroke="var(--line)" />
      ))}
      {keys.map((key, k) => {
        let path = "",
          prev = -2;
        for (const f of points) {
          const r = f.readings.find(
            (v) => v.target === target && v.label === key,
          );
          if (!r?.metrics.received) {
            prev = -2;
            continue;
          }
          path +=
            (f.time === prev + 1 ? "L" : "M") +
            x(f.time) +
            " " +
            y(r.metrics.median) +
            " ";
          prev = f.time;
        }
        return (
          <path
            key={key}
            d={path}
            fill="none"
            stroke={colors[k]}
            strokeWidth="2"
            vectorEffect="non-scaling-stroke"
          />
        );
      })}
      <path
        d={jitterPath}
        fill="none"
        stroke="var(--info)"
        strokeWidth="1.6"
        strokeDasharray="4 3"
        vectorEffect="non-scaling-stroke"
      />
      {points.map((f) => {
        const r = f.readings.find(
          (v) => v.target === target && v.label === "主探测",
        );
        return (
          !!r?.metrics.loss && (
            <line
              key={f.time}
              x1={x(f.time)}
              x2={x(f.time)}
              y1={317}
              y2={317 - (28 * r.metrics.loss) / 100}
              stroke="var(--danger)"
              strokeWidth="3"
            ></line>
          )
        );
      })}
      {marks
        .filter((m) => m.time >= from && m.time <= to)
        .map((m, i) => (
          <line
            key={i}
            x1={x(m.time)}
            x2={x(m.time)}
            y1={0}
            y2={318}
            stroke="var(--warning)"
            strokeDasharray="4 3"
          ></line>
        ))}
      <text x="8" y="13" fill="var(--secondary)" fontSize="12">
        {fmt(maxValue)} ms
      </text>
      <ScopeCursor
        points={points.map((f) => {
          const r = f.readings.find(
            (v) => v.target === target && v.label === "主探测",
          );
          return {
            x: x(f.time),
            value: r?.metrics.received ? r.metrics.median : undefined,
            heading: date(f.time),
            detail: "丢包 " + (r?.metrics.loss ?? 0) + "%",
          };
        })}
        width={width}
        top={20}
        bottom={317}
        y={y}
      />
    </svg>
  );
}
