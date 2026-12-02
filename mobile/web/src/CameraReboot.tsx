import {useState} from "react";
import type {Camera,Slot} from "./cctvWall";
import {locked} from "./cctvWall";
import {request} from "./api";
import Confirmation from "./Confirmation";
import {Card,Notice,useJob} from "./ui";

export default function CameraReboot({slots,onBlock,blocked}:{slots:Slot[];onBlock:(url:string)=>void;blocked:string[]}) {
  const [selected,select]=useState<number[]>([]),[pending,setPending]=useState<Camera[]>([]);
  const [result,setResult]=useState<{target:string;ok:boolean;error?:string}[]>([]);
  const job=useJob();
  const available=slots.filter(s=>!s.needsLogin&&s.device.user&&s.device.password&&blocked.indexOf(new URL(s.device.url).hostname)<0);
  if(!slots.length)return null;
  return <Card title="摄像头软重启">
    {!available.length&&<p>填写可用的管理账号密码后可重启设备。</p>}
    {available.map(s=><div key={s.id} className="row">
      <label className="check"><input type="checkbox" checked={selected.includes(s.id)}
        onChange={e=>select(e.target.checked?selected.concat(s.id):selected.filter(id=>id!==s.id))}/>{s.device.url}</label>
      <button disabled={job.busy} onClick={()=>setPending([s.device])}>软重启</button>
    </div>)}
    <button disabled={job.busy||!available.some(s=>selected.includes(s.id))}
      onClick={()=>setPending(available.filter(s=>selected.includes(s.id)).map(s=>s.device))}>批量软重启</button>
    {pending.length>0&&<Confirmation title="确认软重启所选摄像头" cancel={()=>setPending([])} submit={()=>{
      const devices=pending;
      setPending([]);
      void job.run(async()=>{
        const response=await request<{results:typeof result}>("cctv/reboot",{devices,confirmed:true});
        setResult(response.results);
        for(const row of response.results)if(row.error&&locked(row.error)){
          const device=devices.find(d=>new URL(d.url).host===row.target);
          if(device)onBlock(device.url);
        }
      });
    }}><p>重启会暂时中断对应画面。</p><ul>{pending.map((d,i)=><li key={i}>{d.url}</li>)}</ul></Confirmation>}
    <Notice>{job.error}</Notice>
    {result.map(r=><p key={r.target}>{r.target} · {r.ok?"设备已确认重启":r.error||"未收到确认"}</p>)}
  </Card>;
}
