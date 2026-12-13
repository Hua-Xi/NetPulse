import { errorText } from "./format";
import { presentedText } from "./sharePrivacy";
import { normalizeCIDRInput, normalizeNetworkInput, networkTextInput } from "./networkInput";
import { AskAIButton } from "./aiHandoff";
import { DeviceIdentity } from "./DeviceIdentity";
import { readDrawing, useDrawingImage, FloorView } from "./CadFloor";
import type { Drawing } from "./cad";
import { GraphCanvas, PhotoPin, roleOf, exportFloor } from "./CanvasTools";
import { usePageEvidence } from "./evidence";
import { Overview } from "./WorkspaceNav";
import { Icon } from "./Icon";
import { useDecision } from "./Dialog";
import { useCallback, useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { topology } from "../wailsjs/go/models";
import "./release.css";
type Async<T extends (...args: never[]) => unknown> = Awaited<ReturnType<T>>;
const when = (v: string) => new Date(v).toLocaleString("zh-CN");
function useAction() {
  const [busy, setBusy] = useState(false),
    [message, say] = useState("");
  const run = useCallback(async (fn: () => Promise<void>) => {
    setBusy(true);
    say("");
    try {
      await fn();
    } catch (e) {
      say(errorText(e));
    } finally {
      setBusy(false);
    }
  }, []);
  return { busy, message, run, say };
}
function Status({ text }: { text: string }) {
  return (
    <p role="status" className="rel-status">
      {text}
    </p>
  );
}
export function MatrixPage({ analyze }: { analyze: () => void }) {
  const [history, setHistory] = useState<Async<typeof api.RecentScans>>([]),
    [more, canLoad] = useState(false),
    [ids, select] = useState<string[]>([]),
    [matrix, setMatrix] = useState<Async<typeof api.Attendance>>(),
    [filter, filterBy] = useState(""),
    [page, paginate] = useState(0);
  const { busy, message, run, say } = useAction();
  const fetchPage = async (append: boolean) => {
    const data = (await api.ScanHistoryPage(append ? history.length : 0)) || [];
    setHistory(
      append
        ? [...new Map([...history, ...data].map((h) => [h.id, h])).values()]
        : data,
    );
    canLoad(data.length === 50);
  };
  const refresh = () => run(() => fetchPage(false));
  useEffect(() => {
    void refresh();
  }, []);
  const cards = [
    ["新增", "多了谁"],
    ["消失", "少了谁"],
    ["部分缺席", "忽隐忽现"],
    ["变更", "变了啥"],
  ];
  const rows = (matrix?.rows || []).filter(
    (r) => !filter || r.tags?.includes(filter),
  );
  function change(id: string) {
    select(ids.includes(id) ? ids.filter((i) => i !== id) : [...ids, id]);
    setMatrix(undefined);
    filterBy("");
    paginate(0);
  }
  return (
    <section className="panel rel">
      <Overview
        title={matrix ? "快照对比完成" : "选择快照开始对比"}
        detail={
          matrix
            ? matrix.columns.length +
              " 次快照 · " +
              matrix.rows.length +
              " 台设备"
            : "已勾选 " + ids.length + " / 8 条，至少选择 2 条"
        }
      />
      <div className="rel-toolbar">
        <h2>扫描快照</h2>
        <button onClick={refresh}>刷新</button>
      </div>
      <div className="rel-picks">
        {history.map((h) => (
          <label key={h.id}>
            <input
              type="checkbox"
              checked={ids.includes(h.id)}
              disabled={busy || (!ids.includes(h.id) && ids.length >= 8)}
              onChange={() => change(h.id)}
            />
            {when(h.time)} · {h.source} · {h.hosts} 台
          </label>
        ))}
        {more && (
          <button disabled={busy} onClick={() => run(() => fetchPage(true))}>
            加载较早快照
          </button>
        )}
        {!history.length && (
          <p>完成一次工程宝发现或端口扫描后，快照会出现在这里。</p>
        )}
      </div>
      <div className="rel-toolbar">
        <button
          disabled={busy || ids.length < 2}
          onClick={() =>
            run(async () => {
              setMatrix(await api.Attendance(ids));
              paginate(0);
            })
          }
        >
          对比已选（{ids.length}/8）
        </button>
        {matrix && (
          <>
            {["csv", "html"].map((f) => (
              <button
                key={f}
                onClick={() =>
                  run(async () => {
                    const p = await api.ExportAttendance(ids, f);
                    if (p) say("已导出 " + p);
                  })
                }
              >
                导出 {f.toUpperCase()}
              </button>
            ))}
            <button onClick={analyze}>让 AI 总结此矩阵</button>
          </>
        )}
      </div>
      <Status text={message} />
      {matrix && (
        <>
          <div className="rel-cards">
            {cards.map(([key, label], i) => (
              <button
                key={key}
                className={"tone" + i}
                aria-pressed={filter === key}
                onClick={() => {
                  filterBy(filter === key ? "" : key);
                  paginate(0);
                }}
              >
                {label}
                <strong>{matrix.counts[key] || 0}</strong>
              </button>
            ))}
          </div>
          <p>
            按时间从早到晚排列。❌
            表示该次未观察到设备，不同扫描范围也会造成缺席。
          </p>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>设备 / 备注</th>
                  {matrix.columns.map((c) => (
                    <th key={c.id} title={c.scope}>
                      {when(c.time)}
                      <small>{c.source}</small>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.slice(page * 80, page * 80 + 80).map((r) => (
                  <tr key={r.key}>
                    <td>
                      {r.alias || r.model || r.ip}
                      <small>
                        {r.ip}
                        <DeviceIdentity device={r}/>
                      </small>
                    </td>
                    {r.cells.map((c, i) => (
                      <td
                        key={i}
                        className={c.state === "变更" ? "rel-change" : ""}
                      >
                        {c.state === "在线"
                          ? "✅ 在线"
                          : c.state === "变更"
                            ? "Δ 变更"
                            : "❌ 消失"}
                        {c.state === "变更" && <small>{c.detail}</small>}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="rel-toolbar">
            <button disabled={!page} onClick={() => paginate(page - 1)}>
              上一页
            </button>
            {rows.length} 台
            <button
              disabled={(page + 1) * 80 >= rows.length}
              onClick={() => paginate(page + 1)}
            >
              下一页
            </button>
          </div>
        </>
      )}
    </section>
  );
}
export function BaselinePage() {
  const ask = useDecision();
  const [ips, edit] = useState(""),
    [saved, setSaved] = useState<Async<typeof api.HealthSaved>>(),
    [diff, setDiff] = useState<Async<typeof api.CompareHealth>>();
  const { busy, message, run } = useAction();
  useEffect(() => {
    void run(async () => setSaved(await api.HealthSaved()));
  }, [run]);
  return (
    <section className="panel rel">
      <Overview
        tone={diff?.items.length ? "warn" : "info"}
        title={
          diff
            ? diff.items.length + " 项变化"
            : saved?.time
              ? "已保存健康基准"
              : "等待建立基准"
        }
        detail={saved?.time ? when(saved.time) : "在网络健康时保存当前状态"}
      />
      <h2>当前健康基准</h2>
      <p>
        {saved?.time
          ? "保存于 " + when(saved.time)
          : "还没有健康基准。请在网络运行正常时保存一次。"}
      </p>
      <label>
        核心目标 IP（最多 8 个，留空使用默认网关）
        <input
          value={ips}
          onChange={(e) => edit(e.target.value)}
          placeholder="192.168.1.1, 192.168.1.10"
        />
      </label>
      <div className="rel-toolbar">
        <button
          disabled={busy}
          onClick={async () => {
            if (saved?.time && !(await ask("覆盖当前健康基准？"))) return;
            void run(async () => {
              setSaved(
                await api.SaveHealth(
                  ips.trim() ? ips.trim().split(/[,，\s]+/) : [],
                ),
              );
              setDiff(undefined);
            });
          }}
        >
          保存当前网络基准
        </button>
        <button
          disabled={busy || !saved?.time}
          onClick={() => run(async () => setDiff(await api.CompareHealth()))}
        >
          一键对比基准
        </button>
      </div>
      <Status text={busy ? "正在读取路由、资产与目标响应…" : message} />
      {saved?.time && (
        <details>
          <summary>查看基准内容</summary>
          <p>
            资产与开放端口取自台账及最近端口扫描。扫描时间{" "}
            {saved.scan ? when(saved.scan) : "暂无"}。
          </p>
          {Object.entries(saved.facts || {}).map(([k, v]) => (
            <p key={k}>
              {k} · {v}
            </p>
          ))}
          {saved.latency?.map((r) => (
            <p key={r.ip}>
              {r.ip} · {r.status} · {r.ms} ms
            </p>
          ))}
        </details>
      )}
      {diff && (
        <>
          <h3>{diff.items.length} 项差异</h3>
          <p>
            {when(diff.before)} → {when(diff.after)}
          </p>
          <table>
            <thead>
              <tr>
                <th>项目</th>
                <th>基准</th>
                <th>当前</th>
              </tr>
            </thead>
            <tbody>
              {diff.items.map((d) => (
                <tr key={d.key} className="rel-change">
                  <td>{d.key}</td>
                  <td>{d.before}</td>
                  <td>{d.after}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </section>
  );
}
export function ToolboxPage({
  selectedMAC = "",
  tool,
}: {
  selectedMAC?: string;
  tool?: string;
}) {
  const ask = useDecision();
  const [tab, setTab] = useState(tool || (selectedMAC ? "WOL" : "端口")),
    [ports, p] = useState<Async<typeof api.LocalPorts>>([]),
    [hosts, h] = useState<Async<typeof api.LocalHosts>>([]),
    [assets, a] = useState<Async<typeof api.InventoryList>>([]),
    [q, query] = useState(""),
    [ip, sub] = useState("192.168.1.0/24"),
    [bits, split] = useState("26"),
    [mac, setMac] = useState(selectedMAC),
    [net, res] = useState<Async<typeof api.CalculateSubnet>>(),
    [fmt, format] = useState<Async<typeof api.FormatMAC>>();
  const { busy, message, run, say } = useAction();
  const revision = useRef(0);
  const [readOK, setReadOK] = useState(false);
  const invalidate = () => {
    revision.current++;
    say("");
    format(undefined);
    res(undefined);
  };
  function changeMac(value: string) {
    invalidate();
    setMac(normalizeNetworkInput(value));
  }
  // A delayed success or failure belongs to the input that started the calculation.
  function calculate<T>(read: () => Promise<T>, apply: (value: T) => void) {
    invalidate();
    const ticket = revision.current;
    return run(async () => {
      try {
        const value = await read();
        if (revision.current === ticket) apply(value);
      } catch (err) {
        if (revision.current === ticket) throw err;
      }
    });
  }
  usePageEvidence("cidr", net);
  const [vendor, setVendor] = useState("");
  useEffect(() => {
    let active = true;
    setVendor("");
    if (tab !== "MAC" || !mac.trim() || !window.go?.main?.App) return;
    const timer = setTimeout(() => {
      void api
        .MACVendor(mac)
        .then((v) => {
          if (active) setVendor(v);
        })
        .catch(() => {});
    }, 120);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [mac, tab]);
  usePageEvidence("mac", fmt);
  usePageEvidence("wol", { mac, status: message || "等待操作" });
  const load = () =>
    run(async () => {
      setReadOK(false);
      p([]);h([]);
      if (tab === "端口") p((await api.LocalPorts()) || []);
      if (tab === "Hosts") h((await api.LocalHosts()) || []);
      if (tab === "WOL") a((await api.InventoryList()) || []);
      setReadOK(true);
    });
  useEffect(() => {
    void load();
  }, [tab]);
  return (
    <section className="panel rel">
      <Overview
        title={
          tab === "端口"
            ? (readOK ? ports.length + " 条本机端口记录" : "本机端口")
            : tab === "Hosts"
              ? (readOK ? hosts.length + " 条生效映射" : "本机 Hosts 映射")
              : tab === "WOL"
                ? "唤醒前需确认目标"
                : "本地计算"
        }
        detail={busy ? "正在处理…" : tab}
      />
      {!tool && (
        <div className="rel-tabs">
          {["端口", "CIDR", "MAC", "WOL", "Hosts"].map((k) => (
            <button
              key={k}
              aria-pressed={tab === k}
              onClick={() => {
                setTab(k);
                say("");
              }}
            >
              {k}
            </button>
          ))}
        </div>
      )}
      {tab === "端口" && (
        <>
          <div className="rel-toolbar">
            <input
              placeholder="筛选端口、PID 或进程名"
              value={q}
              onChange={(e) => query(e.target.value)}
            />
            <button disabled={busy} onClick={load}>刷新</button>
          </div>
          <div className="rel-scroll">
            <table>
              <thead>
                <tr>
                  {["协议", "绑定地址", "端口", "PID", "进程"].map((k) => (
                    <th key={k}>{k}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {ports
                  .filter((v) =>
                    Object.values(v)
                      .join(" ")
                      .toLowerCase()
                      .includes(q.toLowerCase()),
                  )
                  .map((v, i) => (
                    <tr key={i}>
                      <td>{v.protocol}</td>
                      <td>{v.address}</td>
                      <td>{v.port}</td>
                      <td>{v.pid}</td>
                      <td>{v.process}</td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      {tab === "CIDR" && (
        <>
          <label>
            网段
            <input {...networkTextInput} value={ip} onChange={(e) => { sub(normalizeNetworkInput(e.target.value)); invalidate(); }} />
          </label>
          <label>
            拆分前缀长度（选填）
            <input
              inputMode="numeric"
              value={bits}
              onChange={(e) => { split(normalizeNetworkInput(e.target.value)); invalidate(); }}
            />
          </label>
          <button disabled={busy}
            onClick={() =>
              calculate(async () => {
                const prefix = bits.trim().replace(/[０-９]/g, c => String(c.charCodeAt(0) - 0xff10));
                if (prefix && !/^\d+$/.test(prefix)) throw new Error("拆分前缀长度请输入整数。");
                if (Number(prefix) > 128) throw new Error("拆分前缀长度不能超过 128。");
                return api.CalculateSubnet(normalizeCIDRInput(ip), prefix ? Number(prefix) : -1);
              }, res)
            }
          >
            计算与拆分
          </button>
          {net && (
            <>
              <p>
                {net.prefix} · 末地址 {net.last} · {net.addresses} 个地址
              </p>
              <AskAIButton moduleName="子网与掩码" summaryText={"输入前缀长度 "+net.prefix.split("/")[1]+" · 地址总量 "+net.addresses+" · 拆分得到 "+net.parts.length+" 个子网"}/>
              <pre>{net.parts.join("\n")}</pre>
            </>
          )}
        </>
      )}
      {(tab === "MAC" || tab === "WOL") && (
        <>
          <label>
            设备 MAC
            <input
              {...networkTextInput}
              value={mac}
              disabled={tab === "WOL" && busy}
              onChange={(e) => changeMac(e.target.value)}
              placeholder="00:11:22:33:44:55"
            />
            {tab === "MAC" && (
              <span className="target-mac-vendor" role="status">
                {vendor ? "厂商 · " + vendor : ""}
              </span>
            )}
          </label>
          {tab === "MAC" ? (
            <>
              <button disabled={busy} onClick={() => calculate(() => api.FormatMAC(mac.trim()), format)}>
                转换格式
              </button>
              {fmt &&
                (["standard", "huawei", "cisco", "plain"] as const)
                  .map((k, i) => (
                    <p key={k}>
                      {["标准", "华为", "思科", "无分隔大写"][i]}：{" "}
                      <code>{fmt[k]}</code>{" "}
                      <button
                        onClick={() =>
                          run(async () => {
                            const ticket = revision.current;
                            await navigator.clipboard.writeText(presentedText(fmt[k]));
                            if (ticket === revision.current) say("已复制");
                          })
                        }
                      >
                        复制
                      </button>
                    </p>
                  ))}
            </>
          ) : (
            <>
              <label>
                从资产台账选中
                <select
                  disabled={busy}
                  value={assets.some((v) => v.last.mac === mac) ? mac : ""}
                  onChange={(e) => changeMac(e.target.value)}
                >
                  <option value="">选择设备</option>
                  {assets
                    .filter((v) => v.last.mac)
                    .map((v) => (
                      <option key={v.key} value={v.last.mac}>
                        {v.name || v.last.address} · {v.last.mac}
                      </option>
                    ))}
                </select>
              </label>
              <button
                disabled={!mac || busy}
                onClick={async () => {
                  if (await ask("向 " + mac + " 发送一个局域网唤醒报文？"))
                    void run(async () => {
                      await api.WakeDevice(mac, true);
                      say("报文已发送，请核实设备是否上线");
                    });
                }}
              >
                发送唤醒报文
              </button>
            </>
          )}
        </>
      )}
      {tab === "Hosts" && (
        <>
          <button disabled={busy} onClick={load}>刷新映射</button>
          {readOK && !hosts.length && <p>本机 Hosts 没有生效的自定义条目。</p>}
          <table>
            <tbody>
              {hosts.map((v, i) => (
                <tr key={i}>
                  <td>{v.line}</td>
                  <td>{v.ip}</td>
                  <td>{v.name}</td>
                  <td>{v.note}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
      <Status text={message} />
    </section>
  );
}

export function TopologyPage() {
  const ask = useDecision();
  const [assets,setAssets]=useState<Async<typeof api.InventoryList>>([]);
  const [overlay,setOverlay]=useState(false);
  const [tab, show] = useState("拓扑"),
    [graph, g] = useState<Async<typeof api.Topology>>(),
    [map, m] = useState<topology.Map>(),
    [child, c] = useState(""),
    [parent, p] = useState(""),
    [q, query] = useState(""),
    [page, pg] = useState(0),
    [ip, bind] = useState(""),
    [label, l] = useState(""),
    [status, s] = useState<Async<typeof api.PinStatus>>([]);
  const { busy, message, run, say } = useAction();
  const refresh = () => run(async () => g(await api.Topology()));
  useEffect(() => {
    void run(async () => {
      g(await api.Topology());
      m(await api.PhotoMap());
      setAssets((await api.InventoryList()) || []);
    });
  }, [run]);
  useEffect(() => {
    if (tab !== "现场底图" || !map?.pins?.length) return;
    let live = true,
      t = 0;
    async function poll() {
      try {
        const v = await api.PinStatus();
        if (live) s(v || []);
      } catch (e) {
        if (live) say(String(e));
      } finally {
        if (live) t = window.setTimeout(poll, 4000);
      }
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [tab, map, say]);
  const [outside, setOutside] = useState(false),
    [focus, setFocus] = useState({ id: "", seq: 0 });
  const nodes = Object.values(graph?.nodes || {})
    .filter((n) => outside || !n.external)
    .map((n) => {
      if (outside || !graph?.nodes[n.parent]?.external) return n;
      let parent = n.parent;
      const visited = new Set<string>();
      while (graph.nodes[parent]?.external && !visited.has(parent)) {
        visited.add(parent);
        parent = graph.nodes[parent].parent;
      }
      return new topology.Node({ ...n, parent: parent || "this-computer" });
    });
  const byID = new Map(nodes.map((n) => [n.id, n]));
  const ordered = nodes
    .filter((n) =>
      [n.ip, n.label, n.mac, n.evidence]
        .join(" ")
        .toLowerCase()
        .includes(q.toLowerCase()),
    )
    .sort((a, b) => a.id.localeCompare(b.id));
  const visible = ordered.slice(page * 36, page * 36 + 36);
  const related = new Map<string, topology.Node>();
  for (const n of visible) {
    let at: topology.Node | undefined = n;
    while (at && !related.has(at.id)) {
      related.set(at.id, at);
      if (at.peer && graph?.nodes?.[at.peer])
        related.set(at.peer, graph.nodes[at.peer]);
      at = byID.get(at.parent);
    }
  }
  const list = [...related.values()].sort((a,b)=>Number(!!b.uplink)-Number(!!a.uplink));
  const depth = (n: topology.Node) => {
    let d = 0;
    let a = byID.get(n.parent);
    while (a && d < 24) {
      d++;
      a = byID.get(a.parent);
    }
    return d;
  };
  const levels = new Map<number, number>();
  const pos = new Map(
    list.map((n) => {
      const d = depth(n),
        i = levels.get(d) || 0;
      levels.set(d, i + 1);
      return [n.id, { x: 20 + d * 215, y: 20 + i * 64 }];
    }),
  );
  const w = Math.max(680, ...Array.from(pos.values(), (z) => z.x + 210)),
    height = Math.max(280, ...Array.from(pos.values(), (z) => z.y + 65));
  const devices = new Map<string,string>();
  const graphByIP = new Map<string,topology.Node>();
  for (const n of Object.values(graph?.nodes || {})) {
    if (!n.ip || !/[.:]/.test(n.ip)) continue;
    graphByIP.set(n.ip,n);
    devices.set(n.ip,n.label||n.ip);
  }
  for (const asset of assets) {
    if (asset.last.address) devices.set(asset.last.address,asset.name || devices.get(asset.last.address) || asset.last.address);
  }
  const pinsByIP=new Map((map?.pins||[]).map(pin=>[pin.ip,pin]));
  const edges:{from:topology.Pin;to:topology.Pin}[]=[];
  if(overlay && graph) for (const from of pinsByIP.values()){
    let parent=graphByIP.get(from.ip)?.parent;
    const seen=new Set<string>();
    while(parent && !seen.has(parent)){
      seen.add(parent);
      const n:topology.Node|undefined=graph.nodes[parent];
      if(!n)break;
      const to=pinsByIP.get(n.ip);
      if(to){if(to!==from)edges.push({from,to});break}
      parent=n.parent;
    }
  }
  function locatePin(address:string){
    const n=graphByIP.get(address);
    if(!n){say("当前拓扑还没有这个 IP，请先刷新拓扑。");return}
    const includeOutside=outside||!!n.external;
    const ids=Object.values(graph!.nodes).filter(item=>includeOutside||!item.external).sort((a,b)=>a.id.localeCompare(b.id));
    setOutside(includeOutside);query("");pg(Math.floor(ids.findIndex(item=>item.id===n.id)/36));
    c(n.id);show("拓扑");setFocus(f=>({id:n.id,seq:f.seq+1}));
  }
  async function resetMount(all:boolean) {
    if(all && !await ask("清空当前现场的全部人工挂载，并恢复自动连接关系？")) return;
    await run(async()=>{await api.ResetTopologyMount(all?"":child,all);g(await api.Topology())});
  }
  const drawing = map?.cad as Drawing | undefined;
  const image = useDrawingImage(drawing) || map?.photo || "";
  const save = async (
    photo: string,
    pins: topology.Pin[],
    cad = photo ? undefined : drawing,
  ) => {
    const next = new topology.Map({ photo, pins, cad });
    await api.SavePhotoMap(next);
    m(next);
  };
  const upload = async (f?: File) => {
    if (!f) return;
    if (f.size > 4 * 1024 * 1024) {
      say("底图超过 4 MiB");
      return;
    }
    if (image && !(await ask("替换底图并清除原图上的标点？"))) return;
    void run(async () => {
      if (/\.(dxf|dwg)$/i.test(f.name)) {
        await save("", [], await readDrawing(f));
        return;
      }
      const data = await new Promise<string>((res, rej) => {
        const reader = new FileReader();
        reader.onload = () => res(String(reader.result));
        reader.onerror = () => rej(reader.error);
        reader.readAsDataURL(f);
      });
      await save(data, []);
    });
  };
  return (
    <section className="panel rel">
      <div className="rel-tabs">
        {["拓扑", "现场底图"].map((k) => (
          <button key={k} aria-pressed={tab === k} onClick={() => show(k)}>
            {k}
          </button>
        ))}
      </div>
      {tab === "拓扑" ? (
        <>
          <div className="rel-toolbar">
            <button onClick={refresh} disabled={busy}>
              刷新拓扑
            </button>
            <input
              placeholder="查找设备、IP 或协议"
              value={q}
              onChange={(e) => {
                query(e.target.value);
                pg(0);
              }}
            />
          </div>
          <label>
            <input
              type="checkbox"
              checked={outside}
              onChange={(e) => {
                setOutside(e.target.checked);
                pg(0);
              }}
            />
            展开外网路由路径
          </label>
          {graph?.hints?.length ? (
            <details open>
              <summary>下一处插线位置</summary>
              {graph.hints.map((v, i) => (
                <button
                  key={v}
                  onClick={() => {
                    const id = graph.hintIDs?.[i];
                    if (!id) return;
                    query("");
                    pg(
                      Math.max(
                        0,
                        Math.floor(
                          [...nodes]
                            .sort((a, b) => a.id.localeCompare(b.id))
                            .findIndex((n) => n.id === id) / 36,
                        ),
                      ),
                    );
                    c(id);
                    setFocus((f) => ({ id, seq: f.seq + 1 }));
                  }}
                >
                  {v}
                </button>
              ))}
            </details>
          ) : (
            <p>
              在工程宝发现里选网卡找设备，找到附近的设备后，这里会告诉你下一处可以去哪儿插线。
            </p>
          )}
          <div className="rel-canvas">
            <GraphCanvas
              width={w}
              height={height}
              focus={
                focus.id ? { ...pos.get(focus.id)!, seq: focus.seq } : undefined
              }
            >
              {list.map((n) => {
                const a = pos.get(n.id),
                  b = n.peer && pos.get(n.peer);
                return a && b ? (
                  <line
                    key={"peer-" + n.id}
                    x1={a.x + 96}
                    y1={a.y + 40}
                    x2={b.x + 96}
                    y2={b.y}
                    stroke="var(--violet)"
                    strokeDasharray="2 5"
                  >
                    <title>路由跳点与资产使用同一 IP</title>
                  </line>
                ) : null;
              })}
              {list.map((n) => {
                const a = pos.get(n.parent),
                  b = pos.get(n.id)!;
                return (
                  a && (
                    <path
                      key={n.id}
                      d={`M${a.x + 192} ${a.y + 20} C${a.x + 200} ${a.y + 20},${b.x - 12} ${b.y + 20},${b.x} ${b.y + 20}`}
                      fill="none"
                      stroke={n.uplink ? "var(--info)" : n.manual ? "var(--accent)" : "var(--muted)"}
                      strokeWidth={n.uplink ? 2 : 1}
                      strokeDasharray={n.uplink || n.manual ? undefined : "4 3"}
                    />
                  )
                );
              })}
              {list.map((n) => {
                const a = pos.get(n.id)!;
                return (
                  <g
                    key={n.id === focus.id ? n.id + focus.seq : n.id}
                    className={n.id === focus.id ? "focused-device" : ""}
                    transform={`translate(${a.x} ${a.y})`}
                    onClick={() => c(n.id)}
                  >
                    <title>
                      {n.label} · {n.ip} · {n.mac} · {n.evidence}
                    </title>
                    <rect
                      width="192"
                      height="42"
                      rx="6"
                      fill={n.fog ? "var(--hover)" : "var(--raised)"}
                      stroke={
                        child === n.id ? "var(--warning)" : "var(--muted)"
                      }
                    />
                    <g
                      transform="translate(7 6)"
                      color={
                        "var(--" + roleOf(n.label + " " + n.evidence).tone + ")"
                      }
                    >
                      <Icon
                        name={roleOf(n.label + " " + n.evidence).icon}
                        size={15}
                      />
                    </g>
                    <svg x="28" y="0" width="157" height="23" overflow="hidden">
                      <text x="0" y="17" textLength={n.label?.startsWith("同一路由器") ? 153 : undefined} lengthAdjust="spacingAndGlyphs">{n.label?.startsWith("未知连接设备")?"未知连接设备":n.label || n.ip || n.mac}</text>
                    </svg>
                    <svg x="9" y="23" width="176" height="18" overflow="hidden">
                      <text className="rel-svg-sub" x="0" y="11">{n.uplink?"↑ 上行 / 宽带出口":n.label?.startsWith("同一路由器")?n.evidence:n.label?.startsWith("未知连接设备")?"可能经普通交换机或 Wi-Fi 接入":n.manual?"人工挂载":n.ip || n.evidence}</text>
                    </svg>
                  </g>
                );
              })}
            </GraphCanvas>
          </div>
          <div className="rel-toolbar topology-pagination">
            <button disabled={!page} onClick={() => pg(page - 1)}>
              上一页
            </button>
            {ordered.length} 个匹配节点
            <button
              disabled={(page + 1) * 36 >= ordered.length}
              onClick={() => pg(page + 1)}
            >
              下一页
            </button>
          </div>
          <div className="rel-toolbar">
            {[
              [child, c, "挂载设备"],
              [parent, p, "上联父节点"],
            ].map((v, i) => (
              <label key={i}>
                {String(v[2])}
                <select
                  value={String(v[0])}
                  onChange={(e) =>
                    (v[1] as (s: string) => void)(e.target.value)
                  }
                >
                  <option value="">请选择</option>
                  {nodes.map((n) => (
                    <option key={n.id} value={n.id}>
                      {n.label || n.mac} {n.ip}
                    </option>
                  ))}
                </select>
              </label>
            ))}
            <button
              disabled={!child || !parent || child === parent}
              onClick={() =>
                run(async () => {
                  await api.MountNode(child, parent);
                  g(await api.Topology());
                })
              }
            >
              确认现场挂载
            </button>
            <button disabled={busy||!graph?.nodes[child]?.manual} onClick={()=>void resetMount(false)}>取消人工挂载</button>
            <button disabled={busy||!Object.values(graph?.nodes||{}).some(n=>n.manual)} onClick={()=>void resetMount(true)}>清空全部人工挂载</button>
          </div>
        </>
      ) : (
        <>
          <label
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              void upload(e.dataTransfer.files[0]);
            }}
          >
            选择或拖入底图（JPEG / PNG / DXF / DWG，最多 4 MiB）
            <input
              type="file"
              className="floor-file" accept="image/png,image/jpeg,.dxf,.dwg"
              onChange={(e) => {
                const f = e.target.files?.[0];
                e.target.value = "";
                void upload(f);
              }}
            />
          </label>
          {image && map && (
            <>
              {drawing && (
                <details>
                  <summary>
                    图层 · {new Set(drawing.shapes.map((s) => s.layer)).size}
                  </summary>
                  {Array.from(new Set(drawing.shapes.map((s) => s.layer))).map(
                    (layer) => (
                      <label key={layer}>
                        <input
                          type="checkbox"
                          disabled={busy}
                          checked={!(drawing.hidden || []).includes(layer)}
                          onChange={() =>
                            void run(() =>
                              save("", map.pins || [], {
                                ...drawing,
                                hidden: (drawing.hidden || []).includes(layer)
                                  ? (drawing.hidden || []).filter(
                                      (l) => l !== layer,
                                    )
                                  : [...(drawing.hidden || []), layer],
                              }),
                            )
                          }
                        />
                        {layer}
                      </label>
                    ),
                  )}
                </details>
              )}
              <div className="rel-toolbar">
                <label>从设备列表选点位
                  <select value={devices.has(ip)?ip:""} onChange={e=>{bind(e.target.value);l(devices.get(e.target.value)||"")}}>
                    <option value="">请选择，或手填 IP</option>
                    {Array.from(devices).sort(([a],[b])=>a.localeCompare(b,undefined,{numeric:true})).map(([address,name])=><option key={address} value={address}>{address} {name===address?"":name}</option>)}
                  </select>
                </label>
                <label>
                  绑定 IP
                  <input value={ip} onChange={(e) => bind(e.target.value)} />
                </label>
                <label>
                  设备备注
                  <input value={label} onChange={(e) => l(e.target.value)} />
                </label>
              </div>
              <p>
                填写 IP
                后点击底图定位。绿点表示收到响应，红点表示本次探测失败，灰点表示等待首次测量。
              </p>
              <button
                disabled={busy}
                onClick={() =>
                  run(async () => {
                    const path = await exportFloor(
                      image,
                      map.pins || [],
                      status,
                    );
                    if (path) say("已导出 " + path);
                  })
                }
              >
                导出巡检平面图 PNG
              </button>
              <label><input type="checkbox" checked={overlay} onChange={e=>setOverlay(e.target.checked)}/>在平面图叠加拓扑连线</label>
              {overlay&&<small>连线连接最近的已标点上级。点击标点可到拓扑中定位，拖动可调整位置。</small>}
              <FloorView enabled={!!drawing}>
                <div
                  className="rel-photo"
                  onClick={(e) => {
                    if (!ip.trim() || busy) return;
                    const r = e.currentTarget.getBoundingClientRect();
                    const pin = new topology.Pin({
                      ip: ip.trim(),
                      label,
                      x: (e.clientX - r.left) / r.width,
                      y: (e.clientY - r.top) / r.height,
                    });
                    void run(async () => {
                      await save(map.photo, [
                        ...(map.pins || []).filter((p) => p.ip !== pin.ip),
                        pin,
                      ]);
                      bind("");
                      l("");
                    });
                  }}
                >
                  <img src={image} alt="现场设备底图" />
                  {overlay && <svg className="floor-edges" aria-label="标点之间的拓扑路径">
                    {edges.map(({from,to})=><line key={from.ip} x1={from.x*100+"%"} y1={from.y*100+"%"} x2={to.x*100+"%"} y2={to.y*100+"%"}/>)}
                  </svg>}
                  {map.pins?.map((p) => (
                    <PhotoPin
                      key={p.ip}
                      pin={p}
                      locate={()=>locatePin(p.ip)}
                      status={status.find((v) => v.ip === p.ip)}
                      disabled={busy}
                      move={(x, y) =>
                        void run(async () =>
                          save(
                            map.photo,
                            map.pins.map((v) =>
                              v.ip === p.ip
                                ? new topology.Pin({ ...v, x, y })
                                : v,
                            ),
                          ),
                        )
                      }
                    />
                  ))}
                </div>
              </FloorView>
              {map.pins?.map((p) => (
                <div key={p.ip}>
                  {p.ip} {p.label}{" "}
                  <button
                    onClick={() =>
                      run(async () =>
                        save(
                          map.photo,
                          map.pins.filter((v) => v.ip !== p.ip),
                        ),
                      )
                    }
                  >
                    移除标点
                  </button>
                </div>
              ))}
            </>
          )}
        </>
      )}
      <Status text={message} />
    </section>
  );
}
