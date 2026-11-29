import { useEffect, useState } from "react";
import {
  TargetBookmarks,
  SetTargetBookmark,
  PhysicalProbeAddress,
} from "../wailsjs/go/main/App";
import type { HistoryRecord, Session } from "./types";
import { cleanTarget, ipLabel, proxyIP } from "./targets";
import { Icon } from "./Icon";
import type { Workbench } from "./useWorkbench";

export function IPBadge({ value }: { value: string }) {
  const match = ipLabel(value);
  return match ? (
    <span
      className="ip-badge"
      data-tone={match.tone}
      title={match.label + " · " + match.cidr}
    >
      {match.label}
    </span>
  ) : null;
}
type Star = { target: string; note: string };
export function TargetMenu({
  target,
  history,
  select,
  refresh,
  notify,
  disabled,
}: {
  target: string;
  history: HistoryRecord[];
  select: (v: string) => void;
  refresh: () => void;
  notify: (s: string, error?: boolean) => void;
  disabled: boolean;
}) {
  const [open, setOpen] = useState(false),
    [stars, setStars] = useState<Star[]>([]),
    [note, setNote] = useState(""),
    [saving, save] = useState(false);
  const current = stars.find((s) => s.target === target);
  useEffect(() => {
    setNote(current?.note || "");
  }, [target, current?.note]);
  useEffect(() => {
    if (!open || !window.go?.main?.App) return;
    let alive = true;
    refresh();
    TargetBookmarks()
      .then((rs) => {
        if (alive) setStars(rs || []);
      })
      .catch((e) => {
        if (alive) notify(String(e));
      });
    return () => {
      alive = false;
    };
  }, [open, refresh, notify]);
  const recents = Array.from(
    new Set(
      history
        .filter((r) => ["ping", "mtr", "size", "mtu"].includes(r.kind))
        .map((r) => r.target),
    ),
  )
    .filter((t) => !stars.some((s) => s.target === t))
    .slice(0, 30);
  async function persist(on: boolean) {
    save(true);
    try {
      await SetTargetBookmark(target, note, on);
      setStars((await TargetBookmarks()) || []);
      notify(on ? "已保存目标星标" : "已取消星标", false);
    } catch (e) {
      notify(String(e));
    } finally {
      save(false);
    }
  }
  return (
    <details
      className="target-menu"
      onToggle={(e) => setOpen(e.currentTarget.open)}
    >
      <summary>历史与星标</summary>
      {open && (
        <div className="target-menu-body">
          <label>
            选择目标
            <select
              disabled={disabled}
              aria-label="历史与星标目标"
              value=""
              onChange={(e) => {
                if (e.target.value) select(e.target.value);
              }}
            >
              <option value="">选择目标</option>
              <optgroup label="星标目标">
                {stars.map((s) => (
                  <option key={s.target} value={s.target}>
                    {s.target}
                    {s.note ? " · " + s.note : ""}
                  </option>
                ))}
              </optgroup>
              <optgroup label="最近使用">
                {recents.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </optgroup>
            </select>
          </label>
          <label>
            星标备注
            <input
              value={note}
              placeholder="例如：机房主路由"
              maxLength={80}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <button
            type="button"
            disabled={!target.trim() || saving || !window.go?.main?.App}
            onClick={() => void persist(true)}
          >
            {current ? "更新星标备注" : "☆ 收藏当前目标"}
          </button>
          {current && (
            <button
              type="button"
              disabled={saving}
              onClick={() => void persist(false)}
            >
              取消星标
            </button>
          )}
        </div>
      )}
    </details>
  );
}
export function PhysicalSource({ model }: { model: Workbench }) {
  const { mode, config, environment, tunnel, setField, notify, running } =
    model;
  const tun = environment?.interfaces.some(
    (n) => n.up && (n.addresses || []).some((v) => proxyIP(v.split("/")[0])),
  );
  if (!["ping", "mtr"].includes(mode) || (!tun && !tunnel)) return null;
  const canBind =
    mode === "mtr" || ["icmp", "tcp", "dns", "udp"].includes(config.protocol);
  return (
    <div className="tun-advice" role="status">
      <Icon name="route" size={16} />
      <span>
        {tunnel || "检测到代理虚拟网卡地址，探测可能经过代理。"}
        {!canBind && "可在 ICMP 或 TCP 探测中指定物理网卡复测。"}
      </span>
      {canBind && (
        <button
          type="button"
          disabled={!!running}
          onClick={async () => {
            try {
              const v = await PhysicalProbeAddress(
                cleanTarget(config.target, "icmp").includes(":"),
              );
              setField("source", v.source);
              notify(
                "已选 " +
                  v.interface +
                  " · " +
                  v.source +
                  "，下次探测使用此源地址",
                false,
              );
            } catch (e) {
              notify(String(e));
            }
          }}
        >
          一键改用物理网卡发包
        </button>
      )}
    </div>
  );
}
export function DomesticAdvice({ session }: { session?: Session }) {
  const last = session?.samples?.at(-1);
  if (!session || !last) return null;
  let port = 0;
  try {
    port = JSON.parse(session.config || "{}").port;
  } catch {}
  if (last.protocol === "dns" && (last.answers || []).some(proxyIP))
    return (
      <p className="tun-advice">
        DNS 返回了代理或压测保留地址，疑似代理接管
        DNS。可在关闭代理或切换解析器后对照结果。
      </p>
    );
  if (last.protocol === "tcp" && port === 443 && last.status === "timeout")
    return (
      <p className="tun-advice">
        443 端口未在限时内回应。请先确认 HTTPS
        已监听，再核对安全组、防火墙以及安全狗、宝塔面板的端口放行记录。
      </p>
    );
  return null;
}
