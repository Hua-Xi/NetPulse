import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import ScanMatrix from "./ScanMatrix";
import type { Snapshot } from "./ScanMatrix";
import Confirmation from "./Confirmation";
import { useEffect, useRef, useState } from "react";
import { native, request } from "./api";
import { Card, Field, Notice, useJob } from "./ui";
import FabricGraph from "./FabricGraph";
import { credentialScope, nodeRole } from "./fabricView";
import { flappingLabel } from "./field";
import type { Graph } from "./fabricView";
import "./fabric.css";

type Props = {
  focusIP?: string;
  mode: "audit" | "trace" | "topology" | "baseline";
  siteId?: string;
  masked: boolean;
  onJump: (page: "probe" | "console", target: string) => void;
};
type Base = { site: string; masked: boolean };
type Capture = {
  id: string;
  at: string;
  name: string;
  scope: string;
  count: number;
};
type Inventory = { hasScope?: boolean; scope?: string; saved: Capture[]; latest: Capture; graph: Graph };
type Peer = { target: string; version: string; community: string };
type Port = {
  index: string;
  name: string;
  up: boolean;
  speed: number;
  duplex: string;
  inMbps: number | null;
  outMbps: number | null;
  utilization: number | null;
  faults: { name: string; count: number; growth: number | null }[];
  flags: string[];
};
type Power = {
  group: string;
  port: string;
  state: string;
  class?: number;
  watts?: number;
  adminEnabled?: boolean;
};
type Audit = {
  target: string;
  system: {
    name: string;
    description: string;
    uptimeSeconds?: number;
    objectId: string;
  };
  ports: Port[];
  poe: {
    ports: Power[];
    budgets: { group: string; capacityW?: number; usedW?: number }[];
    note: string;
  };
  ddm: string;
  optics: { index: string; direction: string; dbm: number }[];
  temperature: { index: string; name: string; celsius: number }[];
  cpu: { index: string; percent: number }[];
  neighbors: {
    localPort: string;
    remotePort: string;
    name: string;
    managementIp: string;
  }[];
  alerts: string[];
};
type Trace = {
  hops: {
    switch: string;
    name: string;
    port: string;
    role: string;
    count: number;
    uplink: boolean;
  }[];
  conclusion: string;
  notes: string[];
};
type Matrix = { changes: Delta[]; before: Snapshot; after: Snapshot };
function localTime(raw: string) {
  const d = new Date(raw.replace(/(\.\d{3})\d+/, "$1"));
  const pad = (n: number) => ("0"+n).slice(-2);
  return isNaN(d.getTime()) ? raw : pad(d.getMonth()+1)+"/"+pad(d.getDate())+" "+pad(d.getHours())+":"+pad(d.getMinutes());
}
type Delta = { kind: string; before: string; after: string; ip?: string };
const blank = (): Peer => ({ target: "", version: "2c", community: "" });
function rpc<T>(site: string, action: string, data: object = {}) {
  return request<T>("fabric/" + action, { siteId: site, ...data });
}
function value(site: string, p: Peer, write = false) {
  const v =
    p.community ||
    native().readManagedSecret?.(
      "snmp",
      credentialScope(site, p.target, p.version, write),
    );
  if (!v)
    throw Error("请填写已获授权的" + (write ? "写" : "只读") + "团体名。");
  return v;
}
function keep(site: string, p: Peer, write = false) {
  if (
    !native().writeManagedSecret?.(
      "snmp",
      credentialScope(site, p.target, p.version, write),
      p.community,
    )
  )
    throw Error("无法更新 Android 加密凭据，请检查设备密钥库。");
}
function Editor({
  p,
  set,
  busy,
  masked,
}: {
  p: Peer;
  set: (p: Peer) => void;
  busy: boolean;
  masked: boolean;
}) {
  return (
    <>
      <Field label="交换机管理 IP">
        <input
          {...networkTextInput}
          type={masked ? "password" : "text"}
          autoComplete="off"
          disabled={busy}
          value={p.target}
          onChange={(e) =>
            set({ ...p, target: normalizeNetworkInput(e.target.value).trim(), community: "" })
          }
        />
      </Field>
      <Field label="SNMP 版本">
        <select
          value={p.version}
          disabled={busy}
          onChange={(e) =>
            set({ ...p, version: e.target.value, community: "" })
          }
        >
          <option value="2c">v2c</option>
          <option value="1">v1</option>
        </select>
      </Field>
      <Field label="只读团体名（问网管要的 SNMP 只读密码，默认一般填 public）">
        <input
          type="password"
          autoComplete="off"
          maxLength={128}
          disabled={busy}
          placeholder="已加密保存时可留空"
          value={p.community}
          onChange={(e) => set({ ...p, community: e.target.value })}
        />
      </Field>
    </>
  );
}
function AuditPage({ site, masked }: Base) {
  const [peer, setPeer] = useState(blank),
    [result, setResult] = useState<Audit | null>(null),
    [portId, selectPort] = useState(""),
    [save, setSave] = useState(true);
  const [write, setWrite] = useState(""),
    [notice, setNotice] = useState(""),
    [ticket, setTicket] = useState<{
      ticket: string;
      target: string;
      group: string;
      port: string;
    } | null>(null);
  const job = useJob(),
    cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (masked) {
      setWrite("");
      setTicket(null);
      setPeer((p) => ({ ...p, community: "" }));
    }
  }, [masked]);
  useEffect(() => {
    if (!ticket) return;
    cancel.current?.focus();
    function key(e: KeyboardEvent) {
      if (e.key === "Escape") setTicket(null);
    }
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [ticket]);
  function update(p: Peer) {
    if (p.version !== peer.version || p.target !== peer.target) {
      setTicket(null);
      setResult(null);
      setWrite("");
      setNotice("");
    }
    setPeer(p);
  }
  function read() {
    void job.run(async () => {
      setNotice("");
      setResult(null);
      setTicket(null);
      const community = value(site, peer);
      const r = await rpc<Audit>(site, "audit", { ...peer, community });
      setResult(r);
      selectPort(r.ports?.[0]?.index || "");
      if (save && peer.community) keep(site, peer);
      setPeer({ ...peer, community: "" });
    });
  }
  function preview(p: Power) {
    void job.run(async () => {
      setNotice("");
      setTicket(
        await rpc(site, "poe-preview", {
          target: peer.target,
          version: peer.version,
          group: p.group,
          port: p.port,
        }),
      );
    });
  }
  function cycle() {
    if (!ticket) return;
    const grant = ticket;
    void job.run(async () => {
      const w = { ...peer, community: write };
      const secret = value(site, w, true);
      setTicket(null);
      await rpc(site, "poe-cycle", {
        ...grant,
        version: peer.version,
        confirmed: true,
        community: secret,
      });
      setWrite("");
      setNotice("端口已重新启用供电并读回确认，请等待受电设备启动。");
      setResult(null);
      if (save && write) keep(site, w, true);
    });
  }
  const port = result?.ports?.find((p) => p.index === portId);
  return (
    <>
      <Card title="交换机端口体检">
        <p>输入已授权的私网管理 IP。可跨现场路由读取，交换机需开放 UDP 161。</p>
        <Editor p={peer} set={update} masked={masked} busy={job.busy} />
        <label className="check">
          <input
            type="checkbox"
            checked={save}
            onChange={(e) => setSave(e.target.checked)}
          />{" "}
          在本机加密保存成功使用的团体名
        </label>
        <div className="fabric-row">
          <button disabled={job.busy || !peer.target || masked} onClick={read}>
            {job.busy ? "正在处理…" : "读取交换机"}
          </button>
          <button
            disabled={job.busy || !peer.target || masked}
            onClick={() =>
              void job.run(async () => {
                const p = { ...peer, community: "" };
                keep(site, p);
                keep(site, p, true);
                setPeer(p);
                setWrite("");
                setNotice("已删除这台交换机保存的团体名。");
              })
            }
          >
            忘记凭据
          </button>
        </div>
        <Notice>
          {masked && job.error ? "操作未完成。" : job.error || notice}
        </Notice>
      </Card>
      {result && (
        <>
          <Card title="系统与端口">
            <AskAIButton moduleName="交换机与光口体检" summaryText={"端口 "+(result.ports?.length||0)+" 个 · 已通 "+(result.ports?.filter(p=>p.up).length||0)+" 个 · 运行 "+Math.floor((result.system.uptimeSeconds||0)/60)+" 分钟"}/>
            <p>
              {masked
                ? "设备信息已打码"
                : [
                    result.system.name || result.target,
                    result.system.description,
                    result.system.objectId,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
            </p>
            {result.system.uptimeSeconds != null && (
              <small>
                运行 {Math.floor(result.system.uptimeSeconds / 60)} 分钟
              </small>
            )}
            <div className="fabric-ports">
              {result.ports?.map((p, i) => (
                <button
                  key={p.index}
                  aria-pressed={p.index === portId}
                  className={p.up ? "up" : "down"}
                  onClick={() => selectPort(p.index)}
                >
                  {masked ? i + 1 : p.name || p.index}
                  <small>{p.up ? "Up" : "Down"}</small>
                </button>
              ))}
            </div>
            {port && (
              <div className="entry">
                <b>{masked ? "选中端口" : port.name || port.index}</b>
                <p>
                  {port.up ? "Up" : "Down"} ·{" "}
                  {port.speed ? port.speed + " Mbps" : "速率未知"} ·{" "}
                  {port.duplex || "双工未知"}
                </p>
                <p>
                  入 {port.inMbps ?? "—"} / 出 {port.outMbps ?? "—"} Mbps ·
                  利用率 {port.utilization ?? "—"}%
                </p>
                {port.faults?.map((f) => (
                  <small key={f.name}>
                    {f.name} {f.count}（增长 {f.growth ?? "未知"}）{" "}
                  </small>
                ))}
                {!masked && port.flags?.map((f) => <p key={f}>{f}</p>)}
              </div>
            )}
            {!masked &&
              result.alerts?.map((a, i) => <Notice key={i}>{a}</Notice>)}
          </Card>
          <Card title="光模块与环境">
            <p>{result.ddm || "设备未返回 DDM 光功率"}</p>
            {result.optics?.map((o, i) => (
              <p key={i}>
                {masked ? "光模块" : o.index} · {o.direction} {o.dbm} dBm
              </p>
            ))}
            {result.temperature?.length ? (
              result.temperature.map((s, i) => (
                <p key={i}>
                  {masked ? "温度" : s.name || s.index} · {s.celsius} °C
                </p>
              ))
            ) : (
              <small>设备未返回温度</small>
            )}
            {result.cpu?.map((s, i) => (
              <p key={i}>
                CPU {masked ? i + 1 : s.index} · {s.percent}%
              </p>
            ))}
          </Card>
          <Card title="PoE 端口">
            <p>{result.poe.note}</p>
            {result.poe.budgets?.map((b, i) => (
              <p key={i}>
                供电组 {masked ? i + 1 : b.group} · 已用 {b.usedW ?? "未知"} /
                预算 {b.capacityW ?? "未知"} W
              </p>
            ))}
            {result.poe.ports?.map((p, i) => (
              <div className="entry" key={i}>
                <b>{masked ? "端口 " + (i + 1) : p.group + " / " + p.port}</b>
                <p>
                  {p.state} ·{" "}
                  {p.watts == null ? "未返回实测功耗" : p.watts + " W"} · 等级{" "}
                  {p.class ?? "未知"}
                </p>
                {!masked &&
                  p.adminEnabled === true &&
                  /^\d+$/.test(p.group) &&
                  /^\d+$/.test(p.port) && (
                    <button disabled={job.busy} onClick={() => preview(p)}>
                      重启此口供电
                    </button>
                  )}
              </div>
            ))}
          </Card>
          <Card title="LLDP 邻居">
            {result.neighbors?.length ? (
              result.neighbors.map((n, i) => (
                <div className="entry" key={i}>
                  {masked
                    ? "邻居 " + (i + 1)
                    : [
                        n.localPort,
                        "→",
                        n.name || n.managementIp || "邻居",
                        n.remotePort,
                      ]
                        .filter(Boolean)
                        .join(" ")}
                </div>
              ))
            ) : (
              <p>未读到邻居通告。</p>
            )}
          </Card>
        </>
      )}
      {ticket && !masked && (
        <div className="fabric-shade">
          <section
            className="fabric-dialog"
            role="alertdialog"
            aria-modal="true"
            aria-label="确认断电并恢复"
          >
            <h3>确认重启单口供电？</h3>
            <p>
              {ticket.target} · 供电组 {ticket.group} / 端口 {ticket.port}
            </p>
            <p>该口设备将短时断电。请保持手机连网，等待复电确认。</p>
            <Field label="写团体名">
              <input
                type="password"
                autoComplete="off"
                maxLength={128}
                value={write}
                placeholder="已加密保存时可留空"
                onChange={(e) => setWrite(e.target.value)}
              />
            </Field>
            <div className="fabric-row">
              <button
                ref={cancel}
                onClick={() => {
                  setTicket(null);
                  setWrite("");
                }}
              >
                取消
              </button>
              <button disabled={job.busy} onClick={cycle}>
                确认断电并恢复
              </button>
            </div>
            <Notice>{job.error}</Notice>
          </section>
        </div>
      )}
    </>
  );
}
function TracePage({ site, masked }: Base) {
  const [target, setTarget] = useState(""),
    [peers, setPeers] = useState<Peer[]>([blank()]),
    [r, setResult] = useState<Trace | null>(null);
  const job = useJob();
  useEffect(() => {
    if (masked) setPeers((old) => old.map((p) => ({ ...p, community: "" })));
  }, [masked]);
  return (
    <Card title="MAC / IP 端口追溯">
      <p>
        只查询下方指定的私网交换机。跨网段终端请提供已知
        MAC，或先在现场资产中记录它。
      </p>
      <Field label="要定位的终端 MAC 或 IP">
        <input
          {...networkTextInput}
          type={masked ? "password" : "text"}
          disabled={job.busy}
          value={target}
          onChange={(e) => {
            setTarget(normalizeNetworkInput(e.target.value));
            setResult(null);
          }}
        />
      </Field>
      {peers.map((p, i) => (
        <div className="entry" key={i}>
          <b>授权交换机 {i + 1}</b>
          <Editor
            p={p}
            busy={job.busy}
            masked={masked}
            set={(v) => {
              setResult(null);
              setPeers(peers.map((x, j) => (i === j ? v : x)));
            }}
          />
          {peers.length > 1 && (
            <button
              disabled={job.busy}
              onClick={() => {
                setPeers(peers.filter((_, j) => i !== j));
                setResult(null);
              }}
            >
              移除此台
            </button>
          )}
        </div>
      ))}
      <div className="fabric-row">
        <button
          disabled={job.busy || peers.length >= 12}
          onClick={() => setPeers([...peers, blank()])}
        >
          添加授权交换机
        </button>
        <button
          disabled={
            job.busy || masked || !target || peers.some((p) => !p.target)
          }
          onClick={() =>
            void job.run(async () => {
              setResult(null);
              const selected = peers.map((p) => ({
                ...p,
                community: value(site, p),
              }));
              const r = await rpc<Trace>(site, "trace", {
                target,
                peers: selected,
              });
              setResult(r);
              setPeers(peers.map((p) => ({ ...p, community: "" })));
            })
          }
        >
          {job.busy ? "正在核对转发表…" : "查找终端端口"}
        </button>
      </div>
      {r && (
        <>
          <p>{masked ? "有 " + r.hops.length + " 个匹配端口" : r.conclusion}</p>
          {r.hops.map((h, i) => (
            <div className="entry" key={i}>
              {masked
                ? "节点 " + (i + 1)
                : [h.name || h.switch, h.port, h.role].join(" · ")}
              <small>
                {" "}
                · {h.count} 个 MAC{h.uplink ? " · 上联" : ""}
              </small>
            </div>
          ))}
          {!masked && r.notes.map((n, i) => <small key={i}>{n}</small>)}
        </>
      )}
      <Notice>
        {job.error && (masked ? "追溯失败，请核对所选设备。" : job.error)}
      </Notice>
    </Card>
  );
}
function Records({
  mode,
  site,
  masked,
  onJump,
  focusIP,
}: { focusIP?: string; mode: "baseline" | "topology"; onJump: Props["onJump"] } & Base) {
  const [data, setData] = useState<Inventory | null>(null),
    [before, setBefore] = useState(""),
    [after, setAfter] = useState(""),
    [difference, setDiff] = useState<Matrix | null>(null),
    [showHistory, setShowHistory] = useState(false),
    [pending, setPending] = useState<"clear" | "delete" | null>(null),
    [note, setNote] = useState("");
  const job = useJob(),
    active = useRef(true);
  async function refresh(history = showHistory) {
    const d = await rpc<Inventory>(site, "state", { history });
    if (!active.current) return;
    setData(d);
    setBefore((a) => d.saved.some(s => s.id === a) ? a : d.saved[d.saved.length - 2]?.id || "");
    setAfter((a) => d.saved.some(s => s.id === a) ? a : d.saved[d.saved.length - 1]?.id || "");
  }
  useEffect(() => {
    active.current = true;
    void job.run(refresh);
    return () => {
      active.current = false;
    };
  }, []);
  const list = data?.saved || [];
  const diff = difference?.changes;
  return (
    <Card title={mode === "topology" ? "现场网络拓扑" : "现场基线快照"}>
      <div className="fabric-row">
        <button disabled={job.busy} onClick={() => void job.run(refresh)}>
          刷新现场
        </button>
        {mode === "topology" && (
          <button
            disabled={!data || job.busy}
            onClick={() =>
              void job.run(async () => {
                await rpc(site, "save-graph");
                setNote("拓扑已保存到当前现场，可随交接包导出。");
              })
            }
          >
            保存拓扑
          </button>
        )}
      </div>
      {mode === "topology" && (
        <div className="fabric-row">
          <label className="check">
            <input type="checkbox" checked={showHistory} disabled={job.busy} onChange={e => {
              const history = e.target.checked;
              void job.run(async () => { await refresh(history); setShowHistory(history); });
            }} />
            全部历史现场
          </label>
          {!showHistory && <button disabled={job.busy || !data?.hasScope} onClick={() => setPending("clear")}>
            清空当前拓扑
          </button>}
        </div>
      )}
      {data && mode === "topology" && (
        <>
          <AskAIButton moduleName="现场网络拓扑" summaryText={Object.keys(data.graph.nodes).length ? "当前可见 "+Object.keys(data.graph.nodes).length+" 个拓扑节点" : ""}/>
          {Object.keys(data.graph.nodes).some(key => !["本机","网关"].includes(nodeRole(data.graph.nodes[key])))
            ? <FabricGraph graph={data.graph} masked={masked} onJump={onJump} focusIP={focusIP}/>
            : <>
                <Notice>当前现场暂无设备记录。可到「设备扫描」扫网段，再回来刷新拓扑。</Notice>
                {!!Object.keys(data.graph.nodes).length && <details><summary>查看本机与网关</summary>
                  <FabricGraph graph={data.graph} masked={masked} onJump={onJump} focusIP={focusIP}/>
                </details>}
              </>}
        </>
      )}
      {data && mode === "baseline" && (
        <>
          {diff && <AskAIButton moduleName="时光机扫描对比" summaryText={["观察到 "+diff.length+" 项变化",...diff.slice(0,10).map(d=>d.kind)].join("\n")} />}
          <p>{list.length ? "扫描和发现的结果会自动保存。最近 " + list.length + " 条快照。" : "扫描或发现设备后自动保存快照。"}</p>
          {(["before", "after"] as const).map((k, i) => (
            <Field key={k} label={i ? "后一次快照" : "前一次快照"}>
              <select className="snapshot-choice"
                value={i ? after : before}
                onChange={(e) => {
                  (i ? setAfter : setBefore)(e.target.value);
                  setDiff(null);
                }}
              >
                <option value="">选择快照</option>
                {list.map((s, j) => (
                  <option key={s.id} value={s.id}>
                    {localTime(s.at)} · {masked ? "快照 " + (j + 1) : s.scope + "（" + (s.name === "设备发现" ? "发现" : s.name) + "）"}
                  </option>
                ))}
              </select>
            </Field>
          ))}
          <button
            disabled={job.busy || !before || !after || before === after}
            onClick={() =>
              void job.run(async () =>
                setDiff(await rpc<Matrix>(site, "compare", { before, after, matrix:true })),
              )
            }
          >
            比较两份快照
          </button>
          <button disabled={job.busy || !after} onClick={() => setPending("delete")}>删除后一次快照</button>
          {difference && <ScanMatrix {...difference} masked={masked}/>}
          {diff && (
            <>
              <p>
                {diff.length
                  ? diff.length + " 项变化"
                  : "这两次观测未发现差异。"}
              </p>
              {diff.map((d, i) => (
                <div className="entry" key={i}>
                  <b className={d.kind === flappingLabel ? "pill pill-warn" : undefined}>{d.kind}</b>
                  {!masked && (
                    <p>
                      {d.before || "未记录"} → {d.after || "未记录"}
                    </p>
                  )}
                  {d.kind === flappingLabel && !masked && d.ip && (
                    <button onClick={() => onJump("probe", d.ip!)}>复测此地址</button>
                  )}
                </div>
              ))}
            </>
          )}
        </>
      )}
      {pending && <Confirmation
        title={pending === "clear" ? "清空当前拓扑" : "删除所选快照"}
        cancel={() => setPending(null)}
        submit={() => {
          const action = pending;
          setPending(null);
          void job.run(async () => {
            if (action === "clear") {
              await rpc(site, "clear-graph", { scope: data?.scope });
              setNote("当前拓扑已清空，重新扫描即可填入新观测。");
            } else {
              await rpc(site, "delete-capture", { sampleId: after });
              setDiff(null);
              setBefore("");
              setAfter("");
              setNote("已删除所选快照。");
            }
            await refresh();
          });
        }}>
        <p>{pending === "clear" ? "清空当前网段的显示。历史快照仍可在变动时光机查看。" : "删除「后一次快照」当前所选记录。"}</p>
      </Confirmation>}
      <Notice>
        {job.error ? (masked ? "操作未完成。" : job.error) : note}
      </Notice>
    </Card>
  );
}
export default function Fabric({ mode, siteId, masked, onJump, focusIP }: Props) {
  if (!siteId) return <Notice>正在读取当前现场。</Notice>;
  const props = { site: siteId, masked };
  const key = siteId + "/" + mode;
  if (mode === "audit") return <AuditPage key={key} {...props} />;
  if (mode === "trace") return <TracePage key={key} {...props} />;
  return <Records key={key} {...props} mode={mode} onJump={onJump} focusIP={focusIP} />;
}
