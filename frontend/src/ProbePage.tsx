import { cleanTarget } from "./targets";
import { DualStackHint } from "./QuickHealth";
import { IPBadge, TargetMenu, DomesticAdvice } from "./TargetControls";
import "./target-controls.css";
import { MonitorGatewayExample as gateway } from "../wailsjs/go/main/App";
import { latencyTone } from "./ScopeCursor";
import type { ProbeConfig } from "./types";
import { Icon } from "./Icon";
import type { Workbench } from "./useWorkbench";
import {
  number,
  date,
  time,
  stateNames,
  statusNames,
  successful,
  api,
  initial,
} from "./format";
import {
  DiagnosticAdvice,
  ProtocolDetails,
  MTRSummary,
  NumberField,
  Stat,
  Empty,
  LatencyChart,
  savedInterval,
} from "./ProbeWidgets";
import { ChartFrame } from "./ChartFrame";
import { SmokeChart } from "./Smoke";
import { Playback } from "./Playback";
import { Help } from "./glossary";
export function ProbePage({ model }: { model: Workbench }) {
  const {
    played,
    advanced,
    busy,
    changedHops,
    config,
    history,
    matching,
    maxHops,
    mode,
    mtrView,
    playedRound,
    robust,
    running,
    selected,
    session,
    setAdvanced,
    setChangedHops,
    setConfig,
    setField,
    setMaxHops,
    setPlayedRound,
    setRobust,
    setSelected,
    setSmoke,
    smoke,
    start,
    stats,
    stop,
  } = model;
  return (
    <>
      {(mode === "ping" || mode === "mtr") && (
        <>
          <section className="panel config-panel">
            <div className="panel-topline">
              <div className="panel-title">
                <span className="tiny-square" /> 探测配置
              </div>
              <span className="subtle">
                {mode === "mtr"
                  ? "ICMP · 连续逐跳采样"
                  : "轻量探测 · 普通权限可用"}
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
                    目标地址 <IPBadge value={config.target} />
                  </span>
                  <div className="input-with-icon">
                    <Icon name="network" size={18} />
                    <input
                      value={config.target}
                      onChange={(e) => setField("target", e.target.value)}
                      onBlur={(e) =>
                        setField(
                          "target",
                          cleanTarget(
                            e.target.value,
                            mode === "mtr" ? "mtr" : config.protocol,
                          ),
                        )
                      }
                      onPaste={(e) => {
                        const t = e.clipboardData.getData("text");
                        if (t) {
                          e.preventDefault();
                          const el = e.currentTarget;
                          setField(
                            "target",
                            cleanTarget(
                              el.value.slice(0, el.selectionStart ?? 0) +
                                t +
                                el.value.slice(
                                  el.selectionEnd ?? el.value.length,
                                ),
                              mode === "mtr" ? "mtr" : config.protocol,
                            ),
                          );
                        }
                      }}
                      disabled={!!running}
                      placeholder={
                        mode === "ping" && config.protocol === "http"
                          ? "https://example.com"
                          : "IP 地址或主机名"
                      }
                      aria-label="目标地址"
                      spellCheck={false}
                    />
                  </div>
                </label>
                {mode === "ping" && (
                  <label className="protocol-field">
                    <span>探测协议</span>
                    <select
                      value={config.protocol}
                      disabled={!!running}
                      onChange={(e) => {
                        const p = e.target.value as ProbeConfig["protocol"];
                        setConfig((c) => ({
                          ...c,
                          protocol: p,
                          port: p === "dns" ? 53 : p === "udp" ? 7 : 443,
                          ...(p !== "icmp"
                            ? { size: 32, ttl: 64, tos: 0, df: false }
                            : {}),
                          ...(p === "http"
                            ? {
                                source: "",
                                target: /^https?:\/\//i.test(c.target)
                                  ? c.target
                                  : `http://${c.target}`,
                              }
                            : {
                                target: c.target
                                  .replace(/^https?:\/\//i, "")
                                  .replace(/\/$/, ""),
                              }),
                        }));
                      }}
                    >
                      <option value="icmp">ICMP Ping</option>
                      <option value="tcp">TCP 连接</option>
                      <option value="http">HTTP / HTTPS</option>
                      <option value="udp">UDP 回应</option>
                      <option value="dns">DNS 查询</option>
                    </select>
                  </label>
                )}
                <button
                  className={`button primary start-button ${running ? "is-running" : ""}`}
                  type={running ? "button" : "submit"}
                  disabled={!api || busy}
                  onClick={running ? () => void stop() : undefined}
                >
                  <Icon name={running ? "stop" : "play"} size={17} />
                  {busy ? "请稍候…" : running ? "停止探测" : "开始探测"}
                </button>
              </div>
              <div className="config-bottom">
                <div className="preset-list">
                  <span>快速预设</span>
                  <button
                    type="button"
                    disabled={!!running || busy}
                    onClick={async () => {
                      try {
                        const ip = await gateway();
                        if (!ip) throw Error("未找到默认网关");
                        await start(ip);
                      } catch (e) {
                        model.notify(String(e));
                      }
                    }}
                  >
                    测当前网关
                  </button>
                  <button
                    type="button"
                    disabled={!!running || busy}
                    onClick={() => void start("223.5.5.5")}
                  >
                    测阿里 DNS
                  </button>
                  {mode === "ping" && (
                    <button
                      type="button"
                      disabled={!!running || busy}
                      onClick={() =>
                        void start("https://www.baidu.com", false, {
                          protocol: "http",
                          source: "",
                          port: 443,
                          df: false,
                        })
                      }
                    >
                      测百度 HTTPS
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={!!running}
                    onClick={() => setConfig({ ...initial })}
                  >
                    本机回环
                  </button>
                  <button
                    type="button"
                    disabled={!!running}
                    onClick={() =>
                      setConfig((c) => ({
                        ...c,
                        protocol: "icmp",
                        size: 32,
                        intervalMs: 1000,
                        count: 20,
                        df: false,
                      }))
                    }
                  >
                    基础连通
                  </button>
                  <button
                    type="button"
                    disabled={!!running}
                    onClick={() =>
                      setConfig((c) => ({
                        ...c,
                        protocol: "icmp",
                        size: 1400,
                        intervalMs: 1000,
                        count: 20,
                        df: true,
                      }))
                    }
                  >
                    1400B 大包 + DF
                  </button>
                </div>
                <button
                  type="button"
                  className={`text-button ${advanced ? "expanded" : ""}`}
                  onClick={() => setAdvanced(!advanced)}
                >
                  高级参数 <Icon name="chevron" size={15} />
                </button>
              </div>
              {advanced && (
                <div className="advanced-grid">
                  <NumberField
                    label={mode === "mtr" ? "追踪轮数" : "探测次数"}
                    help="0 表示持续探测；可随时停止。"
                    value={config.count}
                    min={0}
                    max={100000}
                    disabled={!!running}
                    onChange={(v) => setField("count", v)}
                  />
                  <NumberField
                    label="间隔 / ms"
                    help={
                      mode === "mtr"
                        ? "每轮结束后等待；每跳超时会影响整轮时长。"
                        : "相邻探测之间的等待时间。"
                    }
                    value={config.intervalMs}
                    min={50}
                    max={60000}
                    disabled={!!running}
                    onChange={(v) => setField("intervalMs", v)}
                  />
                  <NumberField
                    label="超时 / ms"
                    help="等待单次响应的最长时间；停止可能需等待当前探测返回。"
                    value={config.timeoutMs}
                    min={100}
                    max={5000}
                    disabled={!!running}
                    onChange={(v) => setField("timeoutMs", v)}
                  />
                  {(mode === "mtr" || config.protocol === "icmp") && (
                    <NumberField
                      label="负载 / bytes"
                      help="ICMP 数据部分的大小，不包含 IP 和 ICMP 头。"
                      value={config.size}
                      min={1}
                      max={65500}
                      disabled={!!running}
                      onChange={(v) => setField("size", v)}
                    />
                  )}
                  {mode === "mtr" ? (
                    <NumberField
                      label="最大跳数"
                      help="逐次增加 TTL，最多检查指定数量的路由节点。"
                      value={maxHops}
                      min={1}
                      max={64}
                      disabled={!!running}
                      onChange={setMaxHops}
                    />
                  ) : config.protocol === "icmp" ? (
                    <>
                      <NumberField
                        label="TTL"
                        help="数据包最多可经过的路由节点数。"
                        value={config.ttl}
                        min={1}
                        max={255}
                        disabled={!!running}
                        onChange={(v) => setField("ttl", v)}
                      />
                      <NumberField
                        label="TOS"
                        help="IPv4 服务类型字节；0 为默认服务。"
                        value={config.tos}
                        min={0}
                        max={255}
                        disabled={!!running}
                        onChange={(v) => setField("tos", v)}
                      />
                      <label className="check-field">
                        <span>
                          禁止分片{" "}
                          <Help text="IPv4 DF 位。大包失败不一定表示链路中断，可能超过路径 MTU。IPv6 不支持此开关。" />
                        </span>
                        <div>
                          <input
                            type="checkbox"
                            checked={config.df}
                            disabled={!!running}
                            onChange={(e) => setField("df", e.target.checked)}
                          />
                          启用 DF
                        </div>
                      </label>
                    </>
                  ) : config.protocol === "tcp" ? (
                    <NumberField
                      label="TCP 端口"
                      help="通过建立 TCP 连接测量响应时间，不发送应用数据。"
                      value={config.port}
                      min={1}
                      max={65535}
                      disabled={!!running}
                      onChange={(v) => setField("port", v)}
                    />
                  ) : null}
                  {(config.protocol === "udp" || config.protocol === "dns") &&
                    mode === "ping" && (
                      <NumberField
                        label="目标端口"
                        help="UDP 或 DNS 服务监听端口；DNS 默认 53。"
                        value={config.port}
                        min={1}
                        max={65535}
                        disabled={!!running}
                        onChange={(v) => setField("port", v)}
                      />
                    )}
                  {mode === "ping" && config.protocol === "udp" && (
                    <label>
                      <span>
                        UDP 负载{" "}
                        <Help text="发送给服务的文本；仅收到真实回应才计为成功，无回应不代表设备离线。" />
                      </span>
                      <input
                        value={config.udpPayload || ""}
                        disabled={!!running}
                        onChange={(e) => setField("udpPayload", e.target.value)}
                      />
                    </label>
                  )}
                  {mode === "ping" && config.protocol === "dns" && (
                    <>
                      <label>
                        <span>
                          查询名称{" "}
                          <Help text="待解析的完整域名；目标地址填写 DNS 服务器的 IP 或主机名。" />
                        </span>
                        <input
                          value={config.dnsName || ""}
                          disabled={!!running}
                          onChange={(e) => setField("dnsName", e.target.value)}
                          placeholder="example.com"
                        />
                      </label>
                      <label>
                        <span>
                          查询类型{" "}
                          <Help text="A 查询 IPv4 地址；AAAA 查询 IPv6 地址。" />
                        </span>
                        <select
                          value={config.dnsType || "A"}
                          disabled={!!running}
                          onChange={(e) => setField("dnsType", e.target.value)}
                        >
                          <option>A</option>
                          <option>AAAA</option>
                        </select>
                      </label>
                    </>
                  )}
                  {mode === "ping" && config.protocol === "http" && (
                    <label>
                      <span>
                        响应关键词{" "}
                        <Help text="可选；检查响应正文是否包含此文本，不区分网络延迟与内容异常。" />
                      </span>
                      <input
                        value={config.keyword || ""}
                        disabled={!!running}
                        onChange={(e) => setField("keyword", e.target.value)}
                        placeholder="留空不检查"
                      />
                    </label>
                  )}
                  {mode === "ping" && config.protocol === "icmp" && (
                    <>
                      <label className="check-field">
                        <span>
                          反向解析{" "}
                          <Help text="尝试将响应 IP 解析为主机名；DNS 缓存与解析时延会影响显示。" />
                        </span>
                        <div>
                          <input
                            type="checkbox"
                            checked={!!config.reverseDns}
                            disabled={!!running}
                            onChange={(e) =>
                              setField("reverseDns", e.target.checked)
                            }
                          />
                          显示主机名
                        </div>
                      </label>
                      <label className="check-field">
                        <span>
                          TCP 自动回退{" "}
                          <Help text="连续 ICMP 未回应后，探测指定 TCP 端口；结果标记为回退，不当作 ICMP 成功。" />
                        </span>
                        <div>
                          <input
                            type="checkbox"
                            checked={!!config.autoTcpFallback}
                            disabled={!!running}
                            onChange={(e) =>
                              setField("autoTcpFallback", e.target.checked)
                            }
                          />
                          启用回退
                        </div>
                      </label>
                      {config.autoTcpFallback && (
                        <>
                          <NumberField
                            label="连续超时阈值"
                            help="达到指定连续未响应次数后触发 TCP 回退。"
                            value={config.fallbackAfter || 3}
                            min={1}
                            max={100}
                            disabled={!!running}
                            onChange={(v) => setField("fallbackAfter", v)}
                          />
                          <label>
                            <span>
                              回退端口{" "}
                              <Help text="逗号分隔的 TCP 端口，例如 443,80。只尝试建立连接，不发送应用数据。" />
                            </span>
                            <input
                              value={(config.fallbackPorts || []).join(",")}
                              disabled={!!running}
                              onChange={(e) =>
                                setField(
                                  "fallbackPorts",
                                  e.target.value.split(",").map(Number),
                                )
                              }
                            />
                          </label>
                        </>
                      )}
                    </>
                  )}
                  <label>
                    <span>
                      源 IP{" "}
                      <Help text="留空由系统选路；填写本机网卡上的 IP。HTTP 模式不支持指定源地址。" />
                    </span>
                    <input
                      value={config.source}
                      disabled={
                        !!running ||
                        (mode === "ping" && config.protocol === "http")
                      }
                      onChange={(e) => setField("source", e.target.value)}
                      placeholder="自动选择"
                      aria-label="源 IP"
                    />
                  </label>
                </div>
              )}
            </form>
            <TargetMenu
              target={cleanTarget(config.target, config.protocol)}
              select={(s) =>
                setField("target", cleanTarget(s, config.protocol))
              }
              history={model.history}
              refresh={model.refreshHistory}
              notify={model.notify}
              disabled={!!running}
            />
            <DualStackHint session={matching} />
            <DomesticAdvice session={matching} />
          </section>
          {selected && matching && (
            <div className="history-view-banner">
              <Icon name="history" size={15} />
              <span>
                正在回看历史 · {date(matching.startedAt)} · {matching.target}
              </span>
              <button
                className="text-button"
                onClick={() => setSelected(undefined)}
              >
                返回当前会话
              </button>
            </div>
          )}
          <div className="session-bar">
            <span>
              <span
                className={`status-dot ${matching?.state === "running" ? "green" : matching?.state === "failed" ? "amber" : "muted"}`}
              />
              {matching ? stateNames[matching.state] : "等待开始"}{" "}
              {matching && (
                <b>
                  {matching.target}
                  <IPBadge value={matching.target} />
                </b>
              )}
            </span>
            <span>
              {matching
                ? `${date(matching.startedAt)} 开始`
                : "配置目标后，点击开始探测"}
              {matching && (
                <span className="session-id">#{matching.id.slice(-8)}</span>
              )}
            </span>
          </div>
          {matching?.error && (
            <div className="banner warning">
              <Icon name="info" size={16} />
              <span>{matching.error}</span>
            </div>
          )}
          {mode === "ping" ? (
            <>
              <div className="stats-grid">
                <Stat
                  label="已发送"
                  value={stats.sent.toString()}
                  unit="次"
                  note="请求计数"
                />
                <Stat
                  label="已收到"
                  value={stats.received.toString()}
                  unit="次"
                  note="成功响应"
                />
                <Stat
                  label="丢包率"
                  value={stats.sent ? number(stats.lossPercent) : "—"}
                  unit="%"
                  note="以成功响应计算"
                  accent={stats.lossPercent > 0 ? "danger" : "accent"}
                />
                <Stat
                  label="平均延迟"
                  value={stats.received ? number(stats.avgMs) : "—"}
                  unit="ms"
                  note="成功请求往返时间"
                  accent={latencyTone(stats.avgMs)}
                />
                <Stat
                  label="抖动"
                  value={stats.received > 1 ? number(stats.jitterMs) : "—"}
                  unit="ms"
                  note="相邻成功响应时差"
                  accent={latencyTone(stats.jitterMs)}
                />
                <Stat
                  label="P95 延迟"
                  accent={latencyTone(stats.p95Ms || 0)}
                  value={stats.received ? number(stats.p95Ms) : "—"}
                  unit="ms"
                  note="最近 4096 个成功样本"
                />
              </div>
              <div className="diagnostic-charts">
                <ChartFrame
                  title="往返延迟"
                  controls={
                    <>
                      <label>
                        <input
                          type="checkbox"
                          checked={robust}
                          onChange={(e) => setRobust(e.target.checked)}
                        />{" "}
                        Y 轴防毛刺压扁
                      </label>
                      <button
                        className="alpha-switch"
                        aria-pressed={smoke}
                        onClick={() => setSmoke((v) => !v)}
                      >
                        {smoke ? "切换普通折线" : "切换烟雾图"}
                      </button>
                    </>
                  }
                >
                  <div className="alpha-mos">
                    <span>
                      MOS 体验估算{" "}
                      <b>{matching?.mos?.toFixed(2) || "—"} / 5.00</b>{" "}
                      {matching?.grade}
                    </span>
                  </div>
                  {!matching?.samples?.length ? (
                    <div className="chart-standby">
                      <Icon name="pulse" />
                      <strong>等待延迟样本</strong>
                      <div>
                        <button
                          disabled={busy || running}
                          onClick={async () => {
                            try {
                              const gw = await gateway();
                              if (!gw) throw Error("未找到默认网关");
                              await start(gw);
                            } catch (e) {
                              model.notify(String(e));
                            }
                          }}
                        >
                          一键测默认网关
                        </button>
                        <button
                          disabled={busy || running}
                          onClick={() => void start("223.5.5.5")}
                        >
                          测阿里 DNS (223.5.5.5)
                        </button>
                      </div>
                    </div>
                  ) : smoke ? (
                    <SmokeChart
                      samples={matching?.samples || []}
                      interval={savedInterval(matching, config.intervalMs)}
                      robust={robust}
                    />
                  ) : (
                    <LatencyChart
                      samples={matching?.samples || []}
                      robust={robust}
                    />
                  )}
                </ChartFrame>
                <section className="panel insights">
                  <div className="panel-title">
                    <Icon name="bolt" size={17} /> 读懂本次探测
                  </div>
                  <div className="insight-status">
                    <span
                      className={`insight-icon ${stats.sent ? "green" : ""}`}
                    >
                      <Icon name={stats.sent ? "pulse" : "info"} size={24} />
                    </span>
                    <strong>
                      {!stats.sent
                        ? "等待第一份响应"
                        : stats.received === 0
                          ? "尚未收到有效响应"
                          : stats.lossPercent > 0
                            ? "存在未响应请求"
                            : "目标持续响应"}
                    </strong>
                    <p>
                      {!stats.sent
                        ? "探测开始后，延迟和响应状态会实时显示在这里。"
                        : stats.received === 0
                          ? "检查地址、网络连通性与目标防火墙；超时不能单独证明设备离线。"
                          : stats.lossPercent > 0
                            ? "结合实际业务及后续探测判断，响应超时也可能来自限速或防火墙。"
                            : "当前采样内未发现丢包。更长时间的观察有助于捕捉偶发波动。"}
                    </p>
                  </div>
                  <div className="range-row">
                    <span>
                      最小延迟
                      <b>
                        {stats.received ? number(stats.minMs) : "—"}{" "}
                        <small>ms</small>
                      </b>
                    </span>
                    <span>
                      最大延迟
                      <b>
                        {stats.received ? number(stats.maxMs) : "—"}{" "}
                        <small>ms</small>
                      </b>
                    </span>
                  </div>
                </section>
              </div>
              <ProtocolDetails session={matching} />
              <DiagnosticAdvice session={matching} />
              <section className="panel result-panel">
                <div className="panel-topline">
                  <div className="panel-title">
                    响应明细{" "}
                    <span className="count-chip">
                      {matching?.samples?.length || 0}
                    </span>
                  </div>
                  <span className="subtle">最近 500 条 · 新响应在顶部</span>
                </div>
                <div className="table-scroll">
                  <table>
                    <thead>
                      <tr>
                        <th>序号</th>
                        <th>时间</th>
                        <th>响应地址</th>
                        <th>协议</th>
                        <th>延迟</th>
                        <th>状态 / 说明</th>
                      </tr>
                    </thead>
                    <tbody>
                      {[...(matching?.samples || []).slice(-500)]
                        .reverse()
                        .map((s, i) => (
                          <tr key={`${s.seq}-${i}`}>
                            <td className="mono dim">
                              {String(s.seq).padStart(3, "0")}
                            </td>
                            <td className="mono dim">{time(s.time)}</td>
                            <td className="mono">
                              {s.address || "—"}
                              {s.hostname && (
                                <small className="interface-index">
                                  {s.hostname}
                                </small>
                              )}
                            </td>
                            <td>
                              <span className="protocol-chip">
                                {s.protocol?.toUpperCase()}
                              </span>
                              {s.fallback && (
                                <small className="fallback-tag">
                                  TCP 补充 :{s.fallbackPort}
                                </small>
                              )}
                            </td>
                            <td
                              className={`mono ${successful(s) ? "text-green" : "text-amber"}`}
                            >
                              <span
                                data-tone={latencyTone(s.rttMs, !successful(s))}
                              >
                                {successful(s)
                                  ? number(s.rttMs) + " ms"
                                  : "丢包"}
                              </span>
                            </td>
                            <td>
                              <span
                                className={`result-status ${successful(s) ? "good" : "bad"}`}
                              >
                                <span className="status-dot" />
                                {statusNames[s.status] || s.status}
                              </span>
                              {s.error && (
                                <span className="row-error">{s.error}</span>
                              )}
                              {s.httpStatus && (
                                <span className="row-error">
                                  HTTP {s.httpStatus}
                                  {s.keywordMatched === false
                                    ? " · 关键词未命中"
                                    : ""}
                                </span>
                              )}
                              {s.answers?.length ? (
                                <span className="row-error">
                                  {s.answers.join(" · ")}
                                </span>
                              ) : null}
                            </td>
                          </tr>
                        ))}
                    </tbody>
                  </table>
                  {!matching?.samples?.length && (
                    <Empty
                      icon="pulse"
                      title="还没有探测记录"
                      text="开始后，每一次真实响应都会显示在这里。"
                    />
                  )}
                </div>
              </section>
            </>
          ) : (
            <>
              <MTRSummary session={mtrView} />
              <section className="panel mtr-panel">
                <div className="panel-topline">
                  <div className="panel-title">
                    <Icon name="route" size={18} /> 路由节点{" "}
                    <span className="count-chip">
                      {mtrView?.hops?.length || 0}
                    </span>
                  </div>
                  <span className="subtle">
                    {played ? "回放第 " + played.round + " 轮 · " : ""}逐跳延迟
                    · 单位 ms
                  </span>
                </div>
                <div className="mtr-note">
                  <Icon name="info" size={16} /> 中间节点可能限制 ICMP
                  响应。仅该跳丢包、后续节点正常时，不应判定该链路丢包。
                </div>
                <div className="table-scroll">
                  <table>
                    <thead>
                      <tr>
                        <th>跳数</th>
                        <th>响应地址</th>
                        <th>发送 / 收到</th>
                        <th>未响应</th>
                        <th>最近</th>
                        <th>平均</th>
                        <th>最小</th>
                        <th>最大</th>
                        <th>P95</th>
                        <th>状态</th>
                      </tr>
                    </thead>
                    <tbody>
                      {(mtrView?.hops || []).map((h) => (
                        <tr
                          key={h.ttl}
                          className={
                            changedHops.includes(h.ttl) ? "alpha-warn-row" : ""
                          }
                        >
                          <td>
                            <span className="hop-number">{h.ttl}</span>
                          </td>
                          <td className="mono">
                            {h.address || "*"}{" "}
                            <IPBadge value={h.address || ""} />
                          </td>
                          <td className="mono dim">
                            {h.sent} / {h.received}
                          </td>
                          <td
                            className="mono"
                            data-tone={
                              h.sent
                                ? latencyTone(0, h.lossPercent > 0)
                                : "muted"
                            }
                          >
                            {h.sent ? number(h.lossPercent) : "—"}%
                          </td>
                          <td
                            className="mono"
                            data-tone={
                              h.received ? latencyTone(h.lastMs || 0) : "muted"
                            }
                          >
                            {h.received ? number(h.lastMs) : "—"}
                          </td>
                          <td
                            className="mono"
                            data-tone={
                              h.received ? latencyTone(h.avgMs || 0) : "muted"
                            }
                          >
                            {h.received ? number(h.avgMs) : "—"}
                          </td>
                          <td
                            className="mono"
                            data-tone={
                              h.received ? latencyTone(h.bestMs || 0) : "muted"
                            }
                          >
                            {h.received ? number(h.bestMs) : "—"}
                          </td>
                          <td
                            className="mono"
                            data-tone={
                              h.received ? latencyTone(h.worstMs || 0) : "muted"
                            }
                          >
                            {h.received ? number(h.worstMs) : "—"}
                          </td>
                          <td
                            className="mono"
                            data-tone={
                              h.received ? latencyTone(h.p95Ms || 0) : "muted"
                            }
                          >
                            {h.received ? number(h.p95Ms) : "—"}
                          </td>
                          <td className="dim">
                            {statusNames[h.status] || h.status || "等待"}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {!mtrView?.hops?.length && (
                    <Empty
                      icon="route"
                      title="等待发现路由节点"
                      text="开始追踪后，将逐跳展示真实响应。每轮耗时取决于跳数与超时设置。"
                    />
                  )}
                </div>
              </section>
              <Playback
                key={matching?.id}
                session={matching}
                round={playedRound}
                changed={changedHops}
                onRound={setPlayedRound}
                onChanged={setChangedHops}
              />
            </>
          )}
        </>
      )}
    </>
  );
}
