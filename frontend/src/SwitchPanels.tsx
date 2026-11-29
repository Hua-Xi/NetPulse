import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { Dialog } from "./Dialog";
import { presentedText } from "./sharePrivacy";

type Audit = Awaited<ReturnType<typeof api.RunSNMP>>;
// Virtual interfaces and raw ifIndex values do not identify a physical jack.
export function jack(name: string) {
  const m =
    /^(Gi(?:gabitEthernet)?|GE|Te(?:nGigabitEthernet)?|XGE|Ethernet|Eth|FastEthernet|Fa|Ten-GigabitEthernet|TwentyFiveGigE|FortyGigabitEthernet|HundredGigE)\s*((?:\d+\/)*)(\d+)$/i.exec(
      name.trim(),
    );
  if (!m || +m[3] < 1 || +m[3] > 256) return;
  return { bank: m[1] + m[2], slot: +m[3] };
}
export function PortLights({ audit }: { audit: Audit }) {
  const [size, S] = useState(24),
    [selected, B] = useState(""),
    [page, P] = useState(0);
  const rows = (audit.ports || []).flatMap((p) => {
    const j = jack(p.name);
    return j ? [{ ...j, p }] : [];
  });
  const banks = [...new Set(rows.map((r) => r.bank))],
    bank = banks.includes(selected) ? selected : banks[0];
  const group = rows.filter((r) => r.bank === bank),
    max = Math.max(1, ...group.map((v) => v.slot)),
    pages = Math.max(1, Math.ceil(max / size)),
    cur = Math.min(page, pages - 1);
  return (
    <section className="switch-face">
      <header>
        <h3>交换机面板灯阵</h3>
        <div className="final-actions">
          {banks.length > 0 && (
            <select
              aria-label="接口组"
              value={bank}
              onChange={(e) => {
                B(e.target.value);
                P(0);
              }}
            >
              {banks.map((v) => (
                <option key={v}>{v}</option>
              ))}
            </select>
          )}
          <select
            aria-label="面板端口数"
            value={size}
            onChange={(e) => {
              S(+e.target.value);
              P(0);
            }}
          >
            <option value={24}>24 口</option>
            <option value={48}>48 口</option>
          </select>
          {pages > 1 && (
            <select
              aria-label="端口范围"
              value={cur}
              onChange={(e) => P(+e.target.value)}
            >
              {Array.from({ length: pages }, (_, i) => (
                <option key={i} value={i}>
                  {1 + i * size} – {Math.min((i + 1) * size, max)}
                </option>
              ))}
            </select>
          )}
        </div>
      </header>
      <div className="jack-grid">
        {Array.from({ length: size }, (_, i) => {
          const n = i + cur * size + 1,
            p = group.find((v) => v.slot === n)?.p;
          const state = !p
            ? "未读到"
            : p.faults?.some((f) => f.count > 0)
              ? "有错包"
              : !p.up
                ? "未连接"
                : p.speed > 0 && p.speed <= 100
                  ? "百兆及以下"
                  : "在线";
          return (
            <div
              key={n}
              className="jack"
              data-state={state}
              title={
                (p?.name || String(n)) +
                " · " +
                state +
                (p?.up ? " · " + p.speed + " Mbps" : "")
              }
            >
              <span>{n}</span>
              <i />
            </div>
          );
        })}
      </div>
      <small>
        绿 · 在线　黄 · 百兆及以下　红 · 有错包　灰 · 未连接或未读到
      </small>
      {!!audit.poe?.ports?.length && (
        <div className="power-strip" aria-label="PoE 端口灯">
          {audit.poe.ports.map((p) => (
            <span key={p.group + "." + p.port} data-state={p.state}>
              ⚡ {p.group}.{p.port} ·{" "}
              {(
                {
                  Delivering: "供电",
                  Searching: "寻找设备",
                  Fault: "故障",
                  Disabled: "关闭",
                } as Record<string, string>
              )[p.state] || p.state}
            </span>
          ))}
        </div>
      )}
      <small>供电灯按电源组和端口编号显示。物理接口编号以设备面板为准。</small>
    </section>
  );
}
export function ConfigDialog({
  vendor,
  online,
  close,
}: {
  vendor: string;
  online: boolean;
  close: () => void;
}) {
  const [backups, R] = useState<Awaited<ReturnType<typeof api.ConfigBackups>>>(
      [],
    ),
    [left, L] = useState(""),
    [right, S] = useState(""),
    [diff, D] = useState<Awaited<ReturnType<typeof api.CompareConfigs>>>(),
    [msg, M] = useState(""),
    [busy, B] = useState(false);
  async function refresh() {
    const rows = await api.ConfigBackups();
    R(rows || []);
    const recent = rows?.[0];
    S(recent?.id || "");
    L(
      rows?.find(
        (x) =>
          x.id !== recent?.id &&
          x.device === recent?.device &&
          x.vendor === recent?.vendor,
      )?.id || "",
    );
    D(undefined);
  }
  useEffect(() => {
    void refresh().catch((e) => M(String(e)));
  }, []);
  async function run(f: () => Promise<void>) {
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
  const later = backups.find((b) => b.id === right);
  const label = (b: (typeof backups)[number]) =>
    presentedText(b.device) + " · " + new Date(b.at).toLocaleString();
  return (
    <Dialog title="配置备份与对比" close={close}>
      <button
        disabled={!online || busy}
        onClick={() =>
          void run(async () => {
            const p = await api.SwitchBackup(vendor);
            if (p) {
              await refresh();
              M("已加密留档");
            }
          })
        }
      >
        备份当前运行配置
      </button>
      <button
        disabled={busy}
        onClick={() =>
          void run(async () => {
            if (await api.ImportSwitchBackup(vendor)) {
              await refresh();
              M("已导入加密备份");
            }
          })
        }
      >
        导入旧版 .dpapi 备份
      </button>
      <p>
        请选择同一台交换机的两份备份。导入的文件按所选厂商和配置里的主机名配对，同名设备请先核实来源。
      </p>
      <label>
        对比快照
        <select
          value={right}
          onChange={(e) => {
            S(e.target.value);
            L("");
            D(undefined);
          }}
        >
          <option value="">选择快照</option>
          {backups.map((b) => (
            <option key={b.id} value={b.id}>
              {label(b)}
            </option>
          ))}
        </select>
      </label>
      <label>
        基准快照
        <select
          value={left}
          onChange={(e) => {
            L(e.target.value);
            D(undefined);
          }}
        >
          <option value="">选择基准</option>
          {backups
            .filter(
              (b) =>
                b.id !== right &&
                b.device === later?.device &&
                b.vendor === later.vendor,
            )
            .map((b) => (
              <option value={b.id} key={b.id}>
                {label(b)}
              </option>
            ))}
        </select>
      </label>
      <button
        className="primary"
        disabled={!left || !right || busy}
        onClick={() =>
          void run(async () => D(await api.CompareConfigs(left, right)))
        }
      >
        对比两份配置
      </button>
      <p role="status">{msg}</p>
      {diff && (
        <>
          <p>
            新增 {diff.added} 行 · 删除 {diff.removed} 行
            {!diff.added && !diff.removed ? " · 两份配置一致" : ""}
          </p>
          <div className="config-diff">
            {diff.lines?.map((l, i) => (
              <div key={i} data-kind={l.kind}>
                <span>
                  {l.old || " "} {l.new || " "}
                </span>
                <code>
                  {l.kind === "add" ? "+ " : l.kind === "delete" ? "− " : "  "}
                  {presentedText(l.text)}
                </code>
              </div>
            ))}
          </div>
        </>
      )}
    </Dialog>
  );
}
