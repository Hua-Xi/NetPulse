import {L3Inventory, type L3API} from "./L3Inventory";
import {currentSubnet24} from "./localNetwork";
import { cleanTargetList } from "./targets";
import { estimateScan } from "./estimate";
import { errorText } from "./format";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Help } from "./glossary";
import ranked from "../../internal/scanner/tcp_rank.txt?raw";
export type BatchConfig = {
  targets: string;
  ports: string;
  exclude: string;
  excludePorts: string;
  preset: string;
  speed: number;
  concurrency: number;
  timeoutMs: number;
  intervalMs: number;
  udp: boolean;
  noPing: boolean;
};
type Status = {
  running: boolean;
  id: string;
  error: string;
  progress: {
    stage: string;
    total: number;
    done: number;
    hosts: number;
    online: number;
  };
};
type API = {
  RunLiveScan(c: BatchConfig): Promise<string>;
  LiveScanStatus(): Promise<Status>;
  SetBatchPermit(c: BatchConfig): Promise<BatchConfig>;
  CancelServiceCheck(): Promise<void>;
};
const api = window.go?.main?.App as unknown as API | undefined;
const binding = window.go?.main?.App as unknown as {
  StartL3Inventory: L3API["start"]; L3InventoryStatus: L3API["status"]; StopL3Inventory: L3API["stop"]; L3InventoryCandidates:L3API["candidates"];
} | undefined;
const l3API:L3API = {
  start:c=>binding!.StartL3Inventory(c),stop:()=>binding!.StopL3Inventory(),status:()=>binding!.L3InventoryStatus(),candidates:()=>binding!.L3InventoryCandidates()
};
const camera = "22,23,80,161,443,554,3389,8000,8080,8443,34567,37777";
const ranks = ranked.trim().split(/\s+/);
const initial: BatchConfig = {
  targets: "",
  ports: "",
  exclude: "",
  excludePorts: "",
  preset: "hosts",
  speed: 2,
  concurrency: 0,
  timeoutMs: 0,
  intervalMs: 0,
  udp: false,
  noPing: false,
};
const profiles = [
  [2, 1500, 100],
  [8, 900, 30],
  [24, 700, 12],
  [48, 500, 5],
];
const quote = (s: string) => "'" + s.replace(/'/g, "''") + "'";
const tokens = (s: string) =>
  s
    .trim()
    .split(/[\s,]+/)
    .filter(Boolean);
function portMatch(s: string, n: number) {
  return tokens(s).some((part) => {
    const [a, b] = part.split("-").map(Number);
    return n >= a && n <= (b ?? a);
  });
}
export function preview(c: BatchConfig) {
  const [workers, timeout, interval] = profiles[c.speed - 1];
  const hosts = [...tokens(c.targets), ...tokens(c.exclude)];
  if (hosts.some((v) => !/^[a-zA-Z0-9:][a-zA-Z0-9.%:/_-]*$/.test(v)))
    return "请先修正目标或排除地址";
  const args = ["nmap"];
  if (c.preset === "hosts") args.push("-sn");
  else {
    args.push("-sT");
    if (c.noPing || c.preset === "no_ping") args.push("-Pn");
    const udp = c.udp
      ? [53, 123, 161, 500].filter(
          (n) =>
            (!c.ports || portMatch(c.ports, n)) &&
            !portMatch(c.excludePorts, n),
        )
      : [];
    if (udp.length) args.push("-sU");
    const top = c.preset === "top1000" ? 1000 : 100;
    if (!udp.length && !c.ports && !c.excludePorts && c.preset !== "camera")
      args.push("--top-ports", String(top));
    else {
      const ps =
        c.ports.trim() ||
        (c.preset === "camera" ? camera : ranks.slice(0, top).join(","));
      args.push(
        "-p",
        quote(udp.length ? "T:" + ps + ",U:" + udp.join(",") : ps),
      );
    }
  }
  args.push(
    "-T" + c.speed,
    "--max-parallelism",
    String(c.concurrency || workers),
    "--max-rtt-timeout",
    (c.timeoutMs || timeout) + "ms",
    "--max-rate",
    String(1000 / (c.intervalMs || interval)),
  );
  if (c.excludePorts.trim())
    args.push("--exclude-ports", quote(c.excludePorts));
  if (c.exclude.trim())
    args.push("--exclude", quote(tokens(c.exclude).join(",")));
  args.push(...tokens(c.targets).map(quote));
  return args.join(" ");
}
export function LiveScan({
  command,
  select,
  primary = true, controls, children, onCollapse,
}: {
  primary?: boolean; controls?: ReactNode; children?: ReactNode; onCollapse?: () => void;
  command: (v: string) => void;
  select: (id: string) => void;
}) {
  const [c, set] = useState(initial),
    [status, setStatus] = useState<Status>(),
    [pending, setPending] = useState(false),
    [pollError, setPollError] = useState(""),
    [msg, say] = useState("");
  const advancedPane = useRef<HTMLDetailsElement>(null);
  const inventoryPane = useRef<HTMLDetailsElement>(null);
  useEffect(()=>{
    const open=()=>{if(inventoryPane.current && advancedPane.current){advancedPane.current.open=true;inventoryPane.current.open=true;inventoryPane.current.scrollIntoView({block:"nearest"})}};
    window.addEventListener("netpulse-open-l3",open);
    let live=true;
    if(binding?.L3InventoryStatus)void binding.L3InventoryStatus().then(s=>{if(live&&s.running)open()}).catch(()=>{});
    return ()=>{live=false;window.removeEventListener("netpulse-open-l3",open)};
  },[]);
  const busy = pending || !!status?.running;
  const field = <K extends keyof BatchConfig>(k: K, v: BatchConfig[K]) =>
    set((old) => ({ ...old, [k]: v }));
  useEffect(() => {
    if (primary) command(preview(c));
  }, [c, command, primary]);
  useEffect(() => {
    if (!api) return;
    let alive = true,
      timer: ReturnType<typeof setTimeout>;
    let running = false;
    async function poll() {
      try {
        const s = await api!.LiveScanStatus();
        if (!alive) return;
        setStatus(s);
        setPollError("");
        if (running && !s.running && s.id) select(s.id);
        running = s.running;
      } catch (e) {
        if (alive) setPollError(errorText(e));
      } finally {
        if (alive) timer = setTimeout(() => void poll(), 300);
      }
    }
    void poll();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [select]);
  async function start(currentNetwork = false) {
    if (!api || busy) return;
    setPending(true);
    say("");
    try {
      const config = currentNetwork ? { ...initial, targets: await currentSubnet24() } : c;
      if (currentNetwork) set(config);
      const id = await api.RunLiveScan(config);
      select(id);
      say("扫描结果已保存到本机历史");
    } catch (e) {
      say(String(e).includes("context canceled") ? "扫描已停止" : String(e));
    } finally {
      setPending(false);
    }
  }
  const help = (label: string, description: string) => (
    <Help field={label} text={description} />
  );
  const num = (
    k: "concurrency" | "timeoutMs" | "intervalMs",
    label: string,
    tip: string,
    min: number,
    max: number,
    placeholder: number,
  ) => (
    <label>
      {label} {help(label, tip)}
      <input
        type="number"
        min={min}
        max={max}
        value={c[k] || ""}
        placeholder={String(placeholder)}
        onChange={(e) => field(k, Number(e.target.value))}
      />
    </label>
  );
  const hostOnly = c.preset === "hosts",
    profile = profiles[c.speed - 1],
    pr = status?.progress;
  return (
    <div className="live-scan">
      {primary && <>
        <fieldset disabled={busy}>
          <button className="alpha-primary" disabled={!api || busy} onClick={() => void start(true)}>一键发现局域网设备</button>
          <label className="alpha-block">
            扫描目标
            <textarea
              rows={3}
              aria-label="扫描目标"
              value={c.targets}
              placeholder={
                "每行一个 IP、域名或网段范围（如 192.168.1.0/24 或 10.10.20.1-50）"
              }
              onChange={(e) => field("targets", e.target.value)}
              onBlur={(e) => field("targets", cleanTargetList(e.target.value))}
            />
          </label>
          <button type="button" disabled={busy} onClick={async()=>{try{field("targets",await currentSubnet24());say("")}catch(e){say(String(e))}}}>填入当前网段</button>
        </fieldset>
        <div className="alpha-controls">
          <button
            className="alpha-primary"
            disabled={!api || busy || !c.targets.trim()}
            data-probe-start
            onClick={() => void start()}
          >
            开始实时扫描
          </button>
          <small className="scan-estimate" aria-live="polite">
            {estimateScan(
              c.targets,
              c.exclude,
              c.ports ||
                (c.preset === "camera"
                  ? camera
                  : ranks
                      .slice(0, c.preset === "top1000" ? 1000 : 100)
                      .join(",")),
              c.excludePorts,
              hostOnly,
            )}
          </small>
          {busy && (
            <button
              data-probe-stop
              onClick={() =>
                void api?.CancelServiceCheck().catch((e) => say(String(e)))
              }
            >
              停止扫描
            </button>
          )}
          {!hostOnly && (
            <button
              disabled={!api || busy || !c.targets.trim()}
              onClick={() =>
                void api!
                  .SetBatchPermit(c)
                  .then((p) =>
                    say(
                      "已选定一次 AI 复核范围：" +
                        p.targets +
                        " · TCP " +
                        p.ports +
                        "。执行前仍须确认。",
                    ),
                  )
                  .catch((e) => say(String(e)))
              }
            >
              选定范围供 AI 复核
            </button>
          )}
        </div>
      </>}
      <details ref={advancedPane} onToggle={e => { if (!e.currentTarget.open && e.target === e.currentTarget) onCollapse?.(); }}>
        <summary>多网段 / 进阶扫描</summary>
        {controls}
        {children}
        {binding?.StartL3Inventory&&<details ref={inventoryPane}><summary>三层跨网段透视</summary><L3Inventory api={l3API} openReport={select}/></details>}
        {primary && <fieldset disabled={busy}>
          <div className="alpha-controls">
            <label>
              扫描预设
              <select
                value={c.preset}
                onChange={(e) => {
                  const preset = e.target.value;
                  set({
                    ...c,
                    preset,
                    ports: "",
                    udp: false,
                    noPing: preset === "no_ping",
                  });
                }}
              >
                <option value="hosts">快速主机发现</option>
                <option value="top100">Top 100 运维端口</option>
                <option value="top1000">Top 1000 常规端口</option>
                <option value="camera">安防监控专项</option>
                <option value="no_ping">跳过主机发现（-Pn）</option>
              </select>
            </label>
            {!hostOnly && (
              <label>
                自定义 TCP 端口{" "}
                {help(
                  "自定义端口",
                  "留空使用预设，也可填写逗号分隔的端口和范围。",
                )}
                <input
                  value={c.ports}
                  placeholder={
                    c.preset === "camera" ? camera : "例如 22,80,443,8000-8010"
                  }
                  onChange={(e) => field("ports", e.target.value)}
                  onBlur={(e) =>
                    field(
                      "ports",
                      cleanTargetList(e.target.value).replaceAll("\n", ","),
                    )
                  }
                />
              </label>
            )}
          </div>
          <details>
            <summary>高级参数</summary>
            <div className="asset-filters">
              <label>
                排除目标{" "}
                {help("排除目标", "这些地址不会接受探测。支持多段、范围及域名。")}
                <textarea
                  rows={2}
                  value={c.exclude}
                  onChange={(e) => field("exclude", e.target.value)}
                  onBlur={(e) =>
                    field("exclude", cleanTargetList(e.target.value))
                  }
                />
              </label>
              <label>
                排除端口 {help("排除端口", "主机发现和正式扫描都跳过这些端口。")}
                <input
                  value={c.excludePorts}
                  onChange={(e) => field("excludePorts", e.target.value)}
                  onBlur={(e) =>
                    field(
                      "excludePorts",
                      cleanTargetList(e.target.value).replaceAll("\n", ","),
                    )
                  }
                />
              </label>
              <label>
                速度模板 T{c.speed}{" "}
                {help("速度模板", "T1 适合老旧设备，T4 允许更多探针同时在途。")}
                <input
                  aria-label="速度模板"
                  type="range"
                  min="1"
                  max="4"
                  value={c.speed}
                  onChange={(e) => field("speed", Number(e.target.value))}
                />
              </label>
              {num(
                "concurrency",
                "最大并发",
                "同时在途的探针数。留空使用档位默认值。",
                1,
                64,
                profile[0],
              )}
              {num(
                "timeoutMs",
                "单探针超时 / ms",
                "每次等待答复的时间上限。",
                100,
                5000,
                profile[1],
              )}
              {num(
                "intervalMs",
                "发包间隔 / ms",
                "所有工作线程共享一次发包节拍。",
                1,
                60000,
                profile[2],
              )}
              <label>
                <input
                  type="checkbox"
                  disabled={hostOnly}
                  checked={c.udp}
                  onChange={(e) => field("udp", e.target.checked)}
                />{" "}
                附加 UDP{" "}
                {help(
                  "UDP 核验",
                  "核验 DNS、NTP、SNMPv3、IKE 端口。静默表示开放或过滤；自选端口会同时约束 UDP。",
                )}
              </label>
              <label>
                <input
                  type="checkbox"
                  disabled={hostOnly || c.preset === "no_ping"}
                  checked={c.noPing}
                  onChange={(e) => field("noPing", e.target.checked)}
                />{" "}
                跳过存活检测（-Pn）{" "}
                {help(
                  "跳过存活检测",
                  "对明确填写的目标直接连接端口，适用于不回应 Ping 的设备。",
                )}
              </label>
            </div>
          </details>
        </fieldset>}
      </details>
      {pollError && <p role="alert">暂时无法读取扫描进度：{pollError}。正在重试。</p>}
      {!pollError && pr?.stage && (
        <div className="scan-progress" role="status">
          <span>
            {status?.error
              ? status.error.includes("canceled")
                ? "已停止"
                : status.error
              : pr.stage}{" "}
            {pr.total > 0 && <> · {pr.done}/{pr.total}</>} {pr.hosts > 0 && <> · 在线 {pr.online}/{pr.hosts} 台</>}
          </span>
          {busy && pr.total > 0 && <progress value={pr.done} max={pr.total || 1} />}
        </div>
      )}
      {msg && (
        <p role="status" className="asset-note">
          {msg}
        </p>
      )}
    </div>
  );
}
