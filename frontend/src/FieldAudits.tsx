import {PortLights} from "./SwitchPanels";
import { usePageEvidence } from "./evidence";
import { useEffect, useRef, useState } from "react";
import {
  FieldOptions,
  RunRadar,
  RunSNMP,
  StopFieldAudit,
} from "../wailsjs/go/main/App";
import { presentedText } from "./sharePrivacy";
import "./field-audits.css";
type Radar = Awaited<ReturnType<typeof RunRadar>>;
type Audit = Awaited<ReturnType<typeof RunSNMP>>;
type Options = Awaited<ReturnType<typeof FieldOptions>>;
export function radarBrief(r: Radar) {
  return [
    "● 二层雷达 · " +
      (r.state === "complete"
        ? r.seconds + " 秒 / " + r.frames + " 帧"
        : r.detail),
    ...(r.alerts || []).slice(0, 2),
    r.state === "complete"
      ? "广播 " +
        r.broadcastPps +
        " PPS · ARP " +
        r.arpPps +
        " PPS · DHCP 源 " +
        (r.offers?.length || 0) +
        " 个"
      : "",
  ]
    .filter(Boolean)
    .join("\n");
}
export function switchBrief(r: Audit) {
  return [
    "● 交换机 " + r.target + " · " + r.ports.length + " 个端口",
    "异常端口 " +
      r.ports.filter((p) => p.flags?.length || p.faults?.length).length +
      " 个 · " +
      (r.alerts?.[0] || "未见聚合偏斜证据"),
    "CPU " +
      (r.cpu?.length
        ? Math.max(...r.cpu.map((s) => s.percent)) + "%"
        : "未开放") +
      " · " +
      (r.optics?.length
        ? "弱光 " + r.optics.filter((s) => s.weak).length + " 项"
        : r.ddm),
  ].join("\n");
}
function Copy({ text }: { text: string }) {
  const [state, set] = useState("");
  return (
    <>
      <button
        onClick={() =>
          void navigator.clipboard
            .writeText(presentedText(text))
            .then(() => set("已复制"))
            .catch(() => set("复制失败"))
        }
      >
        复制微信群聊简报
      </button>
      <span role="status">{state}</span>
    </>
  );
}
function Table({
  headers,
  rows,
  empty = "本次未观察到记录",
}: {
  headers: string[];
  rows: (string | number)[][];
  empty?: string;
}) {
  if (!rows.length) return empty ? <p>{empty}</p> : null;
  return (
    <div className="audit-scroll">
      <table>
        <thead>
          <tr>
            {headers.map((h) => (
              <th key={h}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {row.map((v, j) => (
                <td key={j}>{v}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
export function FieldAudit({
  mode,
  command,
}: {
  mode: "radar" | "snmp";
  command: (s: string) => void;
}) {
  const [opts, options] = useState<Options>(),
    [idx, choose] = useState(0),
    [seconds, duration] = useState(5),
    [dhcp, discover] = useState(false),
    [target, setTarget] = useState(""),
    [key, secret] = useState("");
  const [radar, setRadar] = useState<Radar>(),
    [audit, setAudit] = useState<Audit>(),
    [busy, lock] = useState(false),
    [err, error] = useState("");
  usePageEvidence(mode, radar || audit);
  useEffect(() => {
    const safe = /^[a-f0-9:.%]+$/i.test(target.trim())
      ? target.trim()
      : "<管理IP>";
    command(
      mode === "radar"
        ? "netpulse-cli radar -interface " +
            (idx || "<编号>") +
            " -seconds " +
            seconds +
            (dhcp ? " -dhcp" : "")
        : "netpulse-cli snmp -target " + safe,
    );
  }, [mode, command, idx, seconds, dhcp, target]);
  const active = useRef(false);
  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    if (mode === "radar")
      FieldOptions()
        .then((o) => {
          if (live.current) {
            options(o);
            choose(o.adapters?.[0]?.index || 0);
          }
        })
        .catch((e) => error(String(e)));
    return () => {
      live.current = false;
      if (active.current) void StopFieldAudit(mode);
    };
  }, [mode]);
  async function run() {
    if (active.current) return;
    active.current = true;
    lock(true);
    error("");
    setRadar(undefined);
    setAudit(undefined);
    try {
      if (mode === "radar") {
        const r = await RunRadar(idx, seconds, dhcp);
        if (live.current) setRadar(r);
      } else {
        const request = RunSNMP(target.trim(), key);
        secret("");
        const r = await request;
        if (live.current) setAudit(r);
      }
    } catch (e) {
      if (live.current) error(String(e));
    } finally {
      active.current = false;
      if (live.current) lock(false);
    }
  }
  const missing = mode === "radar" && opts && !opts.npcap;
  const faults =
    audit?.ports
      .flatMap((p) =>
        (p.faults || []).map((f) => ({ p: p.name || p.index, ...f })),
      )
      .sort((a, b) => (b.growth || 0) - (a.growth || 0) || b.count - a.count) ||
    [];
  return (
    <section className="rel panel audit-page">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void run();
        }}
      >
        <fieldset disabled={busy}>
          {mode === "radar" ? (
            <>
              <label>
                监听网卡
                <select value={idx} onChange={(e) => choose(+e.target.value)}>
                  {opts?.adapters?.map((a) => (
                    <option key={a.index} value={a.index}>
                      {a.name}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                采集秒数
                <input
                  type="number"
                  min="1"
                  max="30"
                  required
                  value={seconds}
                  onChange={(e) => duration(+e.target.value)}
                />
              </label>
              <label>
                <input
                  type="checkbox"
                  checked={dhcp}
                  onChange={(e) => discover(e.target.checked)}
                />
                发送一次 DHCP Discover
              </label>
            </>
          ) : (
            <>
              <label>
                交换机管理 IP
                <input
                  required
                  value={target}
                  onChange={(e) => setTarget(e.target.value)}
                />
              </label>
              <label>
                只读团体名（问网管要的 SNMP 只读密码，默认一般填 public）
                <input
                  type="password"
                  autoComplete="off"
                  value={key}
                  placeholder="已保存凭据或 public"
                  onChange={(e) => secret(e.target.value)}
                />
              </label>
            </>
          )}
          <button
            className="primary"
            disabled={mode === "radar" ? !!missing || !idx : !target.trim()}
          >
            {mode === "radar" ? "开始采集" : "读取交换机"}
          </button>
        </fieldset>
        {busy && (
          <button type="button" onClick={() => void StopFieldAudit(mode)}>
            停止体检
          </button>
        )}
      </form>
      {missing && <p role="status">未安装 Npcap，当前无法采集二层证据。</p>}
      {busy && (
        <p role="status">
          {mode === "radar"
            ? "正在采集本口可见报文…"
            : "正在读取接口、两次采样计数并检查传感器…"}
        </p>
      )}
      {err && <p role="alert">{err}</p>}
      {radar && (
        <>
          <p className="overview-bar">
            {radar.state === "complete"
              ? "已采集 " + radar.frames + " 帧 · " + radar.seconds + " 秒"
              : radar.detail}
          </p>
          {radar.state === "complete" && (
            <>
              <div className="audit-badges">
                {[
                  ["广播 PPS", radar.broadcastPps],
                  ["组播 PPS", radar.multicastPps],
                  ["ARP 请求 PPS", radar.arpPps],
                  ["重复帧 PPS", radar.duplicatePps],
                  ["非本机单播视频 Mbps", radar.videoMbps],
                  ["组播视频 Mbps", radar.multicastVideoMbps],
                ].map(([k, v]) => (
                  <span key={k}>
                    {k} <b>{v}</b>
                  </span>
                ))}
              </div>
              {(radar.alerts || []).map((a) => (
                <p
                  className={
                    a.startsWith("黄牌") ? "audit-warn" : "audit-alert"
                  }
                  key={a}
                >
                  {a}
                </p>
              ))}
              <h3>流量最多的源 MAC</h3>
              <Table
                headers={["MAC", "厂商", "帧数"]}
                rows={(radar.top || []).map((s) => [
                  s.mac,
                  s.vendor || "未知",
                  s.frames,
                ])}
              />
              <h3>STP 变更</h3>
              <Table
                headers={[
                  "事件",
                  "桥 MAC",
                  "厂商",
                  "原根桥",
                  "当前根桥",
                  "VLAN",
                ]}
                rows={(radar.bridges || []).map((b) => [
                  b.event,
                  b.mac,
                  b.vendor,
                  b.previous,
                  b.root,
                  b.vlan,
                ])}
              />
              <h3>DHCP Offer</h3>
              <Table
                headers={[
                  "服务器",
                  "源 MAC",
                  "厂商",
                  "提供地址",
                  "网段",
                  "网关",
                  "中继",
                ]}
                rows={(radar.offers || []).map((o) => [
                  o.server,
                  o.mac,
                  o.vendor,
                  o.address,
                  o.subnet,
                  o.gateway,
                  o.relay,
                ])}
              />
            </>
          )}
          <Copy text={radarBrief(radar)} />
        </>
      )}
      {audit && (
        <>
          <p className="overview-bar">
            {audit.target} · {audit.ports.length} 个接口
          </p>
          {(audit.alerts || []).map((a) => (
            <p
              className={a.startsWith("黄牌") ? "audit-warn" : "audit-alert"}
              key={a}
            >
              {a}
            </p>
          ))}
          <PortLights audit={audit}/><h3>端口利用率与协商</h3>
          {audit.ports.length ? (
            <div className="audit-scroll">
              <table>
                <thead>
                  <tr>
                    {[
                      "端口",
                      "状态",
                      "协商 Mbps",
                      "收 / 发 Mbps",
                      "利用率",
                      "提示",
                    ].map((s) => (
                      <th key={s}>{s}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {audit.ports.map((p) => (
                    <tr
                      key={p.index}
                      className={p.flags?.length ? "audit-alert" : ""}
                    >
                      <td>{p.name || "接口"} <small>ifIndex {p.index}</small></td>
                      <td>{p.up ? "Up" : "Down"}</td>
                      <td>{p.speed || "未知"}</td>
                      <td>
                        {p.inMbps ?? "—"} / {p.outMbps ?? "—"}
                      </td>
                      <td>
                        {p.utilization != null ? p.utilization + "%" : "—"}
                      </td>
                      <td>{p.flags?.join(" · ")}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <p>设备未返回接口记录</p>
          )}
          <h3>PoE 端口供电与整机预算</h3>
          {audit.poe?.budgets?.map(g=><div key={g.group}><b>电源组 {g.group}</b> · {g.usedW??"—"} / {g.capacityW??"—"} W {g.percent!=null&&<><progress max={100} value={g.percent}/> {g.percent}%</>}</div>)}
          <Table headers={["供电组 / 端口","供电状态","等级","单口实测功率"]} rows={(audit.poe?.ports||[]).map(p=>[p.group+" / "+p.port,({Delivering:"供电中",Searching:"寻找受电设备",Fault:"供电故障",Disabled:"已关闭",Testing:"测试中"} as Record<string,string>)[p.state]||"未知",p.class==null?"未提供":"Class "+p.class,p.watts==null?p.note||"未开放单口实测瓦数":p.watts+" W"])} empty="未读到 PoE 端口"/>
          {audit.poe?.note&&<p>{audit.poe.note}</p>}
          <h3>错包与丢包榜</h3>
          <Table
            headers={["端口", "指标", "累计", "本轮新增"]}
            rows={faults.map((f) => [f.p, f.name, f.count, f.growth ?? "未知"])}
          />
          <h3>光模块</h3>
          <p>{audit.ddm}</p>
          <Table
            empty=""
            headers={["实体 / 接口索引", "方向", "功率 dBm", "筛查"]}
            rows={(audit.optics || []).map((s) => [
              s.index,
              s.direction,
              s.dbm,
              s.weak ? "弱光告警" : "—",
            ])}
          />
          <h3>CPU 负载</h3>
          {!audit.cpu?.length && <p>设备未开放 CPU 指标</p>}
          <Table
            empty=""
            headers={["处理器 / 实体", "负载", "等级"]}
            rows={(audit.cpu || []).map((c) => [
              c.index,
              c.percent + "%",
              c.level,
            ])}
          />
          <Copy text={switchBrief(audit)} />
        </>
      )}
    </section>
  );
}
