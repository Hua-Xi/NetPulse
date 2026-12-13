import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, normalizeCIDRInput, networkTextInput } from "./networkInput";
import {L3Inventory,type L3API,type L3Device} from "./L3Inventory";
import PowerTimerCard from "./PowerTimerCard";
import { attachAlias, mayAttachAlias, ROOT_ALIAS_CHANGE, useRootAliases } from "./RootAliases";
import { DeviceIdentity } from "./DeviceIdentityView";
import { ScanRoster } from "./ScanRoster";
import {CameraFields} from "./CameraRecovery";
import { useEffect, useRef, useState } from "react";
import { Antenna, LocateFixed, Radio, RefreshCw, Search } from "lucide-react";
import { message, native, request } from "./api";
import { channel, channelCounts, flappingLabel, subnet } from "./field";
import { Card, Field, Metric, Notice, Tabs, time, useJob } from "./ui";
import type { Log } from "./ui";
import type {
  AP,
  Adapter,
  Cell,
  Device,
  Matrix,
  Wifi,
} from "./types";
import "./ipam.css";
import OccupancyCheck from "./OccupancyCheck";
import "./scan.css";
import { deviceKey, ambiguousIdentity, hasIPConflict, normalizedMAC } from "./deviceIdentity";
import { interfaceSubnet, canonicalScope, linkKey, lastObservation, expireObservation, rememberObservation, compareObservations, currentObservation,
  deviceSummary, deviceChecks, online, flapping, type Observation as ScanObservation, type ScanReport } from "./scanObservation";

type Observation = { ap: AP; at: string; roam: boolean };
function WifiPanel({ masked }: { masked: boolean }) {
  const [wifi, setWifi] = useState<Wifi | null>(null),
    [error, setError] = useState(""),
    [band, setBand] = useState(0),
    [log, setLog] = useState<Observation[]>([]);
  const last = useRef<AP | null>(null);
  const read = () => {
    try {
      const w = JSON.parse(native().getWifi()) as Wifi;
      setWifi(w);
      setError("");
      const ap = w.permission ? w.current : null,
        previous = last.current;
      if (
        ap &&
        (!previous || previous.bssid !== ap.bssid || previous.rssi !== ap.rssi)
      ) {
        const roam = !!previous && previous.bssid !== ap.bssid;
        setLog((lines) => [{ ap, at: time(), roam }, ...lines].slice(0, 100));
      }
      last.current = ap;
    } catch (e) {
      setError(message(e));
    }
  };
  useEffect(() => {
    read();
    const handle = window.setInterval(read, 4000);
    window.addEventListener("netpulse-wifi", read);
    return () => {
      clearInterval(handle);
      window.removeEventListener("netpulse-wifi", read);
    };
  }, []);
  function call(fn: () => void) {
    try {
      fn();
      read();
    } catch (e) {
      setError(message(e));
    }
  }
  const bars = channelCounts(wifi?.results || [], band === 1),
    max = Math.max(1, ...bars.map((x) => x.count)),
    connected = wifi?.current;
  return (
    <>
      <Card title="无线信道" extra={<Antenna />}>
        <Tabs labels={["2.4 GHz", "5 GHz"]} value={band} onChange={setBand} />
        <div className="chart">
          {bars.map(({ ch, count }) => (
            <div
              className="bar"
              key={ch}
              aria-label={"信道 " + ch + "，" + count + " 个热点"}
            >
              <small>{count || ""}</small>
              <b style={{ height: Math.max(2, (count / max) * 68) }}></b>
              <code>{ch}</code>
            </div>
          ))}
          {!bars.length && <small>当前频段无可用观测</small>}
        </div>
        <small className="muted">横轴为信道，柱高为该主信道的热点数量。</small>
        {!!bars.length && <AskAIButton moduleName="无线信道扫描" summaryText={[
          "附近接入点 "+(wifi?.results||[]).length+" 个 · 弱信号 "+(wifi?.results||[]).filter(ap=>ap.rssi< -70).length+" 个",
          connected ? "当前 "+connected.rssi+" dBm · 信道 "+(channel(connected.frequency)||"未知") : "",
          ...bars.slice().sort((a,b)=>b.count-a.count).slice(0,10).map(v=>"信道 "+v.ch+" · 同频接入点 "+v.count+" 个"),
        ].filter(Boolean).join("\n")}/>}
        <div className="data-strip">
          <Metric
            label="当前 SSID"
            value={
              connected
                ? masked
                  ? "已打码"
                  : connected.ssid || "隐藏名称"
                : "未连接"
            }
          />
          <Metric
            label="接收信号"
            value={connected ? connected.rssi + " dBm" : "—"}
          />
        </div>
        {connected && (
          <small className="muted">
            {masked ? "BSSID 已打码" : connected.bssid} · 信道{" "}
            {channel(connected.frequency) || "—"} · {connected.frequency} MHz
          </small>
        )}
        {wifi && !wifi.permission && (
          <button
            className="primary"
            onClick={() => call(() => native().requestWifiPermission())}
          >
            <LocateFixed />
            允许位置与附近设备权限
          </button>
        )}
        {wifi && !wifi.locationEnabled && (
          <button onClick={() => call(() => native().openLocationSettings())}>
            开启系统定位服务
          </button>
        )}
        <button
          disabled={!wifi?.permission || !wifi.locationEnabled || !wifi.enabled}
          onClick={() => call(() => native().scanWifi())}
        >
          <RefreshCw size={18} />
          刷新 Wi-Fi 扫描
        </button>
        <small className="muted">
          {masked ? (wifi?.status ? "已读取无线状态" : "") : wifi?.status}
          {wifi?.timestamp
            ? " · " + new Date(wifi.timestamp).toLocaleTimeString()
            : ""}
        </small>
        <Notice>{error && masked ? "读取失败，请检查无线状态。" : error}</Notice>
      </Card>
      <Card title="走动漫游日志" extra={<small>{log.length} 条</small>}>
        {!log.length && (
          <p className="empty">
            连接 Wi-Fi 后，在此页走动可记录 BSSID 与信号变化。
          </p>
        )}
        {log.map((l, i) => (
          <div className="record" key={i}>
            <div>
              <b>
                {l.roam ? "漫游切换" : "信号采样"} · {l.ap.rssi} dBm
              </b>
              <small>{masked ? "BSSID 已打码" : l.ap.bssid}</small>
            </div>
            <code>{l.at}</code>
          </div>
        ))}
      </Card>
    </>
  );
}
type ScannerProps = {
  onPin?: (d:Device) => void;
  masked: boolean; adapter?: Adapter; siteId?: string; log: Log;
  onProbe: (ip: string) => void; onBatch: (devices: Device[]) => void;
  onCameras: (devices: Device[]) => void; onRecovery: (devices: Device[]) => void;
};

