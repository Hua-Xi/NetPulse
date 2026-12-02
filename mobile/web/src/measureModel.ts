export const roles = ["默认网关", "核心或汇聚", "运营商第一跳", "业务目标"];
export type Reading = {
  ok: boolean;
  unknown?: boolean;
  rtt: number;
  method?: string;
};
export type Frame = {
  at: number;
  elapsedMs: number;
  points: Reading[];
  event: string;
};
export type Capture = {
  config: {
    targets: string[];
    thresholdMs: number;
    intervalMs: number;
    durationSec: number;
    route: string[];
  };
  frames: Frame[];
};
export type Task = {
  running: boolean;
  kind?: string;
  startedAt?: number;
  cancelled?: boolean;
  error?: string;
  count?: number;
  latest?: Frame;
  config?: Capture["config"];
  result?: unknown;
};
export type MeasureStatus = {
  speed: Task;
  lan: Task;
  ghost: Task;
  savedId: string;
  saveError?: string;
};
export type FileInfo = { id: string; savedAt: number; bytes: number };

export function reading(p?: Reading) {
  if (!p || p.unknown) return "未测到";
  if (!p.ok) return "未收到回应";
  return p.rtt.toFixed(1) + " ms" + (p.method ? " · " + p.method : "");
}
export function jumpEvent(frames: Frame[], from: number, direction: -1 | 1) {
  for (let i = from + direction; i >= 0 && i < frames.length; i += direction)
    if (frames[i].event) return i;
  return from;
}
export function series(frames: Frame[], point: number, maximum: number) {
  if (!frames.length) return "";
  const duration = Math.max(frames[frames.length - 1].elapsedMs, 1);
  const path: string[] = [];
  let broken = true,
    lastPixel = -1,
    lastY = "";
  for (const f of frames) {
    const p = f.points[point];
    if (!p || !p.ok || p.unknown) {
      broken = true;
      continue;
    }
    const x = Math.round(4 + (292 * f.elapsedMs) / duration);
    const y = Math.max(4, 94 - (90 * p.rtt) / maximum).toFixed(1);
    // Several frames can share one screen column. Keep vertical excursions in that column.
    if (!broken && x === lastPixel && y === lastY) continue;
    path.push((broken ? "M" : "L") + x + " " + y);
    if (broken) path.push("h.4");
    lastPixel = x;
    lastY = y;
    broken = false;
  }
  return path.join(" ");
}
