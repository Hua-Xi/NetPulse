// SPDX-License-Identifier: GPL-3.0-only

export type LinkNeighbor = {protocol:string;mac:string;name?:string;model?:string;port:string;portDescription?:string;management?:string;vlan?:number};
type Evidence = {ip:string;mac:string;vendor?:string};
type Finding = {kind:string;title:string;target?:string;detail?:string;count?:number;devices?:Evidence[]};
export type CaptureDiagnosis = {frames:number;neighbors:LinkNeighbor[];findings:Finding[];brief:string;redacted:string};

export function DiagnosisCards({report,masked,onCopy,onLedger,onAI}:{
  report:CaptureDiagnosis;
  masked:boolean;
  onCopy:(text:string)=>void;
  onLedger?:(n:LinkNeighbor)=>void;
  onAI?:(text:string)=>void;
}) {
  return <section aria-label="抓包诊断">
    <h3>抓包诊断 · {report.frames} 帧</h3>
    <div className="buttons">
      <button type="button" onClick={()=>onCopy(report.redacted)}>一键复制脱敏诊断简报</button>
      {onAI&&<button type="button" onClick={()=>onAI(report.redacted)}>送入 AI 指挥台会诊</button>}
    </div>
    {!report.neighbors.length&&!report.findings.length&&<p>本轮还没有捕获可确认的故障或交换机端口线索。</p>}
    {report.neighbors.map((n,i)=><article key={n.protocol+"/"+n.mac+"/"+n.port}>
      <h4>{n.protocol} · 对端交换机 {i+1}</h4>
      {masked?<p>设备名、端口和管理地址已隐藏。</p>:<>
        <p>{[n.name,n.model,n.mac].filter(Boolean).join(" · ")}</p>
        <p>接入端口 {n.port}{n.portDescription&&" · "+n.portDescription}
          {n.vlan?" · VLAN "+n.vlan:" · 未广播 VLAN"}
          {n.management&&" · 管理地址 "+n.management}</p>
        <button type="button" onClick={()=>onCopy([n.protocol,n.name,n.model,n.port,n.management,n.vlan?"VLAN "+n.vlan:""].filter(Boolean).join(" · "))}>复制端口信息</button>
        {onLedger&&n.management&&n.management.indexOf(":")<0&&<button type="button" onClick={()=>onLedger(n)}>写入现场台账</button>}
      </>}
    </article>)}
    {report.findings.map((f,i)=><article key={f.kind+"#"+i}>
      <h4><strong className={["arp-conflict","dhcp-multiple"].indexOf(f.kind)>=0?"audit-warn":undefined}>{f.title}</strong>{f.count?" · "+f.count+" 次":""}</h4>
      {masked?f.devices?.length?<p>{f.devices.length} 台设备 · 详细身份已隐藏</p>:null:
        <><p>{[f.target,f.detail].filter(Boolean).join(" · ")}</p>
          {f.devices?.map((d,j)=><div key={d.ip+"/"+d.mac+"/"+j}>{[d.ip,d.mac,d.vendor].filter(Boolean).join(" · ")}</div>)}</>}
    </article>)}
  </section>;
}