export function Scanner({masked, adapter, siteId = "", log, onPin, onProbe, onBatch, onCameras, onRecovery}: ScannerProps) {
  const root = useRootAliases(!masked);
  const aliasJob = useJob();
  const [attached, setAttached] = useState<{key:string; message:string}>();
  const actualSubnet = interfaceSubnet(adapter);
  const defaultTarget = adapter && adapter.prefix >= 22 ? actualSubnet : subnet(adapter?.ip);
  const link = linkKey(siteId, adapter);
  const [cidr, setCidr] = useState(defaultTarget);
  const [result, setResult] = useState<ScanObservation | undefined>(() => lastObservation(siteId));
  const [only, setOnly] = useState(true), [picked, setPicked] = useState<string[]>([]);
  const [notice, setNotice] = useState(""), [detail, setDetail] = useState(""), [copyNote, setCopyNote] = useState("");
  const [copiedKey, setCopiedKey] = useState("");
  const [fresh, setFresh] = useState(false);
  const [onlyArrivals, filterArrivals]=useState(false);
  const [baselineBusy, setBaselineBusy]=useState(false);
  const [baselineNote, sayBaseline]=useState("");
  const [baselineUpdate, setBaselineUpdate]=useState<{receipt?:string;at:string}>();

  const job = useJob();
  const activeLink = useRef(link);
  const generation = useRef(0);
  if (activeLink.current !== link) { activeLink.current = link; generation.current++; }
  useEffect(() => {
    setCidr(defaultTarget); filterArrivals(false); sayBaseline(""); setPicked([]); setFresh(false); setNotice(""); setDetail(""); setCopyNote("");
    return () => { generation.current++; };
  }, [link, defaultTarget]);

  const unsupportedLink = adapter?.transport === "cellular" || adapter?.transport === "vpn";
  const ready = !!(adapter?.name && actualSubnet && adapter.ip !== "0.0.0.0" && !unsupportedLink);
  const wrongLink = result && result.link !== link;
  const wrongScope = result && !result.multicast && result.target !== canonicalScope(normalizeCIDRInput(cidr));
  const historical = !fresh || !!wrongLink || !!wrongScope || job.busy;
  const marked = (result?.devices || []).filter(d => picked.indexOf(deviceKey(d)) >= 0);
  const baselineAt = result && baselineUpdate?.receipt && baselineUpdate.receipt === result.receipt ? baselineUpdate.at : result?.baselineAt;
  const labelFor=(d:Device)=>{
    if (!baselineAt || baselineUpdate?.receipt && baselineUpdate.receipt===result?.receipt) return "";
    return result?.arrivalLabels?.[d.ip+"|"+((!d.macFromNeighbor && normalizedMAC(d.mac)) || (d.serial || "").trim())] || "";
  };
  const canReview=!!result?.receipt && !wrongLink && !wrongScope && !job.busy && !!result && currentObservation(result);
  const visible = (result?.devices || []).filter(d => (!only || online(d) || flapping(d)) && (!onlyArrivals || !baselineAt || labelFor(d)==="刚接入"));
  async function markBaseline(){
    if (!result || !canReview || baselineBusy) return;
    const version=generation.current, receipt=result.receipt;
    setBaselineBusy(true);sayBaseline("");
    try {
      const data=await request<{baselineAt:string}>("survey/baseline",{receipt});
      if(version===generation.current && currentObservation(result)){
        result.baselineAt=data.baselineAt; result.arrivalLabels={};
        setBaselineUpdate({receipt,at:data.baselineAt});filterArrivals(false);
      }
    } catch(e) {if(version===generation.current) sayBaseline(message(e))}
    finally {setBaselineBusy(false)}
  }
  const conflict = marked.some(d => hasIPConflict(d, result!.devices));
  const unresolved = marked.some(d => ambiguousIdentity(d, result!.devices));

  function search(multicast: boolean) {
    if (!ready || !adapter) return;
    const version = generation.current;
    const before = lastObservation(siteId);
    expireObservation(siteId);
    const target = multicast ? actualSubnet : canonicalScope(normalizeCIDRInput(cidr));
    void job.run(async () => {
      setFresh(false); setNotice(""); setDetail(""); setCopyNote("");
      try {
        if (multicast) window.NetPulseNative?.enableDiscovery?.();
        sayBaseline("");
        const body = {adapter: adapter.name, ip: adapter.ip};
        const report = await request<ScanReport>(multicast ? "discover" : "scan", multicast ? body : {...body, cidr: target});
        if (generation.current !== version) return;
        if (report.adapter && report.adapter !== adapter.name || report.ip && report.ip !== adapter.ip)
          throw Error("扫描返回的接口已变化，请选择当前网卡重新扫描。");
        const next: ScanObservation = {
          receipt:report.receipt, baselineAt:report.baselineAt, arrivalLabels:report.arrivalLabels,
          site: siteId, link, adapter: report.adapter || adapter.name, ip: report.ip || adapter.ip,
          target: multicast ? actualSubnet : (report.scope || target), multicast, at: Date.now(),
          devices: report.devices || [], warnings: report.warnings || [],
          completed: report.completed !== false
        };
        next.changes = next.completed ? (compareObservations(before, next) || report.changes) : undefined;
        const noReplies = multicast && !next.devices.length;
        const arrivalCount=Object.values(next.arrivalLabels || {}).filter(v=>v==="刚接入").length;
        const changed = next.baselineAt ? " 相对所记基线，新接入 "+arrivalCount+" 台。" : next.changes ? " 较上次新增 " + next.changes.added + " 台，本轮未发现 " + next.changes.missing + " 台。" : "";
        if (!next.completed || (noReplies && result)) {
          const why = next.completed ? "本轮扫描完成，未收到设备发现应答。" : "本轮扫描未完成。";
          setDetail(next.warnings.join(" / "));
          setNotice(why + (result ? "下方保留上次结果。" : "下方仅列出已取得的结果。") + changed);
          if (!result) setResult(next);
          return;
        }
        rememberObservation(next); setResult(next); setFresh(true);
        setPicked(keys => !before || before.link !== link || before.target !== next.target || before.multicast !== multicast ? [] :
          keys.filter(key => next.devices.some(d => deviceKey(d) === key && online(d))));
        const count = next.devices.filter(online).length;
        const unstable = next.devices.filter(flapping).length;
        const summary = noReplies ? "扫描完成，未收到设备发现应答。" :
          (multicast ? "收到 " + count + " 台设备的发现应答。" + (count && next.devices.every(d => !d.managementCheck) ? "管理端口待核对。" : "") :
           count ? "有 " + count + " 台设备回应扫活。" : "网段扫描完成，未确认有设备回应。") +
          (unstable ? " " + unstable + " 台待复测。" : "");
        setNotice(summary + changed);
        log(multicast ? "协议发现" : "网段扫活", adapter.name + " · " + target + " · " + summary, summary);
      } catch (e) {
        if (generation.current !== version) return;
        const detail = message(e);
        const timeout = /超时|时间到|timeout|deadline/i.test(detail);
        setNotice((timeout ? "本轮扫描超时。" : "本轮扫描失败。") + (result ? "下方保留上次结果。" : ""));
        setDetail(detail);
      }
    });
  }
  function describeScope(name: string, ip: string, target: string) {
    return masked ? "网卡与地址已打码" : [name, ip, target].filter(Boolean).join(" · ");
  }
  function toggle(key: string, selected: boolean) {
    setPicked(keys => selected ? keys.concat(key) : keys.filter(k => k !== key));
  }
  return <>
    <Card title="扫网段找设备" extra={<Radio/>}>
      <div className="scan-scope">
        <b>{!adapter?.name ? "未选择网卡" : unsupportedLink ? "请选择现场 Wi-Fi 或有线网卡" : !ready ? "网卡未取得 IPv4 地址" : "本次使用的网卡"}</b>
        <small>{ready && adapter ? describeScope(adapter.name, adapter.ip, actualSubnet) :
          adapter?.name ? (masked ? "当前网卡" : adapter.name) + (unsupportedLink ? " · 在「现场诊断」切换网卡。" : " · 请检查网线或 Wi-Fi 的地址分配。") :
          "请先连接现场网络，在「现场诊断」选择网卡。"}</small>
      </div>
      <Field label="网段范围（如 192.168.1.0/24 或 10.10.20.1-50）">
        <input {...networkTextInput} value={cidr} type={masked ? "password" : "text"} disabled={job.busy} placeholder="192.168.1.0/24"
          onChange={e => { setCidr(normalizeNetworkInput(e.target.value)); setPicked([]); setCopyNote(""); }}/>
      </Field>
      <div className="buttons">
        <button className="primary" disabled={!ready || job.busy || !normalizeCIDRInput(cidr)} onClick={() => search(false)}>
          <Search size={18}/>扫网段
        </button>
        <button disabled={!ready || job.busy} onClick={() => search(true)}>多协议发现</button>
      </div>
      <Notice>{job.busy ? "正在等待设备响应…" : notice + (!masked && detail ? " " + detail : "")}</Notice>
    </Card>
    {result && <Card title="设备列表" extra={<label className="check">
      <input type="checkbox" checked={only} onChange={e => setOnly(e.target.checked)}/>在线及待复测
    </label>}>
      <div className="scan-scope">
        <b>{wrongLink ? "其他网卡或网络的上次结果" : historical ? "上次或未完成的扫描结果" : "本轮扫描结果"}</b>
        <small>{new Date(result.at).toLocaleString()} · {describeScope(result.adapter, result.ip, result.target)}</small>
        {wrongLink || wrongScope ? <small>当前接口或目标网段已变化，重新扫描后可选择设备。</small> : null}
      </div>
      {result.receipt && <div className="scan-baseline">
        <div className="buttons"><button disabled={!canReview || baselineBusy} onClick={()=>void markBaseline()}>记为当前基线</button>
          <label className="check"><input type="checkbox" checked={!!baselineAt && onlyArrivals} disabled={!baselineAt}
            onChange={e=>filterArrivals(e.target.checked)}/>只看刚接入设备</label></div>
        {baselineAt && <small>基线时间 {new Date(baselineAt).toLocaleString()}</small>}
        <Notice>{baselineNote}</Notice>
      </div>}
      {!historical && result.completed && <AskAIButton moduleName={result.multicast?"多协议设备发现":"网段扫描"}
        summaryText={"设备记录 "+result.devices.length+" 台 · 地址冲突 "+result.devices.filter(d=>hasIPConflict(d,result.devices)).length+
          " 台 · 设备上报的管理端口 "+result.devices.reduce((n,d)=>n+Number(!!d.httpPort)+Number(!!d.sdkPort),0)+" 个 · 告警 "+result.warnings.length+" 条"}/>}
      {result.receipt && <ScanRoster key={result.receipt} observation={result} current={canReview} masked={masked}/>}
      {marked.length > 0 && <div className="buttons">
        <button disabled={historical || conflict || marked.length > 24} onClick={() => onBatch(marked)}>导入长 Ping（{marked.length}/24）</button>
        <button disabled={historical || conflict} onClick={() => onCameras(marked)}>送入监控施工台（{marked.length}）</button>
        {!masked && <button disabled={historical} onClick={() => onRecovery(marked.map(d => ({...d,
          ipConflict: hasIPConflict(d, result.devices), identityAmbiguous: ambiguousIdentity(d, result.devices)})))}>忘记密码向导</button>}
      </div>}
      {conflict && <Notice>所选地址有 IP 冲突。使用忘记密码向导时，请核对设备 MAC 和完整序列号。</Notice>}
      {unresolved && <Notice>所选记录的设备身份仍待核实，请通过多协议发现重新确认。</Notice>}
      {!masked && canReview && marked.length===1 && result.receipt && <PowerTimerCard
        key={JSON.stringify([link,result.receipt,deviceKey(marked[0])])} receipt={result.receipt}
        adapter={adapter?.name || ""} device={marked[0]} conflict={conflict || !!marked[0].identityAmbiguous}/>}
      {visible.map((d, i) => {
        const key = deviceKey(d);
        const collision = hasIPConflict(d, result.devices);
        return <div className="device" key={key}>
          <div className="row">
            <label className="check"><input type="checkbox" disabled={historical||d.ip===d.linkIPv6} checked={picked.indexOf(key) >= 0}
              aria-label={masked ? "选择设备 " + (i + 1) : "选择 " + [d.ip, d.name, d.mac, d.serial].filter(Boolean).join(" · ")}
              onChange={e => toggle(key, e.target.checked)}/><b>{masked ? "设备 " + (i + 1) : d.ip}</b></label>
            <span className={collision || flapping(d) ? "pill pill-warn" : "pill"}>
              {collision ? "IP 冲突" : flapping(d) ? flappingLabel : online(d) ? "在线" : "未确认"}</span>
          </div>
          {labelFor(d) && <strong className="pill">{labelFor(d)}</strong>}
          <small>{[!masked && d.name, !masked && d.vendor, d.method].filter(Boolean).join(" · ") || "未取得设备信息"}</small>
          {!masked && <>
            {collision && (!d.name || !d.mac || !d.serial) && <small>
              {[!d.name && "型号未提供", !d.mac && "MAC 未提供", !d.serial && "序列号未提供"].filter(Boolean).join(" · ")}
            </small>}
            {d.linkPort&&<small>对端接口 · {d.linkPort}</small>}
            {d.linkIPv6&&<small>{d.ip===d.linkIPv6?"IPv4 可能不在当前网段，已通过 IPv6 链路本地发现":"IPv6 链路本地 · "+d.linkIPv6}</small>}
            <DeviceIdentity device={d}/>
            <div className="buttons">
            <details><summary>更多设备字段</summary><CameraFields d={d}/></details>
            {!historical && !collision && !ambiguousIdentity(d,result.devices) && adapter && mayAttachAlias(root,adapter,d.ip) &&
              <button disabled={aliasJob.busy} onClick={() => void aliasJob.run(async () => {
                setAttached({key,message:""});
                await attachAlias(adapter.name,d.ip);
                setAttached({key,message:"辅助地址已挂载，现在可检测连通性或进入监控施工台。"});
                window.dispatchEvent(new Event(ROOT_ALIAS_CHANGE));
              })}>挂同网段 IP</button>}
            {attached?.key===key && <Notice>{aliasJob.error || attached.message}</Notice>}
            {onPin && <button disabled={historical || !online(d) || d.ip===d.linkIPv6} onClick={()=>onPin({...d,ipConflict:collision,identityAmbiguous:ambiguousIdentity(d,result.devices)})}>固定设备</button>}
            <details className="scan-evidence"><summary>检测证据</summary>
              {deviceChecks(result, d).map(([label, value]) => <small key={label}>{label} · {value}</small>)}
            </details>
            <button onClick={() => { setCopiedKey(key); try { native().copyText(deviceSummary(result, d, historical)); setCopyNote("已复制设备摘要。"); }
              catch (e) { setCopyNote(message(e)); } }}>复制设备摘要</button>
            {copiedKey === key && <Notice>{copyNote}</Notice>}
            </div>
            {flapping(d) && <button disabled={historical || collision} onClick={() => onProbe(d.ip)}>复测此地址</button>}
          </>}
        </div>;
      })}
      {!visible.length && <p className="empty">{result.devices.length ? "本轮没有符合筛选条件的设备。" : "本轮没有设备记录。"}</p>}
      {!!result.warnings.length && <Notice>{masked ? "部分接口或协议受限" : result.warnings.join(" / ")}</Notice>}
    </Card>}
  </>;
}
const ipamLabels = { available: "待查占用", occupied: "占用记录", reserved: "预留", local: "本机", gateway: "网关" } as const;
const cellStatus = (cell: Cell) => cell.role || (cell.reserved ? "reserved" : cell.occupied ? "occupied" : "available");

