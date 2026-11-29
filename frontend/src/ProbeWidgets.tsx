import { ScopeCursor, latencyTone } from "./ScopeCursor";
import React from "react";
import type { Session, Sample } from "./types";
import { Icon } from "./Icon";
import { chartCeiling } from "./Smoke";
import { Help } from "./glossary";
import { successful, time, number } from "./format";
export function DiagnosticAdvice({ session }: { session?: Session }) {
  const s = session?.samples?.slice(-1)[0];
  if (!s || (!s.cause && !s.advice)) return null;
  return (
    <section className="panel diagnostic-advice">
      <div className="panel-title">
        <Icon name="info" size={17} />
        最新探测解释
      </div>
      {s.cause && (
        <p>
          <span>可能原因</span>
          {s.cause}
        </p>
      )}
      {s.advice && (
        <p>
          <span>排查建议</span>
          {s.advice}
        </p>
      )}
    </section>
  );
}
export function ProtocolDetails({ session }: { session?: Session }) {
  const s = session?.samples?.slice(-1)[0];
  if (!s || !["http", "dns", "udp"].includes(s.protocol)) return null;
  return (
    <section className="panel protocol-details">
      <div className="panel-topline">
        <div className="panel-title">
          {s.protocol === "http"
            ? "HTTP 响应分解"
            : s.protocol === "dns"
              ? "DNS 回应"
              : "UDP 回应说明"}
        </div>
        <span className="subtle">最新一条实际探测</span>
      </div>
      {s.protocol === "http" ? (
        <>
          <div className="phase-grid">
            {[
              { label: "DNS", value: s.dnsMs },
              { label: "TCP", value: s.tcpMs },
              { label: "TLS", value: s.tlsMs },
              { label: "首字节 TTFB", value: s.ttfbMs },
              { label: "总耗时", value: s.totalMs },
            ].map((p) => (
              <div key={p.label}>
                <span>{p.label}</span>
                <strong>
                  {number(p.value)}
                  <small> ms</small>
                </strong>
              </div>
            ))}
            <div>
              <span>HTTP 状态</span>
              <strong
                className={
                  s.httpStatus && s.httpStatus >= 400
                    ? "text-amber"
                    : "text-green"
                }
              >
                {s.httpStatus || "—"}
              </strong>
            </div>
          </div>
          <div className="http-meta">
            <span>
              证书颁发者 <b>{s.certIssuer || "— / 非 HTTPS"}</b>
            </span>
            <span>
              证书剩余 <b>{s.certIssuer ? `${s.certDays ?? "—"} 天` : "—"}</b>
            </span>
            <span>
              关键词{" "}
              <b>
                {s.keywordMatched === true
                  ? "已匹配"
                  : s.keywordMatched === false
                    ? "未匹配"
                    : "未检查"}
              </b>
            </span>
          </div>
        </>
      ) : s.protocol === "dns" ? (
        <div className="dns-answers">
          {s.answers?.length ? (
            s.answers.map((answer, i) => <code key={i}>{answer}</code>)
          ) : (
            <span>本次未返回地址记录，请结合响应状态判断。</span>
          )}
        </div>
      ) : (
        <p className="protocol-note">
          UDP
          没有连接握手，仅服务真实回应才计入成功；通用载荷未获回应不能证明端口关闭或设备离线。
        </p>
      )}
    </section>
  );
}
export function MTRSummary({ session }: { session?: Session }) {
  return (
    <>
      <section className="panel route-map">
        <div className="panel-topline">
          <div className="panel-title">路径概览</div>
          <span className="subtle">
            第 {session?.round || 0} 轮 · {session?.routeChanges?.length || 0}{" "}
            次地址变化
          </span>
        </div>
        <div className="route-nodes">
          <div className="route-node source">
            <span className="hop-number">
              <Icon name="network" size={13} />
            </span>
            <b>本机</b>
            <small>探测起点</small>
          </div>
          {(session?.hops || []).map((h) => (
            <React.Fragment key={h.ttl}>
              <span className="route-connector" />
              <div className={`route-node ${h.received ? "responding" : ""}`}>
                <span className="hop-number">{h.ttl}</span>
                <b>{h.address || "*"}</b>
                <small>{h.received ? `${number(h.avgMs)} ms` : "未回应"}</small>
              </div>
            </React.Fragment>
          ))}
          {!session?.hops?.length && (
            <span className="route-wait">开始后逐跳绘制实际响应路径</span>
          )}
        </div>
      </section>
      {session?.loopDetected && (
        <div className="banner warning">
          <Icon name="info" size={16} />
          <span>
            发现重复路由地址，可能存在环路或设备响应策略，需结合持续追踪验证。
          </span>
        </div>
      )}
    </>
  );
}
export function NumberField({
  label,
  help,
  value,
  min,
  max,
  onChange,
  disabled,
}: {
  label: string;
  help: string;
  value: number;
  min: number;
  max: number;
  onChange: (value: number) => void;
  disabled: boolean;
}) {
  return (
    <label>
      <span>
        {label} <Help text={help} field={label} />
      </span>
      <input
        type="number"
        min={min}
        max={max}
        step={1}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(Number(e.target.value))}
      />
    </label>
  );
}
export function Stat({
  label,
  value,
  unit,
  note,
  accent = "",
}: {
  label: string;
  value: string;
  unit: string;
  note: string;
  accent?: string;
}) {
  return (
    <section className={`stat-card ${accent}`} data-tone={accent}>
      <div className="stat-label">
        {label}
        <span className="stat-marker" />
      </div>
      <div className="stat-value">
        {value}
        <small>{unit}</small>
      </div>
      <div className="stat-note">{note}</div>
    </section>
  );
}
export function Empty({
  icon,
  title,
  text,
}: {
  icon: string;
  title: string;
  text: string;
}) {
  return (
    <div className="empty-state">
      <span className="empty-icon">
        <Icon name={icon} size={27} />
      </span>
      <strong>{title}</strong>
      <p>{text}</p>
    </div>
  );
}
export function savedInterval(s: Session | undefined, fallback: number) {
  try {
    return Number(JSON.parse(s?.config || "{}").intervalMs) || fallback;
  } catch {
    return fallback;
  }
}
export function LatencyChart({
  samples,
  robust,
}: {
  samples: Sample[];
  robust: boolean;
}) {
  const visible = samples.slice(-90),
    valid = visible.filter(successful),
    max = chartCeiling(
      valid.map((s) => s.rttMs),
      robust,
    );
  const width = 800,
    height = 340,
    left = 42,
    right = 14,
    top = 16,
    bottom = 28;
  const x = (i: number) =>
    left + (i / Math.max(1, visible.length - 1)) * (width - left - right);
  const y = (n: number) =>
    height - bottom - (Math.min(n, max) / max) * (height - top - bottom);
  const segments: string[] = [];
  let current = "";
  visible.forEach((s, i) => {
    if (successful(s)) {
      current += `${current ? " L" : "M"}${x(i)},${y(s.rttMs)}`;
    } else if (current) {
      segments.push(current);
      current = "";
    }
  });
  if (current) segments.push(current);
  return (
    <section className="panel latency-panel">
      <div className="panel-topline">
        <div className="panel-title">
          延迟趋势 <span className="live-tag">最近 90 次</span>
        </div>
        <div className="chart-legend">
          <span>
            <i className="legend-line" />
            往返延迟
          </span>
          <span>
            <i className="legend-dot" />
            未响应
          </span>
        </div>
      </div>
      <div className="chart-wrap">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          role="img"
          aria-label={
            samples.length ? "最近探测的延迟曲线" : "等待真实探测数据"
          }
          preserveAspectRatio="none"
        >
          <defs>
            <linearGradient id="chartFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--accent)" stopOpacity=".17" />
              <stop offset="100%" stopColor="var(--accent)" stopOpacity="0" />
            </linearGradient>
          </defs>
          {[0, 0.25, 0.5, 0.75, 1].map((t) => (
            <g key={t}>
              <line
                x1={left}
                x2={width - right}
                y1={y(max * t)}
                y2={y(max * t)}
                stroke="var(--line)"
                strokeDasharray="3 5"
              />
              <text
                x={left - 10}
                y={y(max * t) + 4}
                textAnchor="end"
                fill="var(--muted)"
                fontSize="11"
              >
                {(max * t).toFixed(max < 10 ? 2 : 0)}
              </text>
            </g>
          ))}
          {[0, 0.25, 0.5, 0.75, 1].map((t) => (
            <line
              key={t}
              x1={left + t * (width - left - right)}
              x2={left + t * (width - left - right)}
              y1={top}
              y2={height - bottom}
              stroke="var(--line)"
            />
          ))}
          {segments.map((s, i) => (
            <React.Fragment key={i}>
              <path
                d={`${s} L${s.split(" L").slice(-1)[0]?.split(",")[0].replace("M", "")},${height - bottom} L${s.split(" ")[0].split(",")[0].replace("M", "")},${height - bottom} Z`}
                fill="url(#chartFill)"
              />
              <path
                d={s}
                fill="none"
                stroke="var(--accent)"
                strokeWidth="2"
                vectorEffect="non-scaling-stroke"
              />
            </React.Fragment>
          ))}
          {visible.map((s, i) =>
            successful(s) ? (
              <circle
                key={i}
                cx={x(i)}
                cy={y(s.rttMs)}
                r={visible.length < 35 ? 2.5 : 1.5}
                fill={"var(--" + latencyTone(s.rttMs) + ")"}
              ></circle>
            ) : (
              <g key={i}>
                <line
                  x1={x(i)}
                  x2={x(i)}
                  y1={height - bottom - 8}
                  y2={height - bottom}
                  stroke="var(--danger)"
                  strokeWidth="3"
                ></line>
              </g>
            ),
          )}
          <text x={left} y={height - 7} fill="var(--muted)" fontSize="11">
            {visible.length ? time(visible[0].time) : "时间"}
          </text>
          <text
            x={width - right}
            y={height - 7}
            textAnchor="end"
            fill="var(--muted)"
            fontSize="11"
          >
            {visible.length
              ? time(visible[visible.length - 1].time)
              : "等待响应"}
          </text>
          <ScopeCursor
            points={visible.map((s, i) => ({
              x: x(i),
              value: successful(s) ? s.rttMs : undefined,
              heading: "#" + s.seq + " · " + time(s.time),
            }))}
            width={width}
            top={top}
            bottom={height - bottom}
            left={left}
            right={right}
            y={y}
          />
        </svg>
        {!samples.length && (
          <div className="chart-empty">
            <Icon name="pulse" size={28} />
            <span>开始探测后生成实时曲线</span>
          </div>
        )}
      </div>
      <div className="chart-bottom">
        <span>
          RTT <b>ms</b>
        </span>
        <span>底部标出未响应请求，橙点标出超量程峰值。悬停可看实际时延。</span>
      </div>
    </section>
  );
}
