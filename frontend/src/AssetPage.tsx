import { conflictingIPs, rowKey, useScanArrivals } from "./scanArrivals";
import { RosterPanel } from "./RosterPanel";
import {DeviceIdentity, identitySummary} from "./DeviceIdentity";
import { ClipboardSetText } from "../wailsjs/runtime/runtime";
import {CameraTable,useCameraFilter,type CameraDetails} from "./CameraFields";
import { RoleBadge } from "./CanvasTools";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { errorText, readLocal } from "./format";
import { useDevicePicker } from "./DeviceSelection";
import {
  DiscoveryPage,
  NativePanel,
  useOptions,
  fieldAPI,
  type Prefill,
} from "./FieldPages";
import { InventoryPage, DiffView } from "./InventoryPage";
import { LiveScan } from "./LiveScan";
import { Help } from "./glossary";
type Service = {
  version?: string;
  evidence?: { id: string; output: string }[];
  protocol: string;
  port: number;
  state: string;
  name: string;
  reason: string;
  product?: string;
  title?: string;
  issuer?: string;
  certDays?: number;
  note: string;
  risk?: string;
};
type Host = {
  model?:string;
  serial?:string;
  camera?:CameraDetails;
  cameraConflict?:boolean;
  cameraIdentities?:CameraDetails[];
  os?: string;
  evidence?: { id: string; output: string }[];
  route?: { ttl: number; ip: string; rtt: string }[];
  address: string;
  name?: string;
  state: string;
  mac?: string;
  vendor?: string;
  kind: string;
  services: Service[];
  discovery?: string;
  groups?: {
    protocol: string;
    ports: string;
    state: string;
    reason: string;
    count: number;
  }[];
};
type Report = { arrivalScope?:string; id: string; source: string; time: string; hosts: Host[] };
type Listing = {
  id: string;
  source: string;
  time: string;
  hosts: number;
  services: number;
};
type Endpoint = {
  target: string;
  port: number;
  protocol: string;
  timeoutMs: number;
};
type Filter = {
  targets: string;
  ports: string;
  exclude: string;
  excludePorts: string;
};
type Backend = {
  CancelServiceCheck(): Promise<void>;
  CheckService(c: Endpoint): Promise<Report>;
  SetServicePermit(c: Endpoint): Promise<void>;
  ImportScanXML(text: string, preset: string, f: Filter): Promise<Report>;
  RecentScans(): Promise<Listing[]>;
  LoadScan(id: string): Promise<Report>;
  ExportScan(id: string, format: string): Promise<string>;
};
const backend = window.go?.main?.App as unknown as Backend | undefined;
const quote = (s: string) => "'" + s.replace(/'/g, "''") + "'";
const labels: Record<string, string> = {
  open: "开放，有响应",
  closed: "关闭，明确拒绝",
  filtered: "未收到连接答复",
  "open|filtered": "无响应，端口状态未知",
  unknown: "未确定",
  unfiltered: "可达，开放性未定",
};
export function AssetPage({
  section, openCamera,
  id,
  setID,
  command,
  jump,
}: {
  openCamera?:()=>void;
  section?: "scanner" | "discovery" | "inventory";
  jump?: (v: Prefill) => void;
  id: string;
  setID: (s: string) => void;
  command: (s: string) => void;
}) {
  const { o: fieldOptions, error: optionsError } = useOptions();
  const [engine, setEngine] = useState("go"),
    [delta, setDelta] =
      useState<
        Awaited<ReturnType<NonNullable<typeof fieldAPI>["InventoryDiff"]>>
      >();
  useEffect(() => {
    let live = true;
    setDelta(undefined);
    if (id)
      fieldAPI
        ?.InventoryDiff("", id)
        .then((d) => {
          if (live) setDelta(d);
        })
        .catch(() => {});
    return () => {
      live = false;
    };
  }, [id]);
  const [inner, setTab] = useState("live"),
    [ep, setEP] = useState<Endpoint>({
      target: "",
      port: 443,
      protocol: "tcp",
      timeoutMs: 1500,
    });
  const tab =
    section === "discovery"
      ? "field"
      : section === "inventory"
        ? "inventory"
        : inner;
  const [preset, setPreset] = useState("inventory"),
    [file, setFile] = useState<File>(),
    [filter, setFilter] = useState<Filter>({
      targets: "",
      ports: "",
      exclude: "",
      excludePorts: "",
    });
  const [history, setHistory] = useState<Listing[]>([]),
    [data, setData] = useState<Report>(),
    [busy, setBusy] = useState(false),
    [note, setNote] = useState(""),
    [format, setFormat] = useState("xml"),
    [page, setPage] = useState(0);
  const activeReport = data?.id === id ? data : undefined;
  const scanRead = useRef(0);
  const [historyError, setHistoryError] = useState("");
  const refreshScans = useCallback(async () => {
    if (!backend) return false;
    const read = ++scanRead.current;
    try {
      const rows = await readLocal(backend.RecentScans());
      if (read !== scanRead.current) return false;
      if (!Array.isArray(rows)) throw Error("扫描记录格式不完整");
      setHistory(rows);
      setHistoryError("");
      return true;
    } catch (e) {
      if (read === scanRead.current) {
        setHistory([]);
        setHistoryError("扫描记录未能读取。" + errorText(e));
      }
      return false;
    }
  }, []);
  useEffect(() => {
    if (tab !== "inventory") void refreshScans();
    return () => { scanRead.current++; };
  }, [id, tab, refreshScans]);
  useEffect(() => {
    let live = true;
    setPage(0);
    if (id && backend && id !== data?.id)
      void backend
        .LoadScan(id)
        .then((v) => {
          if (live) setData(v);
        })
        .catch((e) => {
          if (live) setNote(String(e));
        });
    return () => {
      live = false;
    };
  }, [id, data?.id]);
  useEffect(() => {
    if (tab === "live" || tab === "field" || tab === "inventory") return;
    let v = "netpulse-cli scan ";
    if (tab === "service")
      v +=
        "-preset " +
        ep.protocol +
        " -targets " +
        quote(ep.target) +
        " -ports " +
        ep.port +
        " -timeout " +
        ep.timeoutMs;
    else {
      v +=
        "-preset " + preset + " -import " + quote(file?.name || "report.xml");
      for (const [key, param] of [
        ["targets", "targets"],
        ["ports", "ports"],
        ["exclude", "exclude"],
        ["excludePorts", "exclude-ports"],
      ] as const) {
        if (filter[key]) v += " -" + param + " " + quote(filter[key]);
      }
    }
    command(v);
  }, [tab, ep, preset, file, filter, command]);
  const groupedView =
    tab === "live" ||
    activeReport?.source === "实时网段与端口扫描" ||
    !!activeReport?.hosts.some((h) => h.groups?.length);
  const rows = useMemo(
    () =>
      groupedView
        ? []
        : activeReport?.hosts.flatMap((h) =>
            (h.services?.length || 0)
              ? h.services.map((s) => ({ h, s: s as Service | undefined }))
              : [{ h, s: undefined }],
          ) || [],
    [activeReport, groupedView],
  );
  async function act(fn: () => Promise<void>) {
    if (!backend || busy) return;
    setBusy(true);
    setNote("");
    try {
      await fn();
    } catch (e) {
      setNote(String(e));
    } finally {
      setBusy(false);
    }
  }
  async function saveResult(r: Report) {
    setData(r);
    setID(r.id);
    setPage(0);
    setNote("结果已保存到本机历史");
  }
  const input = (k: keyof Filter, title: string, help: string) => (
    <label className="alpha-block">
      {title} <Help text={help} field={title} />
      <input
        value={filter[k]}
        onChange={(e) => setFilter({ ...filter, [k]: e.target.value })}
      />
    </label>
  );
  return (
    <div className="alpha-stack">
      <section className="panel alpha-panel">
        {!section && (
          <div className="alpha-controls">
            {(tab === "field" || tab === "inventory") && <button onClick={() => setTab("live")}>实时网段/端口扫描</button>}
            <button
              className={tab === "field" ? "alpha-selected" : ""}
              onClick={() => setTab("field")}
            >
              工程宝发现
            </button>
            <button
              className={tab === "inventory" ? "alpha-selected" : ""}
              onClick={() => setTab("inventory")}
            >
              资产台账与巡检
            </button>
          </div>
        )}
        {tab === "field" ? (
          <DiscoveryPage openCamera={openCamera} jump={jump} command={command} />
        ) : tab === "inventory" ? (
          <InventoryPage history={history} current={id} command={command} refreshScans={refreshScans} />
        ) : (
          <LiveScan select={setID} command={command} primary={tab === "live" && engine === "go"}
            onCollapse={() => { setTab("live"); setEngine("go"); }}
            controls={
              <>
                <div className="alpha-controls">
                  <button
                    className={tab === "live" ? "alpha-selected" : ""}
                    onClick={() => setTab("live")}
                  >
                    实时网段/端口扫描
                  </button>
                  <button
                    className={tab === "service" ? "alpha-selected" : ""}
                    onClick={() => setTab("service")}
                  >
                    已知服务核验
                  </button>
                  <button
                    className={tab === "import" ? "alpha-selected" : ""}
                    onClick={() => setTab("import")}
                  >
                    导入 Nmap XML
                  </button>
                </div>
                {tab === "live" && (
                  <div className="alpha-controls">
                    <label>
                      扫描引擎
                      <select
                        value={engine}
                        onChange={(e) => setEngine(e.target.value)}
                      >
                        <option value="go">纯 Go 内置引擎</option>
                        <option disabled={!fieldOptions?.nmap} value="native">
                          本机原生 Nmap 引擎
                        </option>
                      </select>
                    </label>
                    {fieldOptions && !fieldOptions.nmap && (
                      <span className="subtle">未检测到本机 Nmap</span>
                    )}
                    {optionsError && <span>{optionsError}</span>}
                  </div>
                )}
              </>
          }>
            {tab === "live" ? (engine === "native" && <NativePanel select={setID} command={command} />) : tab === "service" ? (
              <>
                <div className="alpha-controls">
                  <label>
                    服务地址
                    <input
                      value={ep.target}
                      onChange={(e) => setEP({ ...ep, target: e.target.value })}
                      placeholder="IP 或主机名"
                    />
                  </label>
                  <label>
                    协议
                    <select
                      value={ep.protocol}
                      onChange={(e) =>
                        setEP({
                          ...ep,
                          protocol: e.target.value,
                          port: (
                            { tcp: 443, http: 80, https: 443, dns: 53 } as Record<
                              string,
                              number
                            >
                          )[e.target.value],
                        })
                      }
                    >
                      {["tcp", "http", "https", "dns"].map((k) => (
                        <option key={k}>{k}</option>
                      ))}
                    </select>
                  </label>
                  <label>
                    端口
                    <input
                      type="number"
                      min="1"
                      max="65535"
                      value={ep.port}
                      onChange={(e) => setEP({ ...ep, port: +e.target.value })}
                    />
                  </label>
                </div>
                <details>
                  <summary>高级参数</summary>
                  <label>
                    单次超时 / ms{" "}
                    <Help
                      field="超时"
                      text="整个核验允许的等待时间。连接超时也可能是链路丢包。"
                    />
                    <input
                      type="number"
                      min="100"
                      max="5000"
                      value={ep.timeoutMs}
                      onChange={(e) => setEP({ ...ep, timeoutMs: +e.target.value })}
                    />
                  </label>
                </details>
                <div className="alpha-controls">
                  <button
                    className="alpha-primary"
                    data-probe-start
                    disabled={!backend || busy || !ep.target.trim()}
                    onClick={() =>
                      void act(async () =>
                        saveResult(await backend!.CheckService(ep)),
                      )
                    }
                  >
                    核验服务
                  </button>
                  {busy && (
                    <button
                      data-probe-stop
                      onClick={() =>
                        void backend
                          ?.CancelServiceCheck()
                          .catch((e) => setNote(String(e)))
                      }
                    >
                      取消核验
                    </button>
                  )}
                  <button
                    disabled={
                      !backend || busy || !ep.target.trim() || ep.protocol !== "tcp"
                    }
                    onClick={() =>
                      void act(async () => {
                        await backend!.SetServicePermit(ep);
                        setNote(
                          "已选定 " +
                            ep.target +
                            " 端口 " +
                            ep.port +
                            "，助手申请复核时仍会逐次确认",
                        );
                      })
                    }
                  >
                    选定此服务供 AI 复核
                  </button>
                </div>
              </>
            ) : (
              <>
                <div className="alpha-controls">
                  <label>
                    报告文件
                    <input
                      type="file"
                      accept=".xml"
                      onChange={(e) => setFile(e.target.files?.[0])}
                    />
                  </label>
                  <label>
                    导入视图
                    <select
                      value={preset}
                      onChange={(e) => setPreset(e.target.value)}
                    >
                      <option value="inventory">全部资产与端口</option>
                      <option value="camera">安防运维端口</option>
                      <option value="hosts">仅主机清单</option>
                    </select>
                  </label>
                </div>
                <details>
                  <summary>高级筛选</summary>
                  <div className="asset-filters">
                    {input(
                      "targets",
                      "包括地址",
                      "可组合已有报告中的 IP、域名、网段或地址范围，用空格或逗号分隔。",
                    )}
                    {input(
                      "exclude",
                      "排除地址",
                      "排除条件优先，域名只在本地记录中匹配。",
                    )}
                    {input(
                      "ports",
                      "包括端口",
                      "支持逗号分隔或区间，如 80,443,8000-8005。",
                    )}
                    {input(
                      "excludePorts",
                      "排除端口",
                      "隐藏匹配端口，不改变原始报告。",
                    )}
                  </div>
                </details>
                <div className="alpha-controls">
                  <button
                    className="alpha-primary"
                    disabled={!backend || busy || !file}
                    onClick={() =>
                      void act(async () => {
                        if (!file || file.size > 6 * 1024 * 1024)
                          throw Error("请选择 6 MiB 以内的 XML 报告");
                        await saveResult(
                          await backend!.ImportScanXML(
                            await file.text(),
                            preset,
                            filter,
                          ),
                        );
                      })
                    }
                  >
                    导入并保存
                  </button>
                </div>
              </>
            )}
          </LiveScan>
        )}
        {busy && <p role="status">正在处理…</p>}
        {historyError && <p role="alert" className="asset-note">{historyError}</p>}
        {note && (
          <p role="status" className="asset-note">
            {note}
          </p>
        )}
      </section>
      <section className="panel alpha-panel">
        <div className="alpha-controls">
          <h2 className="panel-title">资产记录</h2>
          <label>
            历史
            <select value={id} onChange={(e) => setID(e.target.value)}>
              <option value="">选择本地记录</option>
              {history.map((h) => (
                <option key={h.id} value={h.id}>
                  {new Date(h.time).toLocaleString()} · {h.source} · {h.hosts}{" "}
                  台
                </option>
              ))}
            </select>
          </label>
          <select
            aria-label="资产导出格式"
            value={format}
            onChange={(e) => setFormat(e.target.value)}
          >
            {["xml", "csv", "json", "html"].map((k) => (
              <option key={k} value={k}>
                {k.toUpperCase()}
              </option>
            ))}
          </select>
          <button
            disabled={!activeReport || busy}
            onClick={() =>
              void act(async () => {
                const p = await backend!.ExportScan(id, format);
                if (p) setNote("报告已保存到 " + p);
              })
            }
          >
            导出报告
          </button>
          <button
            disabled={!activeReport || busy}
            onClick={() =>
              void act(async () => {
                const n = await fieldAPI!.ArchiveScan(id);
                setNote("已归档 " + n + " 台在线设备");
              })
            }
          >
            将扫描结果归档
          </button>
        </div>
        {activeReport ? (
          <>
            <p className="subtle">
              {activeReport.source} · {activeReport.hosts.length} 台主机 ·{" "}
              {activeReport.hosts.reduce(
                (n, h) =>
                  n +
                  (h.services?.length || 0) +
                  (h.groups || []).reduce((m, g) => m + g.count, 0),
                0,
              )}{" "}
              条服务记录
            </p>
            <RosterPanel key={activeReport.id} observedAt={activeReport.time} devices={physicalHosts(activeReport.hosts)
              .filter(h => (h.state === "up" || h.state === "online") && (!h.cameraConflict || h.camera))
              .map(h => ({ip:h.address, mac:h.mac || h.camera?.mac, serial:h.camera?.serial, conflictingSerials:h.camera?.conflictingSerials, model:h.camera?.model, name:h.name}))} />
            {activeReport.source === "实时网段与端口扫描" && !activeReport.arrivalScope && <p className="subtle">本次报告缺少可比对的单网卡完整观测。可在工程宝发现中选择网卡、复扫并记录基线。</p>}
            {delta && (
              <details>
                <summary>
                  本次扫描差异 · {delta.changes?.length || 0} 项
                </summary>
                <DiffView v={delta} />
              </details>
            )}
            {groupedView ? (
              <HostList hosts={activeReport.hosts} reportID={activeReport.arrivalScope ? activeReport.id : undefined} />
            ) : (
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>地址 / 资产</th>
                      <th>端口 / 状态</th>
                      <th>判断依据</th>
                      <th>运维说明</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows
                      .slice(page * 50, page * 50 + 50)
                      .map(({ h, s }, i) => (
                        <tr key={i}>
                          <td>
                            <strong>{h.address}</strong>
                            <div>
                              {h.name !== h.address ? h.name : ""} {h.vendor}
                            </div>
                            <small>
                              <RoleBadge
                                value={h.kind + " " + h.name + " " + h.vendor}
                              />{" "}
                              <DeviceIdentity device={hostFields(h)}/>
                            </small>
                          </td>
                          <td>
                            {s ? (
                              <>
                                {s.port}/{s.protocol}
                                <div>{labels[s.state] || s.state}</div>
                              </>
                            ) : (
                              hostStateLabel(h.state)
                            )}
                          </td>
                          <td>
                            {s && (
                              <>
                                {[
                                  s.name,
                                  s.product,
                                  s.version,
                                  s.evidence
                                    ?.map((v) => v.id + " " + v.output)
                                    .join(" · "),
                                  s.title,
                                ]
                                  .filter(Boolean)
                                  .join(" · ")}
                                <div>{s.reason}</div>
                                {s.issuer && (
                                  <small>
                                    {s.issuer} · 剩余 {s.certDays} 天
                                  </small>
                                )}
                              </>
                            )}
                          </td>
                          <td>
                            {s?.note}
                            <div>{s?.risk}</div>
                          </td>
                        </tr>
                      ))}
                  </tbody>
                </table>
              </div>
            )}
            {rows.length > 50 && (
              <div className="alpha-controls">
                <button disabled={page === 0} onClick={() => setPage(page - 1)}>
                  上一页
                </button>
                <span>
                  {page + 1} / {Math.ceil(rows.length / 50)}
                </span>
                <button
                  disabled={(page + 1) * 50 >= rows.length}
                  onClick={() => setPage(page + 1)}
                >
                  下一页
                </button>
              </div>
            )}
          </>
        ) : (
          <p className="subtle">
            完成一次服务核验、导入 XML
            或选择历史记录后，这里会列出找到的设备和开放端口。
          </p>
        )}
      </section>
    </div>
  );
}