function AddressEditor({
  adapter,siteId,cell,
  masked,
  close,
  save,
}: {
  adapter?:Adapter; siteId?:string; cell: Cell;
  masked: boolean;
  close: () => void;
  save: (cell: Cell) => Promise<void>;
}) {
  const [note, setNote] = useState(cell.note || "");
  const tooLong = new Blob([note]).size > 512;
  const [reserved, setReserved] = useState(cell.reserved);
  const dialog = useRef<HTMLFormElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  const job = useJob();
  useEffect(() => {
    const previous = document.activeElement;
    cancel.current?.focus();
    return () => {
      if (previous instanceof HTMLElement) previous.focus();
    };
  }, []);
  const title = (masked ? "地址已打码" : cell.ip) + " · " + ipamLabels[cellStatus(cell)];
  return (
    <div className="ipam-shade">
      <form
        className="editor ipam-dialog"
        ref={dialog}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onSubmit={(e) => {
          e.preventDefault();
          if (!tooLong) void job.run(() => save({ ...cell, note, reserved }));
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape" && !job.busy) {
            e.preventDefault();
            close();
          }
          if (e.key !== "Tab") return;
          const controls = dialog.current?.querySelectorAll<HTMLElement>(
            "input:not(:disabled), button:not(:disabled)",
          );
          if (!controls?.length) {
            e.preventDefault();
            return;
          }
          const first = controls[0], last = controls[controls.length - 1];
          if (document.activeElement === (e.shiftKey ? first : last)) {
            e.preventDefault();
            (e.shiftKey ? last : first).focus();
          }
        }}
      >
        <h3>{title}</h3>
        {cell.role && <p>这是当前网络的{ipamLabels[cell.role]}地址，请勿分配给其他设备。</p>}
        <OccupancyCheck target={cell.ip} adapter={adapter} site={siteId} masked={masked}/>
        <Field label="地址备注">
          <input
            type={masked ? "password" : "text"}
            maxLength={512}
            value={note}
            disabled={job.busy}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
        <label className="check">
          <input
            type="checkbox"
            checked={reserved}
            disabled={job.busy}
            onChange={(e) => setReserved(e.target.checked)}
          />
          预留地址
        </label>
        <Notice>
          {tooLong ? "备注超过 512 字节，请缩短后保存。" : job.error && masked ? "保存失败，请检查备注后重试。" : job.error}
        </Notice>
        <div className="buttons">
          <button ref={cancel} type="button" disabled={job.busy} onClick={close}>
            取消
          </button>
          <button className="primary" type="submit" disabled={job.busy || tooLong}>
            {job.busy ? "正在保存…" : "保存"}
          </button>
        </div>
      </form>
    </div>
  );
}

