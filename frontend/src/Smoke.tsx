import { ScopeCursor } from "./ScopeCursor";
import { useId, useMemo } from "react";
import type { Sample } from "./types";
export function quantile(sorted: number[], p: number) {
  if (!sorted.length) return 0;
  const x = (sorted.length - 1) * p,
    k = Math.floor(x);
  return sorted[k] + (sorted[Math.ceil(x)] - sorted[k]) * (x - k);
}
export function chartCeiling(values: number[], robust: boolean) {
  if (!values.length) return 1;
  const ordered = [...values].sort((a, b) => a - b);
  if (!robust || ordered.length < 5)
    return Math.max(0.1, ordered.at(-1)!) * 1.08;
  const p95 = ordered[Math.max(0, Math.floor(0.95 * (ordered.length - 1)))];
  return Math.max(0.1, p95 * 1.25);
}
export function smokeBins(samples: Sample[], interval: number) {
  const points = samples
    .slice(-4500)
    .filter(
      (s) => s.status !== "cancelled" && Number.isFinite(Date.parse(s.time)),
    )
    .sort((a, b) => a.seq - b.seq);
  const byPacket = interval >= 1000,
    stride = Math.min(10, Math.max(5, Math.round(10000 / interval)));
  const groups = new Map<number, Sample[]>();
  for (const p of points) {
    const key = byPacket
      ? Math.floor((p.seq - 1) / stride)
      : Math.floor(Date.parse(p.time) / 1000);
    const g = groups.get(key) || [];
    g.push(p);
    groups.set(key, g);
  }
  return {
    stride: byPacket ? stride : 0,
    bins: [...groups]
      .sort(([a], [b]) => a - b)
      .slice(-90)
      .map(([key, g]) => {
        const values = g
          .filter((s) => s.status === "success" && Number.isFinite(s.rttMs))
          .map((s) => s.rttMs)
          .sort((a, b) => a - b);
        return {
          key,
          time: Date.parse(g[0].time),
          end: Date.parse(g[g.length - 1].time),
          loss: 1 - values.length / g.length,
          values,
          median: quantile(values, 0.5),
          count: g.length,
        };
      }),
  };
}
export function SmokeChart({
  samples,
  interval,
  robust,
}: {
  samples: Sample[];
  interval: number;
  robust: boolean;
}) {
  const id = useId().replace(/:/g, ""),
    { bins, stride } = useMemo(
      () => smokeBins(samples, interval),
      [samples, interval],
    );
  if (!bins.length)
    return <div className="chart-standby">等待首个探测样本</div>;
  const width = 1000,
    height = 342,
    left = 55,
    right = 18,
    top = 19,
    bottom = 306;
  const max = chartCeiling(
      bins.flatMap((b) => b.values),
      robust,
    ),
    y = (v: number) => bottom - ((bottom - top) * Math.min(v, max)) / max;
  const start = bins[0].key,
    end = bins.at(-1)!.key;
  const x = (n: number) =>
    end === start
      ? width / 2
      : left + ((width - left - right) * (n - start)) / (end - start);
  const color = (loss: number) =>
    loss === 0
      ? "var(--accent)"
      : loss < 0.4
        ? "var(--warning)"
        : "var(--danger)";
  return (
    <div>
      <svg
        viewBox={"0 0 " + width + " " + height}
        preserveAspectRatio="none"
        className="alpha-smoke"
        role="img"
        aria-label="分层烟雾与中位延迟"
      >
        <defs>
          {bins.map((b, i) => (
            <linearGradient key={b.key} id={id + i}>
              <stop stopColor={color(bins[Math.max(0, i - 1)].loss)} />
              <stop offset="1" stopColor={color(b.loss)} />
            </linearGradient>
          ))}
        </defs>
        {[0, 0.25, 0.5, 0.75, 1].map((t) => (
          <g key={t}>
            <line
              x1={left}
              x2={width - right}
              y1={y(t * max)}
              y2={y(t * max)}
              stroke="var(--line)"
            />
            <text x="2" y={y(t * max) + 3} fill="var(--secondary)">
              {(max * t).toFixed(2)}
            </text>
          </g>
        ))}
        {bins.map((b, i) => {
          const p = bins[i - 1],
            px = x(b.key),
            connected =
              p &&
              p.key === b.key - 1 &&
              p.values.length > 0 &&
              b.values.length > 0,
            paint = "url(#" + id + i + ")";
          return (
            <g key={b.key}>
              {b.values.length > 0 && (
                <>
                  {[0, 0.1, 0.25, 0.4].map((q, j) => {
                    const hi = y(quantile(b.values, 1 - q)),
                      lo = y(quantile(b.values, q));
                    return connected ? (
                      <polygon
                        key={q}
                        points={[
                          [x(p.key), y(quantile(p.values, 1 - q))],
                          [px, hi],
                          [px, lo],
                          [x(p.key), y(quantile(p.values, q))],
                        ]
                          .map((a) => a.join(","))
                          .join(" ")}
                        fill={paint}
                        opacity={0.1 + j * 0.06}
                      />
                    ) : (
                      <line
                        key={q}
                        x1={px}
                        x2={px}
                        y1={hi}
                        y2={lo}
                        stroke={color(b.loss)}
                        strokeWidth={6 - j}
                        opacity={0.3 + j * 0.1}
                      />
                    );
                  })}
                  {connected && (
                    <line
                      x1={x(p.key)}
                      x2={px}
                      y1={y(p.median)}
                      y2={y(b.median)}
                      stroke={paint}
                      strokeWidth="2.4"
                    />
                  )}
                  <circle
                    cx={px}
                    cy={y(b.median)}
                    r="2.4"
                    fill={color(b.loss)}
                  />
                  {b.values.at(-1)! > max && (
                    <path
                      d={"M" + (px - 4) + " " + (top + 6) + "l4 -6 4 6z"}
                      fill="var(--warning)"
                    />
                  )}
                </>
              )}
              {b.loss > 0 && (
                <rect
                  x={px - 3}
                  y={bottom + 3}
                  height={3 + 12 * b.loss}
                  width="6"
                  fill={color(b.loss)}
                />
              )}
            </g>
          );
        })}
        <ScopeCursor
          points={bins.map((b) => ({
            x: x(b.key),
            value: b.values.length ? b.median : undefined,
            heading: new Date(b.time).toLocaleTimeString("zh-CN"),
            detail: "丢包 " + (b.loss * 100).toFixed(0) + "%",
          }))}
          width={width}
          top={top}
          bottom={bottom}
          left={left}
          right={right}
          y={y}
          values={bins.flatMap((b) => b.values)}
        />
      </svg>
      <div className="alpha-axis">
        <span>{new Date(bins[0].time).toLocaleTimeString()}</span>
        <span>{new Date(bins.at(-1)!.end).toLocaleTimeString()}</span>
      </div>
      <p className="subtle">
        {stride ? "每 " + stride + " 个连续包一组" : "每秒一组"} ·
        主线为中位数，色带由外向内覆盖全部、80%、50%、20%
        的响应。橙红色表示丢包，顶部三角表示峰值超出当前坐标。
      </p>
    </div>
  );
}
