import { cleanTarget, cleanTargetList } from "./targets";
import { PhysicalProbeAddress } from "../wailsjs/go/main/App";
import { latencyTone } from "./ScopeCursor";
import { useEffect, useMemo, useState } from "react";
import type { DesktopAPI, Mode, Session } from "./types";
import { Help } from "./glossary";

type Operation = "sweep" | "mtu" | "size";
const n = (v: number | undefined) => (Number.isFinite(v) ? v!.toFixed(3) : "—");
export function Operations({
  mode,
  prefill,
  api,
  session,
  running,
  onStart,
  onStop,
  onNotice,
  onCommand,
}: {
  mode: Operation;
  prefill?: { page: Mode; target: string };
  api?: DesktopAPI;
  session?: Session;
  running: boolean;
  onStart: (id: string) => Promise<void>;
  onStop: () => void;
  onNotice: (s: string, error?: boolean) => void;
  onCommand: (s: string) => void;
}) {
  const [target, setTarget] = useState("127.0.0.1");
  const [targets, setTargets] = useState("127.0.0.1");
  useEffect(() => {
    if (prefill?.page === mode) {
      if (mode === "sweep") setTargets(prefill.target);
      else setTarget(prefill.target);
    }
  }, [prefill, mode]);
  const [timeout, setTimeoutMS] = useState(1000);
  const [source, setSource] = useState("");
  const [minMTU, setMinMTU] = useState(576),
    [maxMTU, setMaxMTU] = useState(1500);
  const [startSize, setStartSize] = useState(32),
    [endSize, setEndSize] = useState(1500),
    [step, setStep] = useState(100),
    [count, setCount] = useState(3),
    [interval, setInterval] = useState(200);
  const [concurrency, setConcurrency] = useState(16),
    [filter, setFilter] = useState("online"),
    [search, setSearch] = useState("");
  const [busy, setBusy] = useState(false);
  const matching = session?.kind === mode ? session : undefined;
  const results = useMemo(
    () =>
      (matching?.sweepResults || [])
        .filter(
          (r) =>
            (filter === "all" ||
              (filter === "online"
                ? r.online
                : filter === "candidate"
                  ? !r.online && !r.mac
                  : !r.online)) &&
            `${r.address} ${r.mac} ${r.vendor}`
              .toLowerCase()
              .includes(search.toLowerCase()),
        )
        .sort(
          (a, b) =>
            Number(b.online) - Number(a.online) ||
            a.address.localeCompare(b.address, undefined, { numeric: true }),
        ),
    [matching, filter, search],
  );
  const online = (matching?.sweepResults || []).filter((r) => r.online).length;
  const quote = (s: string) => "'" + s.replace(/'/g, "''") + "'";
  const command =
    mode === "sweep"
      ? `netpulse-cli sweep -targets ${quote(targets)} -concurrency ${concurrency} -timeout ${timeout}`
      : mode === "mtu"
        ? `netpulse-cli mtu -target ${quote(target)} -min ${minMTU} -max ${maxMTU} -timeout ${timeout}${source ? ` -source ${quote(source)}` : ""}`
        : `netpulse-cli size -target ${quote(target)} -start-size ${startSize} -end-size ${endSize} -step ${step} -count ${count} -interval ${interval} -timeout ${timeout}${source ? ` -source ${quote(source)}` : ""}`;
  // The command is derived from the same parameters sent to the desktop backend.
  useEffect(() => {
    onCommand(command);
  }, [command, onCommand]);
  const field = (
    label: string,
    value: number,
    set: (n: number) => void,
    min: number,
    max: number,
    help: string,
  ) => (
    <label>
      <span>
        {label} <Help text={help} field={label} />
      </span>
      <input
        type="number"
        step="1"
        value={value}
        min={min}
        max={max}
        disabled={running}
        onChange={(e) => set(Number(e.target.value))}
      />
    </label>
  );
  async function start() {
    if (!api || running || busy) return;
    if (timeout < 100 || timeout > 5000)
      return onNotice("单次超时应为 100–5000 毫秒。");
    if (mode !== "sweep" && !target.trim())
      return onNotice("请填写目标 IP 或主机名。");
    if (
      mode === "sweep" &&
      (!targets.trim() || concurrency < 1 || concurrency > 64)
    )
      return onNotice("请填写目标，并将并发数设置为 1–64。");
    if (mode === "mtu" && (minMTU < 576 || maxMTU > 9000 || minMTU > maxMTU))
      return onNotice("MTU 范围应在 576–9000 字节内，且下限不大于上限。");
    if (
      mode === "size" &&
      (startSize < 1 ||
        endSize > 8972 ||
        startSize > endSize ||
        step < 1 ||
        count < 1 ||
        count > 100 ||
        interval < 50 ||
        interval > 60000)
    )
      return onNotice(
        "请检查负载范围（1–8972字节）、步进、次数（1–100）与间隔（50–60000ms）。",
      );
    setBusy(true);
    try {
      const id =
        mode === "sweep"
          ? await api.StartSweep({
              targets: cleanTargetList(targets),
              concurrency,
              timeoutMs: timeout,
            })
          : mode === "mtu"
            ? await api.StartMTU({
                target: target.trim(),
                minMTU,
                maxMTU,
                timeoutMs: timeout,
                source: source.trim(),
              })
            : await api.StartSizeSweep({
                target: target.trim(),
                startSize,
                endSize,
                step,
                count,
                timeoutMs: timeout,
                intervalMs: interval,
                source: source.trim(),
              });
      await onStart(id);
    } catch (e) {
      onNotice(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <section className="panel config-panel">
        <div className="panel-topline">
          <div className="panel-title">
            <span className="tiny-square" />
            {mode === "sweep"
              ? "网段批量探测"
              : mode === "mtu"
                ? "路径 MTU 检测"
                : "数据包大小扫描"}
          </div>
          <span className="subtle">
            {mode === "sweep"
              ? "有界并发 · ICMP 发现 · 本地 ARP"
              : "原生 ICMP · IPv4"}
          </span>
        </div>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void start();
          }}
        >
          <div className="target-row">
            <label className="target-field">
              <span>
                {mode === "sweep" ? "目标范围 / 地址列表" : "目标地址"}
              </span>
              {mode === "sweep" ? (
                <textarea
                  value={targets}
                  disabled={running}
                  onChange={(e) => setTargets(e.target.value)}
                  onBlur={(e) => setTargets(cleanTargetList(e.target.value))}
                  placeholder="192.168.1.0/24 或多个 IP（逗号、空格或换行分隔）"
                  rows={2}
                />
              ) : (
                <input
                  value={target}
                  disabled={running}
                  onChange={(e) => setTarget(e.target.value)}
                  onBlur={(e) => setTarget(cleanTarget(e.target.value, "icmp"))}
                  placeholder="IP 地址或主机名"
                />
              )}
            </label>
            {mode === "sweep" && (
              <button
                className="fill-network"
                type="button"
                disabled={running}
                onClick={async () => {
                  try {
                    const a = await PhysicalProbeAddress(false);
                    setTargets(a.cidr);
                    onNotice(
                      "已填入 " + a.interface + " 所在网段 " + a.cidr,
                      false,
                    );
                  } catch (e) {
                    onNotice(String(e));
                  }
                }}
              >
                自动填入本机所在网段
              </button>
            )}
            <button
              type={running ? "button" : "submit"}
              className={`button primary start-button ${running ? "is-running" : ""}`}
              disabled={!api || busy}
              data-probe-start={running ? undefined : true}
              data-probe-stop={running ? true : undefined}
              onClick={running ? onStop : undefined}
            >
              {busy ? "请稍候…" : running ? "■ 停止探测" : "▷ 开始探测"}
            </button>
          </div>
          <div className="advanced-grid operation-parameters">
            {field(
              "单次超时 / ms",
              timeout,
              setTimeoutMS,
              100,
              5000,
              "等待单次 ICMP 响应的最长时间。停止需等待在途探测结束。",
            )}
            {mode === "sweep"
              ? field(
                  "并发数",
                  concurrency,
                  setConcurrency,
                  1,
                  64,
                  "同时探测的地址数；最大 64。目标数量受后端上限保护。",
                )
              : null}
            {mode === "mtu" ? (
              <>
                {field(
                  "最小 MTU / bytes",
                  minMTU,
                  setMinMTU,
                  576,
                  9000,
                  "IP 数据包总长度的下界，包含 IPv4 头和 ICMP 头。",
                )}
                {field(
                  "最大 MTU / bytes",
                  maxMTU,
                  setMaxMTU,
                  576,
                  9000,
                  "IP 数据包总长度的上界。若上界成功，只能证明路径至少支持该值。",
                )}
              </>
            ) : null}
            {mode === "size" ? (
              <>
                {field(
                  "起始负载 / bytes",
                  startSize,
                  setStartSize,
                  1,
                  8972,
                  "ICMP 数据部分大小，默认从 32 字节开始。",
                )}
                {field(
                  "结束负载 / bytes",
                  endSize,
                  setEndSize,
                  1,
                  8972,
                  "负载扫描的最大值，不包含 IP 和 ICMP 头。",
                )}
                {field(
                  "步进 / bytes",
                  step,
                  setStep,
                  1,
                  8972,
                  "相邻扫描负载大小的增量。",
                )}
                {field(
                  "每种大小次数",
                  count,
                  setCount,
                  1,
                  100,
                  "每个负载大小重复的探测次数。",
                )}
                {field(
                  "间隔 / ms",
                  interval,
                  setInterval,
                  50,
                  60000,
                  "探测之间等待的时间，避免持续密集发送。",
                )}
              </>
            ) : null}
            {mode !== "sweep" && (
              <label>
                <span>
                  源 IP{" "}
                  <Help
                    text="留空由系统选路；可指定本机网卡上的 IPv4 地址。"
                    field="source"
                  />
                </span>
                <input
                  value={source}
                  disabled={running}
                  onChange={(e) => setSource(e.target.value)}
                  placeholder="自动选择"
                />
              </label>
            )}
          </div>
        </form>
      </section>
      <div className="session-bar">
        <span>
          <span
            className={`status-dot ${matching?.state === "running" ? "green" : "muted"}`}
          />
          {matching
            ? matching.state === "running"
              ? "探测中"
              : matching.state === "completed"
                ? "已完成"
                : matching.state === "cancelled"
                  ? "已停止"
                  : "未完成"
            : "等待开始"}{" "}
          <b>{matching?.target}</b>
        </span>
        <span>
          {matching
            ? `会话 #${matching.id.slice(-8)}`
            : mode === "sweep"
              ? "地址列表先校验，超限范围不会发送探测"
              : "检测结果以真实 ICMP 响应为依据"}
        </span>
      </div>
      {matching?.error && (
        <div className="banner warning">{matching.error}</div>
      )}
      {mode === "sweep" && (
        <>
          <div className="stats-grid three-stats">
            <section className="stat-card">
              <div className="stat-label">已检查</div>
              <div className="stat-value">
                {matching?.sweepResults?.length || 0}
                <small>个地址</small>
              </div>
              <div className="stat-note">实际完成探测的地址</div>
            </section>
            <section className="stat-card green">
              <div className="stat-label">在线响应</div>
              <div className="stat-value">
                {online}
                <small>个地址</small>
              </div>
              <div className="stat-note">ICMP 成功响应</div>
            </section>
            <section className="stat-card amber">
              <div className="stat-label">未回应</div>
              <div className="stat-value">
                {(matching?.sweepResults?.length || 0) - online}
                <small>个地址</small>
              </div>
              <div className="stat-note">可能被过滤，不能据此判定地址空闲</div>
            </section>
          </div>
          <section className="panel">
            <div className="panel-topline operation-table-header">
              <div className="panel-title">
                网段探测结果{" "}
                <span className="count-chip">{results.length}</span>
              </div>
              <div className="table-tools">
                <input
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="筛选 IP、MAC、厂商"
                />
                <select
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                >
                  <option value="all">全部状态</option>
                  <option value="online">仅在线</option>
                  <option value="unanswered">无响应</option>
                  <option value="candidate">空闲候选</option>
                </select>
              </div>
            </div>
            {filter === "candidate" && (
              <div className="mtr-note">
                未响应且无本地 ARP 记录，仅作候选；分配前需复核，不能证明 IP
                空闲。
              </div>
            )}
            <div className="mtr-note">
              MAC 与厂商来自本机邻居缓存及离线 OUI
              库。跨路由或缓存缺失时可能为空；未回应不代表地址可分配。
            </div>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>IP 地址</th>
                    <th>响应状态</th>
                    <th>延迟</th>
                    <th>MAC 地址</th>
                    <th>厂商</th>
                    <th>说明</th>
                  </tr>
                </thead>
                <tbody>
                  {results.map((r) => (
                    <tr key={r.address}>
                      <td className="mono">{r.address}</td>
                      <td className={r.online ? "text-green" : "text-amber"}>
                        {r.online ? "在线响应" : "未回应"}
                      </td>
                      <td
                        className="mono"
                        data-tone={latencyTone(r.rttMs, !r.online)}
                      >
                        {r.online ? `${n(r.rttMs)} ms` : "—"}
                      </td>
                      <td className="mono dim">{r.mac || "—"}</td>
                      <td>{r.vendor || "未知"}</td>
                      <td className="dim">{r.error || r.status}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {!results.length && (
                <div className="empty-state">
                  <strong>暂无匹配的探测结果</strong>
                  <p>开始探测后，可筛选响应状态、IP、MAC 和厂商。</p>
                </div>
              )}
            </div>
          </section>
        </>
      )}
      {mode === "mtu" && (
        <>
          <section className="panel mtu-result">
            <span className="eyebrow">PATH MAXIMUM TRANSMISSION UNIT</span>
            <div className="mtu-result-value">
              {matching?.mtuResult?.verified ? matching.mtuResult.mtu : "—"}
              <small>bytes</small>
            </div>
            <h2>
              {matching?.mtuResult
                ? matching.mtuResult.ceilingReached
                  ? "已验证检测上界"
                  : "路径 MTU 检测结果"
                : "等待真实路径响应"}
            </h2>
            <p>
              {matching?.mtuResult?.reason ||
                "发送带 DF 标记的 IPv4 探测。超时无法单独证明 MTU 边界，只有有效响应才能确认可通过大小。"}
            </p>
            {matching?.mtuResult?.verified && (
              <div className="mtu-payload">
                ICMP 有效负载 {matching.mtuResult.payloadSize} bytes · IPv4 +
                ICMP 头 28 bytes
              </div>
            )}
          </section>
          <section className="panel">
            <div className="panel-topline operation-table-header">
              <div className="panel-title">检测过程</div>
              <span className="subtle">不将超时当作可靠的 MTU 边界</span>
            </div>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>IP 包总长</th>
                    <th>状态</th>
                    <th>往返时间</th>
                  </tr>
                </thead>
                <tbody>
                  {(matching?.mtuResult?.trials || []).map((t, i) => (
                    <tr key={i}>
                      <td className="mono">{t.mtu} bytes</td>
                      <td>{t.status}</td>
                      <td
                        className="mono"
                        data-tone={latencyTone(t.rttMs, t.status !== "success")}
                      >
                        {n(t.rttMs)} ms
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {!matching?.mtuResult?.trials?.length && (
                <div className="empty-state">
                  <strong>暂无检测记录</strong>
                  <p>检测仅支持 IPv4，结果范围由所设上下界决定。</p>
                </div>
              )}
            </div>
          </section>
        </>
      )}
      {mode === "size" && (
        <section className="panel">
          <div className="panel-topline operation-table-header">
            <div className="panel-title">
              不同负载大小对比{" "}
              <span className="count-chip">
                {matching?.sizeResults?.length || 0}
              </span>
            </div>
            <span className="subtle">成功响应延迟 · ICMP 负载</span>
          </div>
          <div className="mtr-note">
            大包异常可能来自路径 MTU、拥塞、设备策略等，需结合路由和业务验证。
          </div>
          <div className="table-scroll size-table">
            <table>
              <thead>
                <tr>
                  <th>负载大小</th>
                  <th>延迟分布</th>
                  <th>发送 / 收到</th>
                  <th>丢包率</th>
                  <th>平均</th>
                  <th>P95</th>
                  <th>最大</th>
                </tr>
              </thead>
              <tbody>
                {(matching?.sizeResults || []).map((r) => (
                  <tr key={r.size}>
                    <td className="mono">{r.size} B</td>
                    <td>
                      <div className="size-bar">
                        <span
                          style={{
                            width: `${r.stats.received ? Math.max(3, (r.stats.avgMs / Math.max(1, ...(matching?.sizeResults || []).map((s) => s.stats.avgMs))) * 100) : 0}%`,
                          }}
                        />
                      </div>
                    </td>
                    <td className="mono dim">
                      {r.stats.sent} / {r.stats.received}
                    </td>
                    <td
                      className={
                        r.stats.lossPercent > 0 ? "text-danger" : "text-green"
                      }
                    >
                      {r.stats.lossPercent.toFixed(1)}%
                    </td>
                    <td
                      className="mono"
                      data-tone={
                        r.stats.received
                          ? latencyTone(r.stats.avgMs || 0)
                          : "muted"
                      }
                    >
                      {r.stats.received ? n(r.stats.avgMs) : "—"}
                    </td>
                    <td
                      className="mono"
                      data-tone={
                        r.stats.received
                          ? latencyTone(r.stats.p95Ms || 0)
                          : "muted"
                      }
                    >
                      {r.stats.received ? n(r.stats.p95Ms) : "—"}
                    </td>
                    <td className="mono dim">
                      {r.stats.received ? n(r.stats.maxMs) : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!matching?.sizeResults?.length && (
              <div className="empty-state">
                <strong>暂无大小扫描结果</strong>
                <p>逐步改变 ICMP 负载大小，分别统计真实响应和延迟。</p>
              </div>
            )}
          </div>
        </section>
      )}
    </>
  );
}