function IPAM({ masked, adapter, siteId }: { masked: boolean; adapter?: Adapter; siteId?:string }) {
  const [cidr, setCidr] = useState(subnet(adapter?.ip)),
    [matrix, setMatrix] = useState<Matrix | null>(null),
    [selected, setSelected] = useState<Cell | null>(null),
    [scanNotice, setScanNotice] = useState("");
  const job = useJob();
  const scanRequest = useRef<XMLHttpRequest | null>(null);
  const ready = !!(adapter?.name && interfaceSubnet(adapter) && adapter.ip !== "0.0.0.0"
    && adapter.transport !== "vpn" && adapter.transport !== "cellular");
  useEffect(() => () => scanRequest.current?.abort(), []);
  async function refresh(scope: string) {
    const data = await request<Matrix>("ipam?cidr=" + encodeURIComponent(scope));
    // The Android snapshot can arrive before the core has refreshed its links.
    for (const cell of data.cells) {
      if (cell.ip === adapter?.ip) cell.role = "local";
      else if (!cell.role && cell.ip === adapter?.gateway) cell.role = "gateway";
      if (cell.role) cell.occupied = true;
    }
    data.used = data.cells.filter(c => c.occupied || c.reserved).length;
    data.warning = data.used * 100 >= 254 * 85;
    setMatrix(data);
  }
  function readRecords() {
    void job.run(async () => {
      setScanNotice("");
      setMatrix(null);
      await refresh(normalizeCIDRInput(cidr));
      setScanNotice("已重读本机现场记录，未发起扫描。");
    });
  }
  function scan() {
    if (!ready || !adapter) return;
    void job.run(async () => {
      const scope = normalizeCIDRInput(cidr);
      setScanNotice("");
      if (!/^\d{1,3}(?:\.\d{1,3}){3}\/24$/.test(scope) || !interfaceSubnet({...adapter, ip: scope.split("/")[0], prefix:24}))
        throw Error("请输入 IPv4 /24 网段");
      setScanNotice("正在扫描当前网段，完成后会刷新矩阵…");
      setMatrix(null);
      expireObservation(siteId || "");
      try {
        const result = await request<ScanReport>("scan", { cidr: canonicalScope(scope), adapter:adapter.name, ip:adapter.ip, networkId: adapter.networkId || "" }, xhr => scanRequest.current = xhr);
        if (result.adapter && result.adapter !== adapter.name || result.ip && result.ip !== adapter.ip)
          throw Error("扫描返回的接口已变化，请重新读取网卡。");
        const devices = result.devices || [];
        const summary = "本次扫描确认在线 " + devices.filter(online).length + " 台。";
        const warnings = masked
          ? (result.warnings?.length ? "部分探测未完成。" : "")
          : (result.warnings || []).join(" / ");
        try {
          await refresh(scope);
          setScanNotice(summary + "已刷新 254 格。" + warnings);
        } catch {
          setScanNotice(summary + " 读取更新后的矩阵失败，请重试。" + warnings);
        }
      } catch (err) {
        setScanNotice("");
        throw err;
      } finally {
        scanRequest.current = null;
      }
    });
  }
  useEffect(() => {
    if (cidr) void job.run(() => refresh(cidr));
  }, []);
  return (
    <Card title="IPAM 地址矩阵" extra={<small>/24</small>}>
      <Field label="IPv4 网段">
        <input
          {...networkTextInput}
          type={masked ? "password" : "text"}
          placeholder="192.168.1.0/24"
          value={cidr}
          disabled={job.busy}
          onChange={(e) => {
            setCidr(normalizeNetworkInput(e.target.value));
            setMatrix(null);
            setSelected(null);
            setScanNotice("");
          }}
        />
      </Field>
      <small>{ready ? (masked ? "已选现场网卡" : "本次使用 " + adapter!.name + " · " + adapter!.ip) : "请先在现场诊断选择有 IPv4 地址的 Wi-Fi 或有线网卡。"}</small>
      <div className="buttons">
        <button disabled={job.busy || !normalizeCIDRInput(cidr)} onClick={readRecords}>只读现场记录</button>
        <button className="primary" disabled={!ready || job.busy || !normalizeCIDRInput(cidr)} onClick={scan}>
          扫描并刷新 254 格
        </button>
      </div>
      <Notice>{job.error ? (masked ? "操作失败，请检查输入和网络。" : job.error) : scanNotice || (job.busy && "正在读取现场快照…")}</Notice>
      {matrix && (
        <>
          <div className="row">
            <b>{matrix.used} / 254 有记录</b>
            <AskAIButton moduleName="IPAM 地址矩阵" summaryText={"有占用或预留记录 "+matrix.used+" / 254 · 待查占用 "+(254-matrix.used)+" 个，不能直接判定空闲"}/>
            <code>{((matrix.used / 254) * 100).toFixed(1)}%</code>
          </div>
          <p>矩阵包含现场历史记录。未记录不代表空闲，分配前请点地址查占用。</p>
          {matrix.warning && (
            <Notice>地址使用率已达 85%，请检查可用余量。</Notice>
          )}
          <div className="legend ipam-legend">
            {(["local", "gateway", "occupied", "reserved", "available"] as const).map(status => <span key={status}>
              <i className={"ipam-" + status} aria-hidden="true" />{ipamLabels[status]}
            </span>)}
          </div>
          <div className="cells ipam-cells">
            {matrix.cells.map((c) => (
              <button
                key={c.ip}
                disabled={job.busy}
                onClick={() => setSelected(c)}
                aria-haspopup="dialog"
                aria-label={(masked ? "地址" : c.ip) + " " + ipamLabels[cellStatus(c)]}
                className={"ipam-" + cellStatus(c)}
              >
                {masked ? "•" : c.ip.split(".").pop()}
                {c.note ? "·" : ""}
              </button>
            ))}
          </div>
        </>
      )}
      {selected && (
        <AddressEditor adapter={adapter} siteId={siteId}
          cell={selected}
          masked={masked}
          close={() => setSelected(null)}
          save={async ({ ip, note, reserved }) => {
            await request("reservation", { ip, note, reserved });
            try {
              await refresh(normalizeCIDRInput(cidr));
              setScanNotice("地址记录已保存。");
            } catch {
              setMatrix(null);
              setScanNotice("地址记录已保存，但刷新失败。请点「只读现场记录」重试。");
            }
            setSelected(null);
          }}
        />
      )}
    </Card>
  );
}
const l3API:L3API={
 start:c=>request("l3/start",c),stop:()=>request("l3/stop",{}),status:()=>request("l3/status",{}),candidates:()=>request("l3/candidates",{})
};
function l3Device(row:L3Device):Device{return {ip:row.ip,name:row.name,mac:row.mac,vendor:row.vendor,kind:row.kind,state:row.rtt>0?"online":"neighbor",method:row.evidence.join(" / ")}}
export default function Wireless(props: {
  startScanner?: boolean;
  onPin?: (d:Device) => void;
  masked: boolean;
  siteId?: string;
  adapter?: Adapter;
  log: Log;
  onProbe: (ip: string) => void;
  onBatch: (devices: Device[]) => void;
  onCameras: (devices: Device[]) => void;
  onRecovery: (devices: Device[]) => void;
}) {
  const [tab, setTab] = useState(props.startScanner ? 1 : 0);
  useEffect(()=>{const open=()=>setTab(3);window.addEventListener("netpulse-open-l3",open);return ()=>window.removeEventListener("netpulse-open-l3",open)},[]);
  return (
    <>
      <Tabs
        labels={["无线信道", "设备扫描", "IPAM","三层透视"]}
        value={tab}
        onChange={setTab}
      />
      {tab === 0 ? (
        <WifiPanel masked={props.masked} />
      ) : tab === 1 ? (
        <Scanner {...props} />
      ) : tab===3 ? (props.masked?<p>关闭外发打码后可查看三层盘点地址。</p>:<L3Inventory api={l3API} exportRows={rows=>{
          const bridge=native();if(!bridge.saveFieldDocument)throw Error("当前设备未提供文档保存接口");
          const cells = (v:unknown)=>{let s=String(v==null?"":v);if(/^[\s]*[=+@-]/.test(s))s="'"+s;return '"'+s.replace(/"/g,'""')+'"';};
          const body=rows.map(row=>[row.ip,row.mac,row.name,row.vendor,row.kind,row.segment,row.port,row.vlan,(row.evidence||[]).join(" / "),(row.badges||[]).join(" / "),row.tls?.cn,row.tls?.organization?.join(" / "),row.tls?.dnsNames?.join(" / "),row.tls?.notBefore,row.tls?.notAfter,row.tls?.validity,row.smb?.computer,row.smb?.domain,row.smb?.dnsHost,row.smb?.version,row.linkIPv6].map(cells).join(","));
          const text="\ufeff"+["地址,MAC,名称,厂商,类型,网段,端口,VLAN,发现来源,安全提示,证书名称,证书组织,证书 DNS 名,证书生效,证书到期,证书状态,计算机名,域或工作组,DNS 主机名,协商版本,IPv6 链路本地",...body].join("\r\n");
          bridge.saveFieldDocument("l3-csv",btoa(unescape(encodeURIComponent(text))),false);
        }} source={props.adapter?.ip} actions={d=><div className="buttons">
        <button onClick={()=>props.onProbe(d.ip)}>检测连通性</button><button onClick={()=>props.onCameras([l3Device(d)])}>监控预览</button>
        <button onClick={()=>props.onRecovery([l3Device(d)])}>忘记密码</button></div>}/>) : (
        <IPAM key={linkKey(props.siteId || "", props.adapter)} {...props} />
      )}
    </>
  );
}
