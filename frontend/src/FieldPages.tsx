import { AskAIButton } from "./aiHandoff";
import { conflictingIPs, rowKey, useScanArrivals } from "./scanArrivals";
import { RosterPanel } from "./RosterPanel";
import { useDevicePicker } from "./DeviceSelection";
import {cameraColumns,useCameraFilter,type CameraDetails} from "./CameraFields";
import { usePageEvidence } from "./evidence";
import { estimateScan } from "./estimate";
import { RoleBadge } from "./CanvasTools";
import { useEffect, useState } from "react";
export type Prefill = { ip: string; index: number; prefix: number };
type Device = CameraDetails & {
  kind?:string;
  gateway?: boolean;
  hits?: number;
  ip: string;
  mac: string;
  linkIPv6?: string;
  vendor: string;
  model: string;
  mask: string;
  activation: string;
  urls?: string[];
  protocols: string[];
  sameSubnet: boolean;
  interface: number;
  port: string;
};
type Result = {
  batchID?: string;
  batchScope?: string;
  currentDevices?: Device[];
  rounds: number;
  index: number;
  at: string;
  devices: Device[];
  warnings: string[];
  networks: string[];
};
type Options = {
  nmap: boolean;
  npcap: boolean;
  adapters: { index: number; name: string; prefixes: string[] }[];
};
type Change = { kind: string; ip: string; detail: string; alert: boolean };
type Diff = { before: string; after: string; at: string; changes: Change[] };
type Asset = {
  key: string;
  name: string;
  area: string;
  tags: string;
  trusted: boolean;
  seen: string;
  last: {
    address: string;
    mac: string;
    vendor: string;
    name: string;
    kind: string;
  };
};
type Plan = {
  name: string;
  minutes: number;
  targets: string;
  ports: string;
  preset: string;
  enabled: boolean;
};
type Log = { at: string; plan: string; report: string; message: string };
type API = {
  FieldOptions(): Promise<Options>;
  Discover(c: {
    index: number;
    rounds?: number;
    seconds: number;
    passive: boolean;
    neighbors?: boolean;
  }): Promise<Result>;
  DiscoveryFor(index: number): Promise<Result>;
  ArchiveDiscoveryFor(index: number, at: string): Promise<number>;
  DiscoveryLast(): Promise<Result>;
  StopDiscovery(): Promise<void>;
  SelectDiscoveryNIC(index: number): Promise<void>;
  ArchiveDiscovery(at: string): Promise<number>;
  ArchiveScan(id: string): Promise<number>;
  InventoryList(): Promise<Asset[]>;
  InventoryEdit(v: {
    key: string;
    name: string;
    area: string;
    tags: string;
    trusted: boolean;
    rebaseline: boolean;
  }): Promise<void>;
  InventoryDelete(key: string): Promise<void>;
  InventoryDiff(before: string, after: string): Promise<Diff>;
  InspectionPlans(): Promise<Plan[]>;
  SaveInspection(p: Plan): Promise<void>;
  DeleteInspection(name: string): Promise<void>;
  InspectionLogs(): Promise<Log[]>;
  RunNativeScan(c: object, o: object): Promise<string>;
  CancelServiceCheck(): Promise<void>;
};
export const fieldAPI = window.go?.main?.App as unknown as API | undefined;
export function useOptions() {
  const [o, set] = useState<Options>();
  const [error, msg] = useState("");
  useEffect(() => {
    let live = true;
    fieldAPI
      ?.FieldOptions()
      .then((v) => {
        if (live) set(v);
      })
      .catch((e) => {
        if (live) msg(String(e));
      });
    return () => {
      live = false;
    };
  }, []);
  return { o, error };
}
export function NativePanel({
  command,
  select,
}: {
  command: (s: string) => void;
  select: (s: string) => void;
}) {
  const [targets, target] = useState(""),
    [ports, port] = useState("80,443"),
    [type, setType] = useState("connect"),
    [version, setVersion] = useState(false),
    [os, setOS] = useState(false),
    [trace, setTrace] = useState(false),
    [scripts, setScripts] = useState<string[]>([]),
    [busy, working] = useState(false),
    [msg, say] = useState("");
  useEffect(() => {
    if (!targets.trim()) {
      command("填写本机 Nmap 的目标范围");
      return;
    }
    if (
      !/^[a-zA-Z0-9.:/%,\s_-]+$/.test(targets) ||
      targets
        .trim()
        .split(/[\s,]+/)
        .some((t) => t.startsWith("-")) ||
      !/^[0-9,\s-]+$/.test(ports)
    ) {
      command("请检查目标和端口");
      return;
    }
    command(
      [
        "nmap",
        "-n",
        type === "udp" ? "-sU" : "-sT",
        "-p",
        ports,
        version ? "-sV --version-light" : "",
        os ? "-O --osscan-limit" : "",
        trace ? "--traceroute" : "",
        scripts.length ? "--script " + scripts.join(",") : "",
        "-oX -",
        targets
          .trim()
          .split(/[\s,]+/)
          .join(" "),
      ]
        .filter(Boolean)
        .join(" "),
    );
  }, [targets, ports, type, version, os, trace, scripts, command]);
  async function run() {
    if (!fieldAPI) return;
    working(true);
    say("Nmap 正在运行");
    try {
      const id = await fieldAPI.RunNativeScan(
        { targets, ports, preset: "top100", speed: 2 },
        { type, version, os, trace, scripts },
      );
      select(id);
      say("原生扫描已保存");
    } catch (e) {
      say(String(e));
    } finally {
      working(false);
    }
  }
  return (
    <div className="live-scan">
      <fieldset disabled={busy}>
        <label className="alpha-block">
          原生扫描目标
          <textarea
            value={targets}
            onChange={(e) => target(e.target.value)}
            placeholder="IP、域名或网段范围（如 192.168.1.0/24 或 10.10.20.1-50）"
          />
        </label>
        <div className="alpha-controls">
          <label>
            扫描类型
            <select
              value={type}
              onChange={(e) => {
                setType(e.target.value);
                if (e.target.value === "connect") setTrace(false);
              }}
            >
              <option value="connect">TCP Connect (-sT)</option>
              <option value="udp">UDP (-sU)</option>
            </select>
          </label>
          <label>
            端口
            <input value={ports} onChange={(e) => port(e.target.value)} />
          </label>
        </div>
        <div className="alpha-controls">
          <label>
            <input
              type="checkbox"
              checked={version}
              onChange={(e) => setVersion(e.target.checked)}
            />
            服务版本 (-sV)
          </label>
          <label>
            <input
              type="checkbox"
              checked={os}
              onChange={(e) => setOS(e.target.checked)}
            />
            系统识别 (-O)
          </label>
          <label>
            <input
              type="checkbox"
              checked={trace}
              disabled={type === "connect"}
              onChange={(e) => setTrace(e.target.checked)}
            />
            路由追踪
          </label>
        </div>
        <details>
          <summary>资产识别脚本</summary>
          <div className="alpha-controls">
            <button
              type="button"
              onClick={() => setScripts(["http-title", "ssl-cert"])}
            >
              网页与证书组合
            </button>
            <button
              type="button"
              onClick={() => setScripts(["snmp-info", "smb-os-discovery"])}
            >
              网管与系统组合
            </button>
          </div>
          <div className="alpha-controls">
            {["http-title", "ssl-cert", "snmp-info", "smb-os-discovery"].map(
              (id) => (
                <label key={id}>
                  <input
                    type="checkbox"
                    checked={scripts.includes(id)}
                    onChange={(e) =>
                      setScripts(
                        e.target.checked
                          ? [...scripts, id]
                          : scripts.filter((v) => v !== id),
                      )
                    }
                  />
                  {id}
                </label>
              ),
            )}
          </div>
        </details>
      </fieldset>
      <div className="alpha-controls">
        <button
          disabled={!fieldAPI || busy || !targets.trim() || !ports.trim()}
          data-probe-start
          onClick={() => void run()}
        >
          开始原生扫描
        </button>
        <small className="scan-estimate" aria-live="polite">
          {type === "udp"
            ? estimateScan(targets, "", ports, "", false)
                .replace("TCP", "UDP")
                .replace("次握手", "次探测")
            : estimateScan(targets, "", ports, "", false)}
        </small>
        {busy && (
          <button
            data-probe-stop
            onClick={() =>
              void fieldAPI?.CancelServiceCheck().catch((e) => say(String(e)))
            }
          >
            停止原生扫描
          </button>
        )}
      </div>
      <p role="status">{msg}</p>
    </div>
  );
}
function prefix(mask: string) {
  if (!mask) return 0;
  const bits = mask
    .split(".")
    .map((s) => Number(s).toString(2).padStart(8, "0"))
    .join("");
  return /^1+0*$/.test(bits) ? bits.replace(/0/g, "").length : 0;
}
export function DiscoveryPage({
  openCamera, jump,
  command,
}: {
  openCamera?:()=>void;
  jump?: (v: Prefill) => void;
  command: (s: string) => void;
}) {
  const { o, error } = useOptions(),
    [index, choose] = useState(0),
    [passive, setPassive] = useState(false),
    [neighbors, setNeighbors] = useState(false),
    [r, setR] = useState<Result>(),
    [busy, working] = useState(false),
    [seconds, time] = useState(3),
    [rounds, roundCount] = useState(3),
    [msg, say] = useState("");
  const arrivals = useScanArrivals(r?.batchID);
  const conflicts = conflictingIPs(r?.devices || []);
  // The accumulated table remains available. Arrival tags only describe
  // identities in the latest completed batch.
  const filter=useCameraFilter(r?.devices||[]);
  const visible=(r?.devices||[]).filter(d=>filter.matches(d) && arrivals.matches(d));
  const picker = useDevicePicker(visible.map(d => ({ip:d.ip,mac:d.mac,vendor:d.vendor,name:d.model,details:d,hints:(d.protocols || []).join(" ")})),conflicts,index+"/"+(r?.batchScope || ""));
  usePageEvidence("discovery", index);
  useEffect(() => {
    if (o?.adapters.length && !index) choose(o.adapters[0].index);
  }, [o, index]);
  useEffect(() => {
    let live = true;
    if (!index || !fieldAPI) return;
    const read = () => fieldAPI.DiscoveryFor(index);
    setR(undefined);
    const timer = window.setInterval(() => {
      void read()
        .then((v) => {
          if (live && v.at) setR(last=>last?.index===v.index && last.at>v.at ? last : v);
        })
        .catch(() => {});
    }, 2000);
    read()
      .then((v) => {
        if (live && v.at) setR(last=>last?.index===v.index && last.at>v.at ? last : v);
      })
      .catch((e) => say(String(e)));
    return () => {
      live = false;
      clearInterval(timer);
    };
  }, [index]);
  useEffect(() => {
    command(
      index
        ? "netpulse-cli discover -interface " +
            index +
            " -seconds " +
            seconds +
            " -rounds " +
            rounds +
            (passive ? " -passive" : "")
        : "netpulse-cli discover -list",
    );
  }, [index, seconds, rounds, passive, command]);
  async function run() {
    if (!fieldAPI) return;
    working(true);
    say("");
    try {
      setR(
        await fieldAPI.Discover({ index, seconds, rounds, passive, neighbors }),
      );
    } catch (e) {
      say(String(e));
    } finally {
      working(false);
    }
  }
  return (
    <div>
      <div className="alpha-controls">
        <label>
          发现网卡
          <select
            disabled={busy}
            value={index}
            onChange={(e) => choose(+e.target.value)}
          >
            {(o?.adapters || []).map((v) => (
              <option key={v.index} value={v.index}>
                {v.name} · {v.prefixes.join(", ")}
              </option>
            ))}
          </select>
        </label>
        <label>
          每轮秒数
          <input
            type="number"
            min={1}
            max={10}
            value={seconds}
            disabled={busy}
            onChange={(e) => time(+e.target.value)}
          />
        </label>
        <label>
          <input
            type="checkbox"
            checked={neighbors}
            onChange={(e) => setNeighbors(e.target.checked)} disabled={busy}
          />
          同时读取本机 ARP / 网段探活
        </label>
        <label>
          <input
            type="checkbox"
            checked={passive}
            disabled={!o?.npcap || busy}
            onChange={(e) => setPassive(e.target.checked)}
          />
          附加 LLDP / CDP / ARP 监听
        </label>
      </div>
      <label>
        每批轮数{" "}
        <select
          value={rounds}
          disabled={busy}
          onChange={(e) => roundCount(+e.target.value)}
        >
          {[1, 2, 3, 4, 5].map((n) => (
            <option key={n} value={n}>
              {n}
            </option>
          ))}
        </select>
      </label>
      {o && !o.npcap && (
        <p className="subtle">未安装 Npcap，仍可使用五种 UDP 发现协议。</p>
      )}
      <div className="alpha-controls">
        <button
          className="button primary alpha-primary"
          disabled={busy || !index}
          data-probe-start
          onClick={() => void run()}
        >
          {r?.rounds ? "继续补扫（累加合并）" : "在本网卡发现设备"}
        </button>
        <button className="camera-shortcut" onClick={openCamera}>打不开监控画面？去摄像头体检 / 看图</button>
        {busy && (
          <button
            data-probe-stop
            onClick={() => void fieldAPI?.StopDiscovery().catch(() => say("未能确认停止发现，请查看底部任务状态并重试。"))}
          >
            停止发现
          </button>
        )}
        <button
          disabled={busy || !index}
          onClick={() =>
            void fieldAPI
              ?.SelectDiscoveryNIC(index)
              .then(() => say("助手可在选定网卡执行一次 UDP 发现"))
              .catch((e) => say(String(e)))
          }
        >
          选定此网卡供 AI 发现
        </button>
        <button
          disabled={busy || !r?.devices?.length}
          onClick={() =>
            void fieldAPI
              ?.ArchiveDiscoveryFor(index, r!.at)
              .then((n) => say("已归档 " + n + " 台设备"))
              .catch((e) => say(String(e)))
          }
        >
          将本批设备归档
        </button>
      </div>
      <p role="status">
        {error || msg || (busy ? "正在等待局域网设备应答" : "")}
      </p>
      {r && (
        <>
          <p>
            {new Date(r.at).toLocaleTimeString()} · {r.batchID && <>本批观测 {r.currentDevices?.length || 0} 台 · </>}
            累计 {r.devices?.length || 0} 台设备的证据
          </p>
          <AskAIButton moduleName="工程宝设备发现" summaryText={[
            "设备证据 "+(r.devices?.length||0)+" 台 · 本批 "+(r.currentDevices?.length||0)+" 台",
            "观测到其他网段 "+(r.networks?.length||0)+" 个 · 告警 "+(r.warnings?.length||0)+" 条",
          ].join("\n")}/>
          {r.warnings?.map((v, i) => (
            <p className="asset-note" key={i}>
              {v}
            </p>
          ))}
          {r.networks?.length > 0 && (
            <p>非本机网段的观测地址（按 /24 汇总） · {r.networks.join("、")}</p>
          )}
          {r.currentDevices && <RosterPanel key={r.index} observedAt={r.at} devices={r.currentDevices} />}
          {arrivals.controls}{filter.controls}{picker.controls}
          <div className="table-scroll device-columns discovery-device-table">
            <table>
              <thead>
                <tr>
                  <th>选择</th><th>地址与网段</th>
                  <th>厂商 / 型号</th>
                  {cameraColumns({ip:""}).filter(([k])=>!["IP","MAC","型号","子网掩码"].includes(k!)).map(([k])=><th key={k} className={k==="序列号"?"discovery-serial":undefined}>{k}</th>)}
                  <th>命中稳定度</th>
                  <th>发现依据</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {visible.filter(d => !picker.cameraOnly || picker.allowed.has(rowKey(d))).map(d => (
                  <tr key={rowKey(d)}><td>{picker.checkbox({ip:d.ip,mac:d.mac,details:d})}</td>
                    <td>
                      {d.ip || "未公布管理 IP"} {d.mask}
                      {arrivals.label(d) && <strong className="arrival-label">{arrivals.label(d)}</strong>}
                      {conflicts.has(d.ip) && <strong className="ip-conflict">同 IP · 身份冲突</strong>}
                      <div>{d.mac || "MAC 未获取"}</div>
                      {d.linkIPv6&&<small>{d.ip===d.linkIPv6?"IPv4 可能不在当前网段，已通过 IPv6 链路本地发现":"IPv6 链路本地 · "+d.linkIPv6}</small>}
                      {d.ip &&
                        (d.sameSubnet ? "与所选网卡同网段" : "非本机网段")}
                    </td>
                    <td>
                      <RoleBadge
                        value={[
                          d.gateway ? "网关" : "",
                          d.vendor,
                          d.model,
                          ...d.protocols,
                        ].join(" ")}
                      />{" "}
                      <span className="discovery-model">{d.model || "型号未上报"}</span>
                      <small className="discovery-vendor">{d.vendor || "厂商未识别"}</small>
                    </td>
                    {cameraColumns(d).filter(([k])=>!["IP","MAC","型号","子网掩码"].includes(k!)).map(([k,v])=><td key={k} className={k==="序列号"?"camera-serial discovery-serial":undefined}>{v || (k==="序列号" ? "未上报" : k==="设备类型" ? "未识别" : "—")}</td>)}
                    <td>
                      {d.hits || 1}/{r.rounds || 1}{" "}
                      {(d.hits || 1) === (r.rounds || 1)
                        ? "稳定"
                        : "偶发未响应（可能是手机息屏休眠或无线信号弱）"}
                    </td>
                    <td>
                      {d.protocols.join(" / ")} {d.port && "对端端口 " + d.port}
                      <div>{d.urls?.join(" ")}</div>
                    </td>
                    <td>
                      {d.ip && !d.sameSubnet && jump && (
                        <button
                          onClick={() =>
                            jump({
                              ip: d.ip,
                              index: d.interface,
                              prefix: prefix(d.mask),
                            })
                          }
                        >
                          配同网段临时 IP
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
}
