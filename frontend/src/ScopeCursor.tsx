import { useMemo, useState } from "react";
export const latencyTone = (ms: number, loss = false) =>
  loss || ms > 100 ? "danger" : ms >= 30 ? "warning" : "accent";
export type Point = {
  x: number;
  value?: number;
  heading: string;
  detail?: string;
};
export function ScopeCursor({
  points,
  width,
  top,
  bottom,
  left = 0,
  right = 0,
  y,
  values,
  unit = "ms",
}: {
  points: Point[];
  width: number;
  top: number;
  bottom: number;
  left?: number;
  right?: number;
  y: (n: number) => number;
  values?: number[];
  unit?: string;
}) {
  const [at, pick] = useState<number>();
  const valid = useMemo(
    () =>
      (
        values ??
        points.flatMap((p) => (p.value === undefined ? [] : [p.value]))
      )
        .slice()
        .sort((a, b) => a - b),
    [points, values],
  );
  if (!points.length) return null;
  const avg = valid.reduce((a, b) => a + b, 0) / valid.length,
    p95 = valid[Math.ceil(valid.length * 0.95) - 1];
  const p =
    at !== undefined ? points[Math.min(at, points.length - 1)] : undefined;
  const box = p
    ? Math.min(
        width - right - 167,
        Math.max(left, p.x + (p.x > width * 0.72 ? -169 : 8)),
      )
    : 0;
  return (
    <g className="scope-layer">
      {valid.length > 0 &&
        [
          [avg, "平均"],
          [p95, "P95"],
        ].map(([v, label], i) => (
          <g key={label}>
            <line
              x1={left}
              x2={width - right}
              y1={y(+v)}
              y2={y(+v)}
              stroke={i ? "var(--warning)" : "var(--info)"}
              opacity=".5"
              strokeDasharray="5 6"
            />
            <text
              x={i ? width - right - 4 : left + 4}
              y={Math.max(top + 12, y(+v) - 4)}
              textAnchor={i ? "end" : "start"}
              fill={i ? "var(--warning)" : "var(--info)"}
            >
              {label} {Number(v).toFixed(2)} {unit}
            </text>
          </g>
        ))}
      {p && (
        <g pointerEvents="none">
          <line
            x1={p.x}
            x2={p.x}
            y1={top}
            y2={bottom}
            stroke="var(--secondary)"
            strokeDasharray="3 3"
          />
          {p.value !== undefined && (
            <circle
              cx={p.x}
              cy={y(p.value)}
              r="4"
              fill={"var(--" + (unit === "ms" ? latencyTone(p.value) : "accent") + ")"}
            />
          )}
          <rect
            x={box}
            y={top + 4}
            width={162}
            height={50}
            rx={5}
            fill="var(--tooltip-bg)"
          />
          <text x={box + 9} y={top + 23} fill="var(--tooltip-fg)">
            {p.heading}
          </text>
          <text x={box + 9} y={top + 43} fill="var(--tooltip-fg)">
            {p.value === undefined ? "未响应" : p.value.toFixed(2) + " " + unit}{" "}
            {p.detail}
          </text>
        </g>
      )}
      <rect
        x={left}
        y={top}
        width={width - left - right}
        height={bottom - top}
        fill="transparent"
        tabIndex={0}
        aria-label={unit === "ms" ? "逐点查看延迟，左右方向键切换" : "逐点查看光纤曲线，左右方向键切换"}
        onPointerMove={(e) => {
          const svg = e.currentTarget.ownerSVGElement;
          if (!svg) return;
          const pt = svg.createSVGPoint();
          pt.x = e.clientX;
          pt.y = e.clientY;
          const c = svg.getScreenCTM();
          if (!c) return;
          const pos = pt.matrixTransform(c.inverse()).x;
          let near = 0;
          points.forEach((v, i) => {
            if (Math.abs(v.x - pos) < Math.abs(points[near].x - pos)) near = i;
          });
          pick(near);
        }}
        onPointerLeave={() => pick(undefined)}
        onFocus={() => pick(0)}
        onBlur={() => pick(undefined)}
        onKeyDown={(e) => {
          if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
            e.preventDefault();
            pick(
              Math.min(
                points.length - 1,
                Math.max(0, (at || 0) + (e.key === "ArrowRight" ? 1 : -1)),
              ),
            );
          }
        }}
      />
    </g>
  );
}
