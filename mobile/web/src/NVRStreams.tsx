// SPDX-License-Identifier: GPL-3.0-only
import { AskAIButton } from "./aiHandoff";

type Stream = {
  id: string; ip?: string; codec?: string; width?: number; height?: number; fps?: number;
  configKbps?: number; liveKbps?: number; fullRate?:boolean; sampleKbps?:number; sampleFPS?:number;
};
type Depth={platforms?:{protocol:string;state:string;host:string;port:string;id:string;registration:string}[];clock:string;clockTone:string;ntp:string;mode:string;recording:string};
export type StreamSummary = {
  depth?:Depth;
  streams?: Stream[]; high?: Stream[]; configMbps: number; liveMbps: number;
  liveCount: number; configCount: number; savingsMbps: number;
};
export function NVRStreams({ summary, masked=false, onSample }: { summary?: StreamSummary; masked?: boolean; onSample?:(channel:string)=>void }) {
  if (!summary) return null;
  const streams = summary.streams || [];
  const high = summary.high || [];
  const rates = [summary.liveCount ? "设备实时报送 "+summary.liveMbps.toFixed(1)+" Mbps（"+summary.liveCount+" 路）" : "",
    "配置上限 "+(summary.configCount ? summary.configMbps.toFixed(1)+" Mbps（"+summary.configCount+" 路）" : "未上报")].filter(Boolean).join(" · ");
  const candidates = high.length ? "通道 " + high.map(row => row.id).join("、") + " 使用 H.264 或超过 4 Mbps。先核对业务画质要求，再评估 H.265 和 2–4 Mbps。按 4 Mbps 上限粗估可减少 " + summary.savingsMbps.toFixed(1) + " Mbps。" : "";
  const sampleCount=streams.filter(row=>!!row.sampleKbps).length;
  const sampleText=sampleCount?"本轮 RTSP 短时实测 "+sampleCount+" 路。":"";
  return <section className="lanbench-card">
    {summary.depth&&<><h3>平台、录像与时钟</h3><p>{summary.depth.platforms?.map(p=>[p.protocol,p.state,masked?"":p.host+(p.port?":"+p.port:""),masked?"":p.id,p.registration==="未上报"?"":p.registration].filter(Boolean).join(" ")).join(" · ")}</p>
    <p>本地录像 · {summary.depth.recording}</p><p className={"watch-verdict watch-"+summary.depth.clockTone}>{summary.depth.clock} · 校时 {summary.depth.mode} {masked?"":summary.depth.ntp}</p></>}
    <h3>主码流与接入带宽</h3>
    <p>{rates}</p>
    {Math.max(summary.configMbps, summary.liveMbps) > 450 && <p className="lanbench-warning">已上报项合计高于 450 Mbps，请核对录像机接入口负载。</p>}
    {candidates && <p>{candidates}</p>}
    <details><summary>查看各通道码流</summary>
      {onSample && !!streams.length && <button type="button" onClick={()=>onSample("first8")}>抽样实测前 8 路</button>}
      {streams.length ? streams.map(row => <p key={row.id}>
        {row.id} · {row.codec || "编码未上报"} · {row.width && row.height ? row.width + "×" + row.height : "分辨率未上报"} · {row.fps ? row.fps + " fps" : row.fullRate ? "全帧率" : "帧率未上报"}<br />
        {row.liveKbps ? "设备实时报送 "+row.liveKbps+" kbps · " : ""}
        {row.sampleKbps ? "RTSP 实测 "+row.sampleKbps.toFixed(1)+" kbps · "+(row.sampleFPS || 0).toFixed(1)+" fps · " : ""}
        配置 {row.configKbps ? row.configKbps + " kbps" : "未上报"} · 源地址 {masked ? "已打码" : row.ip || "未上报"}
        {onSample && <button type="button" onClick={()=>onSample(row.id)}>实测此通道</button>}
      </p>) : <p>设备没有上报码流明细。</p>}
    </details>
    <AskAIButton moduleName="录像机码流体检" summaryText={[rates, high.length ? "H.264 或超过 4 Mbps 的通道 "+high.length+" 路" : "", sampleText, summary.depth ? [summary.depth.recording, summary.depth.clock, "平台数 "+(summary.depth.platforms?.length||0)].join(" · ") : ""].filter(Boolean).join("\n")}/>
  </section>;
}
