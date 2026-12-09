import { SaveOffice } from "../wailsjs/go/main/App";
import { APIPANotice } from "./APIPANotice";
import { EngineeringProfiles } from "./EngineeringProfiles";
import { NetcardRescue } from "./NetcardRescue";
import { HealPanel } from "./HealPanel";
import { RemoteGuard } from "./RemoteGuard";
import { WiFiStatus } from "./QuickHealth";
import { Icon } from "./Icon";
import { errorText } from "./format";
import { RestartAsAdmin } from "../wailsjs/go/main/App";
import { Dialog } from "./Dialog";
import { useEffect, useRef, useState } from "react";
import { advancedAPI } from "./Advanced";

type Inventory = Awaited<
  ReturnType<NonNullable<typeof advancedAPI>["NetcardInventory"]>
>;
type Profile = Awaited<
  ReturnType<NonNullable<typeof advancedAPI>["NetcardProfiles"]>
>[number];
type Backup = Awaited<
  ReturnType<NonNullable<typeof advancedAPI>["NetcardBackups"]>
>[number];
type Change = Parameters<NonNullable<typeof advancedAPI>["NetcardChange"]>[0];
const configured = (p: Profile) =>
  p.addresses.map((a) => a.ip + "/" + a.prefix).join("\n");
const defaultProfile: Profile = {
  name: "",
  dhcp: false,
  addresses: [],
  gateway: "",
};
function decode(text: string): Profile["addresses"] {
  return text
    .trim()
    .split(/[\s,]+/)
    .filter(Boolean)
    .map((s, i) => {
      const [ip, prefix, ...other] = s.split("/");
      if (!ip || !prefix || other.length || !/^\d+$/.test(prefix))
        throw new Error("每行请输入 IPv4 地址和前缀长度，如 192.168.1.20/24");
      return { ip, prefix: Number(prefix), skip: i > 0 };
    });
}
function Panel({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section className="panel alpha-panel">
      <h2 className="panel-title">{title}</h2>
      {children}
    </section>
  );
}
export function NetcardPage({
  masked=false,
  prefill,
  consume,
  openTree, preferredAdapterID, onAdapterPicked,
}: { openTree?:(index:number)=>void; preferredAdapterID?:string; onAdapterPicked?:(id:string)=>void; masked?:boolean; prefill?: import("./FieldPages").Prefill; consume?: () => void } = {}) {
  const api = advancedAPI;
  const [inv, setInv] = useState<Inventory>();
  const [inventoryError, setInventoryError] = useState("");
  const readNumber = useRef(0);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [backups, setBackups] = useState<Backup[]>([]);
  const [index, setIndex] = useState<number>();
  const selectedID = useRef(preferredAdapterID || "");
  function chooseIndex(next: number) {
    selectedID.current = inv?.adapters.find(a => a.index === next)?.id || "";
    setIndex(next);
  }
  const [family, setFamily] = useState("IPv4");
  const [metric, setMetric] = useState(25);
  const [automatic, setAutomatic] = useState(false);
  const [draft, setDraft] = useState<Profile>(defaultProfile);
  const [addresses, setAddresses] = useState("");
  const [alias, setAlias] = useState("");
  const [target, setTarget] = useState("");
  const [prefix, setPrefix] = useState(24);
  useEffect(() => {
    if (!prefill || !inv) return;
    setTarget(prefill.ip);
    setPrefix(prefill.prefix);
    chooseIndex(prefill.index);
    setNotice(
      "已从发现结果填入目标，请核对网卡与前缀。未公布掩码时须手动填写，临时配置支持 /24–/30。",
    );
    consume?.();
  }, [prefill, inv, consume]);
  const [backup, setBackup] = useState("");
  const [routeFilter, setRouteFilter] = useState("");
  const [routePage, setRoutePage] = useState(0);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState<{ change: Change; label: string }>();
  const [remoteGuard, setRemoteGuard] = useState(false),
    [revision, setRevision] = useState(0);
  const [review, setReview] = useState(false);
  const [sentinel, setSentinel] =
    useState<Awaited<ReturnType<NonNullable<typeof api>["SentinelStatus"]>>>();
  const nic = inv?.adapters?.find((a) => a.index === index);
  useEffect(() => { if (nic?.id) onAdapterPicked?.(nic.id); }, [nic?.id,onAdapterPicked]);
  const scopedBackups = backups.filter((b) => b.adapter.id === nic?.id);
  const writable = !!nic?.id && !!inv?.admin && !busy;
  async function refresh() {
    if (!api) return;
    const read = ++readNumber.current;
    let inventory: Inventory;
    try {
      inventory = await api.NetcardInventory();
    } catch (e) {
      if (read !== readNumber.current) return;
      setInventoryError(errorText(e));
      setInv(undefined);
      setIndex(undefined);
      setConfirm(undefined);
      throw e;
    }
    if (read !== readNumber.current) return;
    setInventoryError("");
    setInv(inventory);
    const chosen = selectedID.current
      ? inventory.adapters?.find(a => a.id === selectedID.current)
      : inventory.adapters?.find(a => a.wired) || inventory.adapters?.[0];
    if (chosen) selectedID.current = chosen.id;
    setIndex(chosen?.index);
    const results = await Promise.allSettled([
      api.NetcardProfiles(),
      api.NetcardBackups(),
    ]);
    if (read !== readNumber.current) return;
    setProfiles(results[0].status === "fulfilled" ? results[0].value || [] : []);
    setBackups(results[1].status === "fulfilled" ? results[1].value || [] : []);
    if (results.some((v) => v.status === "rejected"))
      setError("本地方案或备份存储不可用。网卡信息仍可查看。");
  }
  async function act(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await fn();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    if (api) void act(refresh);
  }, [api]);
  useEffect(() => {
    const m = nic?.metrics?.find((v) => v.family === family);
    if (m) {
      setMetric(m.value);
      setAutomatic(m.automatic);
    }
  }, [nic, family]);
  useEffect(() => {
    if (!api) return;
    let live = true,
      timer: number;
    const tick = async () => {
      try {
        const v = await api.SentinelStatus();
        if (live) setSentinel(v);
      } catch {}
      if (live) timer = window.setTimeout(tick, 1500);
    };
    void tick();
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [api]);
  function stage(label: string, props: Omit<Change, "index" | "id">) {
    if (!nic || !writable) return;
    setReview(false);
    setConfirm({ label, change: { ...props, index: nic.index, id: nic.id } });
  }
  function makeProfile() {
    return {
      ...draft,
      addresses: draft.dhcp ? [] : decode(addresses),
      gateway: draft.dhcp ? "" : draft.gateway.trim(),
    };
  }
  const routes = (inv?.routes || []).filter((r) =>
    [
      r.destination,
      r.nextHop,
      inv?.adapters.find((a) => a.index === r.index)?.name || String(r.index),
    ].some((s) => s.toLowerCase().includes(routeFilter.toLowerCase())),
  );
  if (!api)
    return (
      <Panel title="网卡管家">
        <p>连接 Windows 桌面后端后可用。</p>
      </Panel>
    );
  if (!inv) return (
    <div className="alpha-stack">
      <RemoteGuard revision={revision} refresh={refresh} />
      <Panel title="网口物理链路">
        {inventoryError ? <p role="alert">读取网卡失败：{inventoryError}</p> : <p role="status">正在读取网卡和权限…</p>}
        <button disabled={busy} onClick={() => void act(refresh)}>刷新网卡和路由</button>
      </Panel>
    </div>
  );
  return (
    <div className="alpha-stack">
      <RemoteGuard revision={revision} refresh={refresh} />
      {openTree && <APIPANotice api={api} adapter={nic} admin={!!inv?.admin && !busy} openTree={openTree} refresh={refresh}/>}
      <EngineeringProfiles api={api} adapters={inv?.adapters || []} selected={nic} onSelect={next => {chooseIndex(next); setBackup("");}}
        admin={!!inv?.admin} busy={busy} run={act} refresh={refresh}/>
      <HealPanel index={nic?.index || 0}/>
      <WiFiStatus masked={masked} />
      <Panel title="网口物理链路">
        <div className="alpha-controls">
          <button
            disabled={!nic || busy}
            onClick={() =>
              void act(async () => {
                await SaveOffice(nic!.index, nic!.id);
                setNotice("已保存 " + nic!.name + " 的办公网快照");
              })
            }
          >
            保存为办公网
          </button>
          <button
            disabled={!nic || busy}
            onClick={() => {
              if (!inv?.admin) {
                void act(() => RestartAsAdmin());
                return;
              }
              stage("一键恢复办公网（15 秒内须确认）", { mode: "office" });
            }}
          >
            一键恢复办公网
          </button>
        </div>
        <div className="alpha-controls">
          <button disabled={busy} onClick={() => void act(refresh)}>
            {busy ? "正在处理…" : "刷新网卡和路由"}
          </button>
          <span className={inv?.admin ? "text-green" : "text-amber"}>
            {inv
              ? inv.admin
                ? "管理员权限 · 可修改"
                : "普通权限 · 如需修改，请以管理员身份重新启动"
              : "正在读取权限"}
          </span>
          {inv && !inv.admin && (
            <button
              disabled={busy}
              onClick={() => void act(() => RestartAsAdmin())}
            >
              <Icon name="shield" size={16} />
              以管理员身份重启并返回网卡管家
            </button>
          )}
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>网卡</th>
                <th>状态</th>
                <th>协商速率 / 双工</th>
                <th>本机 IPv4</th>
                <th>接口 Metric</th>
              </tr>
            </thead>
            <tbody>
              {(inv?.adapters || []).map((a) => {
                const warn =
                  a.wired &&
                  a.status === "Up" &&
                  (a.duplex === "Half" ||
                    (a.speedMbps > 0 && a.speedMbps <= 100));
                return (
                  <tr key={a.index} className={warn ? "alpha-warn-row" : ""}>
                    <td>
                      <button
                        disabled={busy}
                        className={a.index === index ? "alpha-selected" : ""}
                        onClick={() => {
                          chooseIndex(a.index);
                          setBackup("");
                        }}
                      >
                        {a.name}
                      </button>
                      {a.wired && " · 有线"}
                    </td>
                    <td>{a.status === "Up" ? "已连接" : a.status}</td>
                    <td>
                      {a.speedMbps > 0
                        ? Math.round(a.speedMbps) + " Mbps"
                        : "未知"}{" "}
                      ·{" "}
                      {a.duplex === "Full"
                        ? "全双工"
                        : a.duplex === "Half"
                          ? "半双工"
                          : "双工未知"}
                      {warn && (
                        <small className="alpha-block">
                          检查网线、水晶头或光口协商
                        </small>
                      )}
                    </td>
                    <td>
                      {(a.liveAddresses || []).join("、") || "—"}{" "}
                      {a.dhcp && " · DHCP"}
                    </td>
                    <td>
                      {(a.metrics || [])
                        .map(
                          (m) =>
                            m.family +
                            " " +
                            m.value +
                            (m.automatic ? "（自动）" : ""),
                        )
                        .join(" / ")}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </Panel>
      {error && (
        <div className="banner warning" role="alert">
          {error}
        </div>
      )}
      {notice && (
        <div className="banner success" role="status">
          {notice}
        </div>
      )}
      <NetcardRescue key={nic?.id || "no-adapter"} api={api} adapter={nic}
        admin={!!inv?.admin} busy={busy} run={act} refresh={refresh} />
      <Panel title={"方案与变更" + (nic ? " · " + nic.name : "")}>
        <div className="alpha-controls">
          <label>
            网卡{" "}
            <select
              disabled={busy}
              value={index ?? ""}
              onChange={(e) => {
                chooseIndex(+e.target.value);
                setBackup("");
              }}
            >
              {(inv?.adapters || []).map((a) => (
                <option key={a.index} value={a.index}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            已保存方案{" "}
            <select
              value=""
              onChange={(e) => {
                const p = profiles.find((v) => v.name === e.target.value);
                if (p) {
                  setDraft(p);
                  setAddresses(configured(p));
                }
              }}
            >
              <option value="">选择方案</option>
              {profiles.map((p) => (
                <option key={p.name}>{p.name}</option>
              ))}
            </select>
          </label>
          <label>
            方案名{" "}
            <input
              value={draft.name}
              onChange={(e) => setDraft({ ...draft, name: e.target.value })}
            />
          </label>
          <label className="alpha-toggle">
            <input
              type="checkbox"
              checked={draft.dhcp}
              onChange={(e) => setDraft({ ...draft, dhcp: e.target.checked })}
            />
            办公 DHCP
          </label>
        </div>
        <label className="alpha-toggle">
          <input
            type="checkbox"
            checked={remoteGuard}
            onChange={(e) => setRemoteGuard(e.target.checked)}
          />
          远程防失联模式：15 秒内未点击“确认网络正常”则自动还原上一份备份
        </label>
        {!draft.dhcp && (
          <div className="alpha-grid">
            <label>
              静态 IPv4 地址和前缀长度（每行一个，如 192.168.1.20/24）
              <textarea
                rows={3}
                value={addresses}
                onChange={(e) => setAddresses(e.target.value)}
                placeholder="192.168.10.20/24"
              />
            </label>
            <label>
              默认网关（可空）
              <input
                value={draft.gateway}
                onChange={(e) =>
                  setDraft({ ...draft, gateway: e.target.value })
                }
              />
            </label>
          </div>
        )}
        <div className="alpha-controls">
          <button
            disabled={busy || !draft.name.trim()}
            onClick={() =>
              void act(async () => {
                await api.NetcardSaveProfile(makeProfile());
                setProfiles(await api.NetcardProfiles());
                setNotice("方案已保存");
              })
            }
          >
            保存方案
          </button>
          <button
            className="alpha-primary"
            disabled={!writable}
            onClick={() => {
              try {
                stage("切换 IPv4 方案", {
                  mode: "profile",
                  profile: makeProfile(),
                });
              } catch (e) {
                setError(String(e));
              }
            }}
          >
            应用方案
          </button>
        </div>
        <div className="alpha-controls alpha-rule">
          <label>
            辅助地址{" "}
            <input
              value={alias}
              onChange={(e) => setAlias(e.target.value)}
              placeholder="192.168.10.21/24，可填写多个"
            />
          </label>
          <button
            disabled={!writable || nic?.dhcp || !alias.trim()}
            onClick={() => {
              try {
                stage("叠加辅助 IPv4 地址", {
                  mode: "alias",
                  profile: {
                    ...defaultProfile,
                    addresses: decode(alias).map((a) => ({ ...a, skip: true })),
                  },
                });
              } catch (e) {
                setError(String(e));
              }
            }}
          >
            叠加多个 IP
          </button>
          <label>
            目标 IPv4{" "}
            <input
              value={target}
              onChange={(e) => setTarget(e.target.value)}
              placeholder="192.168.10.10"
            />
          </label>
          <label>
            前缀{" "}
            <input
              type="number"
              min={24}
              max={30}
              value={prefix || ""}
              placeholder="核对设备掩码"
              onChange={(e) => setPrefix(+e.target.value)}
            />
          </label>
          <button
            disabled={!writable || !target.trim() || prefix < 24 || prefix > 30}
            onClick={() =>
              stage("探测并配置同网段临时地址", {
                mode: "temporary",
                target,
                prefix,
              })
            }
          >
            配置临时同网段 IP
          </button>
        </div>
        <p className="subtle">
          此方案的辅助地址与临时地址适用于静态 IPv4 网卡。DHCP 网卡可在上方急救台挂载临时辅助 IP。方案变更仅作用于 Windows
          当前活动配置，保存的方案可随时再次应用。
        </p>
        <div className="alpha-controls alpha-rule">
          <label>
            地址族{" "}
            <select value={family} onChange={(e) => setFamily(e.target.value)}>
              <option>IPv4</option>
              <option>IPv6</option>
            </select>
          </label>
          <label className="alpha-toggle">
            <input
              type="checkbox"
              checked={automatic}
              onChange={(e) => setAutomatic(e.target.checked)}
            />
            自动 Metric
          </label>
          <label>
            接口 Metric{" "}
            <input
              type="number"
              min={1}
              max={9999}
              value={metric}
              disabled={automatic}
              onChange={(e) => setMetric(+e.target.value)}
            />
          </label>
          <button
            disabled={!writable}
            onClick={() =>
              stage("调整 " + family + " 接口 Metric", {
                mode: "metric",
                metric: { family, value: metric, automatic },
              })
            }
          >
            应用 Metric
          </button>
        </div>
        <div className="alpha-controls alpha-rule">
          <label>
            原配置{" "}
            <select
              value={backup || scopedBackups[0]?.id || ""}
              onChange={(e) => setBackup(e.target.value)}
            >
              {scopedBackups.length ? (
                scopedBackups.map((b) => (
                  <option value={b.id} key={b.id}>
                    {new Date(b.time).toLocaleString()} · {b.mode}
                  </option>
                ))
              ) : (
                <option value="">暂无此网卡备份</option>
              )}
            </select>
          </label>
          <button
            className="alpha-restore"
            disabled={!writable || !scopedBackups.length}
            onClick={() =>
              stage("一键还原所选原网卡配置", {
                mode: "restore",
                backup: backup || scopedBackups[0]?.id,
              })
            }
          >
            一键还原原网卡配置
          </button>
        </div>
      </Panel>
      <Panel title="Windows 路由表">
        <div className="alpha-controls">
          <input
            value={routeFilter}
            onChange={(e) => {
              setRouteFilter(e.target.value);
              setRoutePage(0);
            }}
            placeholder="筛选前缀、下一跳或网卡"
            aria-label="筛选路由"
          />
          <button
            disabled={routePage === 0}
            onClick={() => setRoutePage((p) => p - 1)}
          >
            上一页
          </button>
          <span className="subtle">
            第 {routePage + 1} 页 · 共 {routes.length} 条
          </span>
          <button
            disabled={(routePage + 1) * 30 >= routes.length}
            onClick={() => setRoutePage((p) => p + 1)}
          >
            下一页
          </button>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>目的前缀</th>
                <th>下一跳</th>
                <th>接口</th>
                <th>路由 Metric</th>
                <th>接口 Metric</th>
                <th>合计</th>
                <th>来源</th>
              </tr>
            </thead>
            <tbody>
              {routes.slice(routePage * 30, routePage * 30 + 30).map((r, i) => (
                <tr key={i}>
                  <td>{r.destination}</td>
                  <td>{r.nextHop}</td>
                  <td>
                    {inv?.adapters.find((a) => a.index === r.index)?.name ||
                      r.index}
                  </td>
                  <td>{r.metric}</td>
                  <td>{r.interfaceMetric}</td>
                  <td>{r.metric + r.interfaceMetric}</td>
                  <td>{r.protocol}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Panel>
      <Panel title="插线体检记录">
        <p className="subtle">
          {sentinel?.running
            ? "正在监听有线网口。插线后在该网卡自动体检并执行三轮设备发现。"
            : "可从顶部开启哨兵。"}
        </p>
        <ul className="alpha-events">
          {[...(sentinel?.results || [])].reverse().map((r, i) => (
            <li key={i} className={"alpha-level-" + r.level}>
              {new Date(r.time).toLocaleTimeString()} · {r.name || "网卡"} ·{" "}
              {r.message}
            </li>
          ))}
        </ul>
      </Panel>
      {confirm && (
        <Dialog title={confirm.label} close={() => setConfirm(undefined)}>
          <p>
            当前网卡 <strong>{nic?.name}</strong>
            。更改可能中断此接口上的连接。系统会先保存原配置，失败后尝试回滚。
          </p>
          {confirm.change.profile?.addresses.length ? (
            <p>{configured(confirm.change.profile).replaceAll("\n", "、")}</p>
          ) : null}
          {confirm.change.mode === "profile" && remoteGuard && (
            <p>
              变更成功后开始 15
              秒倒计时。远程连接仍可用时，请点击「确认网络正常」保留配置。
            </p>
          )}
          {confirm.change.metric && (
            <p>
              {confirm.change.metric.automatic
                ? "恢复自动 Metric"
                : "新 Metric " + confirm.change.metric.value}
            </p>
          )}
          {confirm.change.target && (
            <p>
              将为 {confirm.change.target}/{confirm.change.prefix}{" "}
              探测候选地址。静默设备仍可能占用该地址。
            </p>
          )}
          <label className="alpha-toggle">
            <input
              type="checkbox"
              checked={review}
              onChange={(e) => setReview(e.target.checked)}
            />
            我已确认网卡和配置，允许应用变更
          </label>
          <div className="alpha-controls">
            <button onClick={() => setConfirm(undefined)} autoFocus>
              取消
            </button>
            <button
              className="alpha-primary"
              disabled={!review || busy}
              onClick={() => {
                const change = {
                  ...confirm.change,
                  remoteGuard: remoteGuard && confirm.change.mode === "profile",
                };
                setConfirm(undefined);
                void act(async () => {
                  const b = await api.NetcardChange(change, true);
                  setRevision((v) => v + 1);
                  setBackup(b.id);
                  setNotice("已应用变更并保存备份 " + b.id);
                  await refresh();
                });
              }}
            >
              确认并修改
            </button>
          </div>
        </Dialog>
      )}
    </div>
  );
}

export function SentinelToggle() {
  const api = advancedAPI;
  const [enabled, setEnabled] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!api) return;
    let live = true;
    void api
      .SentinelStatus()
      .then((s) => {
        if (live) setEnabled(s.running);
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [api]);
  return (
    <div className="alpha-sentinel">
      <label className="alpha-toggle">
        <input
          type="checkbox"
          role="switch"
          checked={enabled}
          disabled={!api || busy}
          onChange={async (e) => {
            const state = e.target.checked;
            if (!api) return;
            setBusy(true);
            setError("");
            setEnabled(state);
            try {
              await api.SetSentinel(state);
            } catch (err) {
              setEnabled(!state);
              setError(String(err));
            } finally {
              setBusy(false);
            }
          }}
        />
        插线自动体检哨兵
      </label>
      {error && (
        <span role="alert" className="text-amber">
          {error}
        </span>
      )}
    </div>
  );
}