function hostStateLabel(state: string) {
  switch (state) {
    case "up": return "在线";
    case "flapping": return "疑似休眠/抖动";
    case "neighbor": return "仅见 ARP 缓存";
    default: return "无响应";
  }
}
export function matchesHostFilter(h: Host, filter: string) {
  switch (filter) {
    case "全部": return true;
    case "仅在线": return h.state === "up";
    case "有开放端口": return (h.services || []).some((s) => s.state === "open");
    default: return hostStateLabel(h.state) === filter;
  }
}
export function physicalHosts(hosts: Host[]): Host[] {
  return hosts.flatMap(h => {
    if (!h.cameraIdentities?.length) return [h];
    const rows:Host[] = h.cameraIdentities.map(d=>({
      address:h.address,mac:d.mac,name:d.model,vendor:d.vendor,kind:"摄像头 / 录像机",state:"up",
      services:[],camera:d,cameraConflict:true,discovery:(d.protocols||[]).join(" / ")+" 设备发现应答"
    }));
    if (h.services?.length || h.groups?.length || h.route?.length || h.evidence?.length || h.state==="up") {
      rows.push({...h,camera:undefined,cameraIdentities:undefined,mac:undefined,name:"地址应答（设备归属待核对）"});
    }
    return rows;
  });
}
export function HostList({ hosts:source, reportID }: { hosts: Host[]; reportID?:string }) {
  const hosts=useMemo(()=>physicalHosts(source),[source]);
  const arrivals=useScanArrivals(reportID);
  const hostIdentity=(h:Host)=>({ip:h.address,mac:h.mac||h.camera?.mac,serial:h.camera?.serial});
  const hostKey=(h:Host)=>rowKey(hostIdentity(h));
  const conflicts=conflictingIPs(hosts.map(hostIdentity));

  const [page, setPage] = useState(0),
    [expanded, setExpanded] = useState("");
  useEffect(() => {
    setPage(0);
    setExpanded("");
  }, [hosts]);
  const [filter, choose] = useState("仅在线");

  const metadata=(h:Host)=>h.camera||{ip:h.address,vendor:h.vendor};
  const cameraFilter=useCameraFilter(hosts.map(metadata));
  const filtered = hosts.filter((h) => matchesHostFilter(h, filter)&&cameraFilter.matches(metadata(h))&&arrivals.matches(hostIdentity(h)));
  const picker = useDevicePicker(filtered.map(h => ({ip:h.address,mac:h.mac||h.camera?.mac,vendor:h.camera?.vendor||h.vendor,name:h.name,details:h.camera,conflict:h.cameraConflict,hints:[h.kind,...(h.camera?.protocols||[]),...(h.services || []).filter(s => s.state === "open").map(s => s.port === 554 ? "RTSP" : "")].join(" ")})),conflicts,reportID);
  const visibleHosts = picker.cameraOnly ? filtered.filter(h => picker.allowed.has(hostKey(h))) : filtered;
  useEffect(() => setPage(0),[picker.cameraOnly,cameraFilter.vendor,cameraFilter.state,arrivals.only]);
  return (
    <div className="live-hosts">
      {["仅在线", "有开放端口", "疑似休眠/抖动", "仅见 ARP 缓存", "无响应", "全部"].map((k) => (
        <button
          key={k}
          aria-pressed={filter === k}
          onClick={() => {
            choose(k);
            setPage(0);
          }}
        >
          {k}（{hosts.filter((h) => matchesHostFilter(h, k)).length}）
        </button>
      ))}
      {arrivals.controls}{cameraFilter.controls}{picker.controls}
      <CameraTable devices={visibleHosts.slice(page*40,page*40+40).flatMap(h=>h.camera?[h.camera]:[])}/>
      {visibleHosts.slice(page * 40, page * 40 + 40).map((h) => (
        <details
          key={hostKey(h)}
          open={expanded === hostKey(h)}
          onToggle={(e) => {
            if (e.currentTarget.open) setExpanded(hostKey(h));
            else setExpanded((old) => (old === hostKey(h) ? "" : old));
          }}
        >
          <summary>
            {picker.checkbox({ip:h.address,mac:h.mac,details:h.camera})} <strong>{h.address}</strong>
            {arrivals.label(hostIdentity(h)) && <strong className="arrival-label">{arrivals.label(hostIdentity(h))}</strong>}
            {h.cameraConflict && <strong className="ip-conflict">同 IP · {h.mac || "身份待核对"} {h.camera?.serial}</strong>} ·{" "}
            {hostStateLabel(h.state)} ·{" "}
            {h.kind && (
              <RoleBadge value={[h.kind, h.name, h.vendor].join(" ")} />
            )}{" "}
            {h.vendor} {h.kind === "网关 / 路由器" ? "" : h.kind} {h.name !== h.address ? h.name : ""} ·{" "}
            {(h.services || [])
              .filter((s) => s.state === "open")
              .map((s) => s.port)
              .join("、") || (h.cameraConflict && h.camera ? "端口归属待核对" : "未发现开放端口")}
            <DeviceIdentity device={hostFields(h)}/>
          </summary>
          {expanded === hostKey(h) && (
            <>
              <p className="subtle">
                {h.discovery} {h.mac} {h.os}{" "}
                {h.evidence?.map((v) => v.id + " " + v.output).join(" · ")}{" "}
                {h.route
                  ?.map((v) => v.ttl + " " + v.ip + " " + v.rtt + " ms")
                  .join(" → ")}
              </p>
              <button type="button" onClick={() => void ClipboardSetText(identitySummary(h.address,hostFields(h)))}>复制设备摘要</button>
              {h.cameraConflict && h.camera ? <p>端口归属待核对</p> : <HostPorts host={h} />}
            </>
          )}
        </details>
      ))}
      {visibleHosts.length > 40 && (
        <Pager
          page={page}
          count={visibleHosts.length}
          size={40}
          setPage={setPage}
        />
      )}
    </div>
  );
}
function Pager({
  page,
  count,
  size,
  setPage,
}: {
  page: number;
  count: number;
  size: number;
  setPage: (v: number) => void;
}) {
  return (
    <div className="alpha-controls">
      <button disabled={page === 0} onClick={() => setPage(page - 1)}>
        上一页
      </button>
      <span>
        {page + 1} / {Math.ceil(count / size)}
      </span>
      <button
        disabled={(page + 1) * size >= count}
        onClick={() => setPage(page + 1)}
      >
        下一页
      </button>
    </div>
  );
}
function HostPorts({ host: h }: { host: Host }) {
  const [page, setPage] = useState(0);
  if (!h.services?.length && !h.groups?.length)
    return <p className="subtle">无服务端口记录</p>;
  return (
    <div className="table-scroll">
      <table>
        <thead>
          <tr>
            <th>端口</th>
            <th>状态</th>
            <th>判断依据</th>
            <th>用途与风险</th>
          </tr>
        </thead>
        <tbody>
          {h.services.slice(page * 100, page * 100 + 100).map((s) => (
            <tr key={s.port + "/" + s.protocol}>
              <td>
                {s.port}/{s.protocol}
              </td>
              <td>{labels[s.state] || s.state}</td>
              <td>
                {[
                  s.reason,
                  s.product,
                  s.version,
                  s.evidence?.map((v) => v.id + " " + v.output).join(" · "),
                  s.title,
                  s.issuer,
                  s.certDays != null ? "证书剩余 " + s.certDays + " 天" : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </td>
              <td>
                {s.note} {s.risk}
              </td>
            </tr>
          ))}
          {h.groups?.map((g) => (
            <tr key={g.protocol + g.state + g.reason}>
              <td>
                {g.ports}/{g.protocol}
              </td>
              <td>{labels[g.state] || g.state}</td>
              <td>{g.reason}</td>
              <td>{g.count} 个端口</td>
            </tr>
          ))}
        </tbody>
      </table>
      {h.services.length > 100 && (
        <Pager
          page={page}
          count={h.services.length}
          size={100}
          setPage={setPage}
        />
      )}
    </div>
  );
}


function hostFields(h:Host) {
  const observed=h.cameraConflict ? undefined : h.camera;
  return {kind:h.kind,model:h.model || observed?.model,serial:h.serial || observed?.serial,mac:h.mac || observed?.mac,vendor:h.vendor || observed?.vendor};
}
