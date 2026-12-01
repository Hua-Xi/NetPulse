import { useEffect, useState } from "react";
import { native, request } from "./api";
import type { Adapter } from "./types";
import { Card, Field, Notice, useJob } from "./ui";

type Status = { available: boolean; enabled: boolean };
type Hop = { ttl: number; address: string; sent: number; received: number; averageMs: number };
type Report = {
  detail?: string; data?: string; clipped?: boolean; frames?: number; bytes?: number;
  offers?: { server: string; address: string }[];
  neighbors?: { ip: string; mac: string; vlan: number }[];
  alerts?: string[];
};

export default function RootPanel({adapter, masked}: {adapter?: Adapter; masked: boolean}) {
  const [state, setState] = useState<Status>();
  const [action, setAction] = useState("dhcp");
  const [target, setTarget] = useState("");
  const [file, setFile] = useState("");
  const [name, setName] = useState("");
  const [mode, setMode] = useState("download");
  const [capture, setCapture] = useState(false);
  const [report, setReport] = useState<Report>();
  const [hops, setHops] = useState<Hop[]>();
  const statusJob = useJob();
  const probeJob = useJob();

  useEffect(() => {
    void statusJob.run(async () => setState(await request<Status>("root/status")));
    const pick = (ev: Event) => setFile(String((ev as CustomEvent).detail));
    window.addEventListener("netpulse-link-pick", pick);
    return () => window.removeEventListener("netpulse-link-pick", pick);
  }, []);

  async function run() {
    if (!adapter) throw Error("请先选择现场网卡。");
    setReport(undefined);
    setHops(undefined);
    const result = await request<Report|Hop[]>("root/run", {
      action, adapter: adapter.name, source: adapter.ip, target: target.trim(), seconds: action === "tftp" ? 120 : 6,
      sweeps: 3, maxHops: 20, capture: capture && !masked && (action === "radar" || action === "l2scan"), name: name.trim(),
      data: action === "tftp" && mode === "download" ? file : undefined
    });
    if (Array.isArray(result)) setHops(result);
    else setReport(result);
  }

  return <Card title="设置 · Root 增强">
    <p>默认关闭；每次启动由你开启。已 Root 的设备会弹出 su 授权请求。</p>
    <button aria-pressed={!!state?.enabled} disabled={!state?.available || statusJob.busy}
      onClick={() => void statusJob.run(async () => {
        const next = await request<Status>("root/toggle", {enabled: !state?.enabled});
        setState(next);
        if (!next.enabled) { setReport(undefined); setHops(undefined); }
      })}>{state?.enabled ? "关闭 Root 增强" : "开启 Root 增强"}</button>
    {state && !state.available && <Notice>当前设备没有可用的 su。普通诊断照常使用。</Notice>}
    {state?.enabled && <>
      <Field label="现场网卡"><input readOnly value={adapter ? adapter.name + " · " + (masked ? "已打码" : adapter.ip) : "请在快诊选择网卡"}/></Field>
      <Field label="增强工具"><select value={action} onChange={event => { setAction(event.target.value); setReport(undefined); setHops(undefined); }} disabled={probeJob.busy}>
        <option value="dhcp">DHCP 服务器核对 · UDP 68</option>
        <option value="radar">二层雷达 · ARP 与环路</option>
        <option value="l2scan">二层盲扫 · 现场 ARP</option>
        <option value="mtr">IPv4 ICMP MTR</option>
        <option value="tftp">交换机 TFTP · UDP 69</option>
      </select></Field>
      {(action === "mtr" || action === "tftp") && <Field label={action === "tftp" ? "指定交换机 IPv4" : "目的 IPv4"}>
        <input value={target} onChange={event => setTarget(event.target.value)} />
      </Field>}
      {!masked && (action === "radar" || action === "l2scan") && <label><input type="checkbox" checked={capture}
        onChange={event => setCapture(event.target.checked)}/> 同时保留本次 PCAPNG</label>}
      {action === "tftp" && <>
        <Field label="传输方向"><select value={mode} onChange={event => setMode(event.target.value)}>
          <option value="download">给交换机下发文件</option><option value="upload">收取交换机导出的文件</option>
        </select></Field>
        <Field label="交换机请求使用的文件名"><input value={name} onChange={event => setName(event.target.value)} placeholder="firmware.bin"/></Field>
        {mode === "download" && <button disabled={masked || probeJob.busy} onClick={() => native().pickLinkDocument?.()}>
          {file ? "文件已选 · 重新选择" : "选择要提供的文件"}</button>}
      </>}
      <button disabled={probeJob.busy || !adapter || (action === "tftp" && (masked || !target || !name || (mode === "download" && !file)))}
        onClick={() => void probeJob.run(run)}>{probeJob.busy ? "等待现场结果…" : action === "tftp" ? "监听一次 TFTP 传输" : "开始检测"}</button>
      {hops && <ol>{hops.map(hop => <li key={hop.ttl}>{masked ? "已打码" : hop.address || "*"} · {hop.received}/{hop.sent}
        {hop.received > 0 && " · " + hop.averageMs.toFixed(1) + " ms"}</li>)}</ol>}
      {report && <>
        <p>{report.detail}{report.frames != null && "观察到 " + report.frames + " 帧。"}{report.bytes != null && "TFTP 已传输 " + report.bytes + " 字节。"}</p>
        {report.offers && <p>收到 {report.offers.length} 条去重 Offer{!masked && report.offers.map(offer => " · " + offer.server).join("")}</p>}
        {report.alerts?.length ? <ul>{report.alerts.map((alert,i) => <li key={i}>{masked ? "已打码的二层告警" : alert}</li>)}</ul> : null}
        {report.neighbors?.length ? <details><summary>发现 {report.neighbors.length} 个二层地址</summary>
          {!masked && <ul>{report.neighbors.map(n => <li key={n.ip + "/" + n.vlan}>{n.ip} · {n.mac} · VLAN {n.vlan}</li>)}</ul>}</details> : null}
        {report.clipped && <Notice>抓包达到 2 MiB，已保留开头数据包。</Notice>}
        {!masked && report.data && <button onClick={() => native().saveFieldDocument?.(action === "tftp" ? "tftp" : "pcapng", report.data!, false)}>
          {action === "tftp" ? "保存收到的文件" : "保存 PCAPNG"}</button>}
      </>}
    </>}
    <Notice>{statusJob.error || probeJob.error}</Notice>
  </Card>;
}
