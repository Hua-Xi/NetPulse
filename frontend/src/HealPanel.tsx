import { useEffect, useState } from "react";
import {
  HealApply,
  HealCheck,
  HealLatest,
  HealUndoProxy,
  RestartAsAdmin,
} from "../wailsjs/go/main/App";
import type { autoheal, main } from "../wailsjs/go/models";
import { useDecision } from "./Dialog";
import { maskAddresses } from "./sharePrivacy";
function useHealLatest() {
  const [view, set] = useState<main.HealView>();
  useEffect(() => {
    let live = true,
      timer = 0;
    async function tick() {
      try {
        const next = await HealLatest();
        if (live) set(next);
      } catch {
        /* The desktop can still be starting. */
      } finally {
        if (live) timer = window.setTimeout(tick, 1600);
      }
    }
    void tick();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, []);
  return [view, set] as const;
}
export function SentinelNotice({ open }: { open: () => void }) {
  const [v] = useHealLatest();
  if (v?.source !== "插线哨兵" || !v.report?.plans?.length) return null;
  return (
    <div className="overview-bar warn">
      <b>刚插上的网线有 {v.report.plans.length} 个修复建议</b>
      <button onClick={open}>去首页查看</button>
    </div>
  );
}
const verdict = (v: string) =>
  v === "ok" ? "通" : v === "fail" ? "失败" : "未测到";
export function HealPanel({ index = 0 }: { index?: number }) {
  const [view, set] = useHealLatest(),
    [busy, wait] = useState(false),
    [note, say] = useState("");
  const decide = useDecision();
  const report =
    view?.report && (!index || index === view.report.evidence.index)
      ? view.report
      : undefined;
  const r =
    view?.result && (!index || view.result.before?.evidence.index === index)
      ? view.result
      : undefined;
  function safe(s: string) {
    return document.documentElement.dataset.shareMask === "on"
      ? maskAddresses(s)
      : s;
  }
  async function run(fn: () => Promise<void>) {
    if (busy) return;
    wait(true);
    say("");
    try {
      await fn();
      set(await HealLatest());
    } catch (e) {
      say(String(e));
    } finally {
      wait(false);
    }
  }
  async function fix(p: autoheal.Plan) {
    if (!report) return;
    if (p.needsAdmin && !report.evidence.admin) {
      if (
        await decide(
          "这一步需要管理员权限。以管理员身份重开网卡管家后，请重新检查并选择修复。",
        )
      )
        await RestartAsAdmin();
      return;
    }
    if (
      await decide(
        safe(p.title + "。" + p.detail) +
          (p.guarded
            ? " 将先保存网卡配置。30 秒内没有确认网络正常，就会自动还原。"
            : "") +
          " 允许本次修复？",
      )
    )
      await HealApply(report.evidence.index, p.id, true);
  }
  return (
    <section className="panel heal-panel">
      <header>
        <div>
          <h2>一键离线自愈</h2>
          <p>
            {report
              ? safe(
                  "正在查看 " +
                    report.evidence.adapter +
                    " · 默认出口 " +
                    (report.evidence.exit || "未找到"),
                )
              : "先查网卡、系统代理和 DNS，再选要修的那一步。"}
          </p>
        </div>
        <button
          className="button primary"
          disabled={busy}
          onClick={() =>
            run(async () => {
              await HealCheck(index);
            })
          }
        >
          {busy ? "处理中…" : "检查修复建议"}
        </button>
      </header>
      {report && (
        <>
          <small>
            {view?.source} · 网关 {verdict(report.evidence.gatewayTest)} / DNS{" "}
            {verdict(report.evidence.dnsTest)} / 外网{" "}
            {verdict(report.evidence.connectivity)}
          </small>
          {report.plans?.length ? (
            report.plans.map((p) => (
              <article key={p.id}>
                <div>
                  <b>{p.title}</b>
                  <p>{safe(p.detail)}</p>
                  <small>
                    {[
                      p.needsAdmin ? "需要管理员权限" : "当前用户可操作",
                      p.guarded ? "先备份 · 30 秒自动还原" : "修完自动复测",
                    ].join(" · ")}
                  </small>
                </div>
                <button disabled={busy} onClick={() => run(() => fix(p))}>
                  {p.needsAdmin && !report.evidence.admin
                    ? "以管理员身份重开"
                    : "允许修复"}
                </button>
              </article>
            ))
          ) : (
            <p>这次检查没找到可以自动修复的问题。</p>
          )}
        </>
      )}
      {r && (
        <div className="heal-result">
          <b>修复前 → 修复后</b>
          <p>{safe(r.summary)}</p>
          {r.backupId && <small>备份编号 {r.backupId}</small>}
          {view?.action === "heal_disable_stale_proxy" && r.backupId && (
            <button
              disabled={busy}
              onClick={() =>
                run(async () => {
                  if (
                    await decide("恢复上次保存的系统代理地址并重新开启代理？")
                  )
                    await HealUndoProxy(r.backupId, true);
                })
              }
            >
              撤销代理修改
            </button>
          )}
        </div>
      )}
      {note && <p role="status">{safe(note)}</p>}
    </section>
  );
}
