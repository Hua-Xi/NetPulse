import { AskAIButton } from "./aiHandoff";
import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { ghostloss } from "../wailsjs/go/models";
import { FieldBox } from "./field080";
import { presentedText } from "./sharePrivacy";
const roles = [
  "本机默认网关",
  "核心 / 汇聚交换机",
  "运营商第一跳",
  "目标业务 / 外网 DNS",
];
const colors = [
  "var(--accent)",
  "var(--warning)",
  "var(--danger)",
  "var(--info)",
];
type View = Awaited<ReturnType<typeof api.GhostFrames>>;
type Frame = View["frames"][number];
function Waves({ frames }: { frames: Frame[] }) {
  const width = 800,
    height = 154,
    samples = frames.slice(-180);
  if (!samples.length)
    return <p>开始采集后，四个位置的响应会按同一时刻对齐。</p>;
  const peak = Math.max(
    1,
    ...samples.flatMap((f) => f.points.filter((p) => p.ok).map((p) => p.rtt)),
  );
  const first = samples[0].elapsedMs,
    span = Math.max(1, samples[samples.length - 1].elapsedMs - first);
  const x = (f: Frame) => 6 + ((f.elapsedMs - first) / span) * (width - 12);
  return (
    <figure>
      <svg
        viewBox={"0 0 " + width + " " + height}
        className="wave080"
        aria-label="四点同轴延迟与丢包"
        role="img"
      >
        {roles.map((role, i) => {
          let move = true;
          let path = "";
          return (
            <g key={role}>
              {samples.map((f, k) => {
                const p = f.points[i];
                if (!p?.ok) {
                  move = true;
                  return (
                    p &&
                    !p.unknown && (
                      <circle
                        key={k}
                        cx={x(f)}
                        cy={6 + i * 4}
                        r="2.8"
                        fill={colors[i]}
                      />
                    )
                  );
                }
                const y = height - 8 - (p.rtt / peak) * (height - 32);
                path +=
                  (move ? "M" : "L") +
                  x(f).toFixed(2) +
                  " " +
                  y.toFixed(2) +
                  " ";
                move = false;
                return (
                  <circle key={k} cx={x(f)} cy={y} r="1.5" fill={colors[i]} />
                );
              })}
              <path d={path} fill="none" stroke={colors[i]} strokeWidth="1.5" />
            </g>
          );
        })}
      </svg>
      <figcaption>
        最近 {samples.length} 轮 · 纵轴 0–{peak} ms ·
        顶部圆点表示超时，空缺表示未测到。
      </figcaption>
    </figure>
  );
}
export function GhostPanel({
  expanded = false,
  masked,
  gateway,
}: {
  masked: boolean;
  gateway: string;
  expanded?: boolean;
}) {
  const [targets, setTargets] = useState([gateway, "", "", "223.5.5.5"]),
    [interval, pace] = useState(750),
    [duration, seconds] = useState(60),
    [threshold, level] = useState(100);
  const [view, V] = useState<View>(),
    [frames, F] = useState<Frame[]>([]),
    [busy, B] = useState(false),
    [msg, M] = useState("");
  const cursor = useRef({ id: 0, n: 0 }),
    editedGateway = useRef(false);
  useEffect(() => {
    if (gateway && !editedGateway.current)
      setTargets((t) => [gateway, ...t.slice(1)]);
  }, [gateway]);
  useEffect(() => {
    let live = true,
      timer = 0;
    async function poll() {
      let delay = 650;
      try {
        const { id, n } = cursor.current,
          v = await api.GhostFrames(id, n);
        if (!live || !v) return;
        const batch = v.frames || [];
        if (v.id !== id || batch.length) {
          F((old) => [...(v.id === id ? old.slice(0, v.from) : []), ...batch]);
          cursor.current = { id: v.id, n: v.from + batch.length };
        }
        V(v);
        if (v.from + batch.length < v.total) delay = 15;
      } catch (e) {
        if (live) M(String(e));
      } finally {
        if (live) timer = window.setTimeout(poll, delay);
      }
    }
    void poll();
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, []);
  async function action(f: () => Promise<void>) {
    B(true);
    M("");
    try {
      await f();
    } catch (e) {
      M(String(e));
    } finally {
      B(false);
    }
  }
  const active = !!view?.running,
    labels = view?.config?.targets || [],
    last = frames.at(-1);
  return (
    <FieldBox expanded={expanded} title="4 点同轴幽灵丢包取证">
      {!active && frames.length>0 && <AskAIButton moduleName="幽灵丢包与黑匣子"
        summaryText={"共 "+frames.length+" 轮 · 已配置 "+labels.filter(Boolean).length+" 个测量点。"} />}
      <p>
        按实际线路填写，可留空。运营商第一跳可从 MTR
        确认。页面切走后继续记录，最长 30 分钟。
      </p>
      <form data-task-controls="ghostloss"
        onSubmit={(e) => {
          e.preventDefault();
          void action(async () => {
            const id = await api.StartGhost(
              new ghostloss.Config({
                targets,
                intervalMs: interval,
                durationSec: duration,
                thresholdMs: threshold,
                route: [],
              }),
            );
            M("采集已启动 · " + id);
          });
        }}
      >
        <fieldset disabled={active || busy}>
          <div className="targets080">
            {roles.map((s, i) => (
              <label key={s}>
                {s}
                <input
                  value={targets[i]}
                  placeholder={i === 0 ? "网关 IP" : "可留空"}
                  onChange={(e) => {
                    if (!i) editedGateway.current = true;
                    setTargets((t) =>
                      t.map((v, k) => (k === i ? e.target.value : v)),
                    );
                  }}
                />
              </label>
            ))}
          </div>
          <div className="controls080">
            <label>
              采样间隔 ms
              <input
                type="number"
                min="500"
                max="60000"
                value={interval}
                onChange={(e) => pace(+e.target.value)}
              />
            </label>
            <label>
              采集秒数
              <input
                type="number"
                min="1"
                max="1800"
                value={duration}
                onChange={(e) => seconds(+e.target.value)}
              />
            </label>
            <label>
              尖峰阈值 ms
              <input
                type="number"
                min="1"
                max="60000"
                value={threshold}
                onChange={(e) => level(+e.target.value)}
              />
            </label>
            <button className="primary">开始同轴取证</button>
          </div>
        </fieldset>
      </form>
      <div className="controls080">
        <button
          disabled={!active || busy}
          onClick={() =>
            void action(async () => {
              await api.StopFieldAudit("ghostloss");
              M("正在停止");
            })
          }
        >
          停止同轴采集
        </button>
        <button
          disabled={active || !frames.length || busy}
          onClick={() =>
            void action(async () => {
              const path = await api.ExportGhost(view!.id, masked);
              if (path) M("已保存 " + path);
            })
          }
        >
          导出交互式 HTML 时间胶囊
        </button>
      </div>
      <p role="status">
        {msg} {view?.note} {frames.length ? frames.length + " 轮" : ""}
      </p>
      <Waves frames={frames} />
      <div className="legend080">
        {roles.map((s, i) => {
          const p = last?.points[i];
          return (
            <span key={s}>
              <i style={{ background: colors[i] }} />
              {s} · {presentedText(labels[i] || "未选")}{" "}
              {p && !p.unknown ? (p.ok ? p.rtt + " ms" : "超时") : ""}
            </span>
          );
        })}
      </div>
      {frames.some((f) => f.event) && (
        <ol>
          {frames
            .filter((f) => f.event)
            .slice(-8)
            .reverse()
            .map((f) => (
              <li key={f.at}>
                {new Date(f.at).toLocaleTimeString()} · {f.event}
              </li>
            ))}
        </ol>
      )}
    </FieldBox>
  );
}
