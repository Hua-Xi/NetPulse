export type PowerStage = "discovery" | "management" | "media";
export type PowerReply = {state: string; detail: string; responded?: boolean; atMs?: number};
export type PowerStep = {state: string; detail: string; ms?: number};
export type PowerView = {active: boolean; status: string; started: number; discovery: PowerStep; management: PowerStep; media: PowerStep};
export type PowerProbe = (stage: PowerStage, track: (abort: () => void) => void) => Promise<PowerReply>;

export function beginPowerTimer(measure: PowerProbe, authorized: boolean, render: (data: PowerView) => void,
    timeout = 120000, pause = 1200, now: () => number = Date.now) {
  const stages: PowerStage[] = ["discovery", "management", "media"];
  const aborts: Partial<Record<PowerStage, () => void>> = {};
  const timers: Partial<Record<PowerStage, ReturnType<typeof setTimeout>>> = {};
  const waiting = () => ({state: "waiting", detail: "等待现场应答"});
  let view: PowerView = {active: true, status: "计时中", started: now(), discovery: waiting(), management: waiting(),
    media: authorized ? waiting() : {state: "untested", detail: "未测（未提供授权视频凭据）"}};
  const deadline = setTimeout(() => finish("计时已超时", "timeout"), timeout);
  function finish(status: string, state: string, detail?: string) {
    if (!view.active) return;
    view = {...view, active: false, status};
    clearTimeout(deadline);
    for (const stage of stages) {
      if (timers[stage] !== undefined) clearTimeout(timers[stage]);
      aborts[stage]?.();
      if (view[stage].state === "waiting") view[stage] = {state, detail: detail || view[stage].detail + "（未完成）"};
    }
    render({...view});
  }
  async function poll(stage: PowerStage) {
    if (!view.active || view[stage].state !== "waiting") return;
    if (now() - view.started >= timeout) { finish("计时已超时", "timeout"); return; }
    try {
      const r = await measure(stage, abort => { if (view.active) aborts[stage] = abort; else abort(); });
      delete aborts[stage];
      if (!view.active) return;
      if ((r.atMs || now()) - view.started > timeout) { finish("计时已超时", "timeout"); return; }
      if (r.state === "ambiguous") { finish("应答归属待核对", "ambiguous", r.detail); return; }
      const at = Math.max(0, Math.min(now(), r.atMs || now()) - view.started);
      if (r.responded && (view.discovery.state === "waiting" || at < (view.discovery.ms ?? Infinity))) {
        view.discovery = {state:"ok", detail:r.detail, ms:at};
      }
      // Discovery may finish first through an independent port or media response.
      // A late pending probe cannot replace a completed stage with "waiting".
      if (view[stage].state === "waiting") {
        view[stage] = {state:r.state, detail:r.detail, ms:r.state === "ok" ? at : undefined};
      }
      if (stages.every(s => view[s].state !== "waiting")) { finish("计时结束", "done"); return; }
      render({...view});
      if (view[stage].state === "waiting") timers[stage] = setTimeout(() => { void poll(stage); }, pause);
    } catch (e) {
      if (!view.active) return;
      // A core binding or network error invalidates the selection for all three probes.
      finish("计时中止", "failed", e instanceof Error ? e.message : "现场检测未完成");
    }
  }
  render({...view});
  stages.forEach(s => { if (view[s].state === "waiting") void poll(s); });
  return () => finish("计时已停止", "stopped");
}
