import { useEffect, useState } from "react";
import {activityText,useTaskControls} from "./activityDisplay";
import DropNotices,{type DropNotice} from "./DropNotices";
import { request } from "./api";

type Group = "overnight" | "watchdiag" | "watchdiag-segment" | "lanbench" | "lanbench-rx" | "routeload" | "routeload-rx" | "share" | "morse" | "speed" | "lan-server" | "ghost" | "batch" | "capture" | "power" | "video" | "l3" | "sink" | "bench" | "drop";

const labels: Record<Group,string> = { overnight:"过夜哨兵",watchdiag:"整网监控诊断","watchdiag-segment":"分段丢包诊断", "lanbench":"内网测速","lanbench-rx":"测速接收端",routeload:"路由负载测试","routeload-rx":"路由负载接收端",capture:"小白抓包",power:"上电计时",video:"实时预览",l3:"三层透视",sink:"会话接收端",bench:"会话诊断",drop:"局域网快传",share:"文件共享中", morse:"正在闪灯找线", speed:"网络测量","lan-server":"局域网测速接收端", ghost:"正在记录网络通断", batch:"批量长 Ping" };

type Detail = {kind:Group;startedAt:number;target:string;progress?:string};
export default function RunningWork({onOpen,hideDrop=false,masked=false}: {hideDrop?:boolean;masked?:boolean;onOpen:(key:Group)=>void}) {
  const [error,setError]=useState("");
  const [active, setActive] = useState<Detail[]>([]);
  const controls=useTaskControls();
  useEffect(() => {
    let closed = false, pending = false, timer = 0;
    async function poll() {
      if (closed || pending || document.hidden) return;
      pending=true;
      try {
        const jobs = await request<Detail[]>("activities?details=1");
        if (!Array.isArray(jobs)) throw Error("任务详情暂不可用");
        if (!closed) {
          setActive(jobs);
          const groups:string[]=[];
          for(const job of jobs){
            const kind=job.kind==="speed"||job.kind==="lan-server"?"lan":job.kind;
            if(groups.indexOf(kind)<0)groups.push(kind==="watchdiag-segment"?"watchdiag":kind);
          }
          window.NetPulseNative?.setRunningJobs?.(groups.join(","));

        }
      } catch { /* The core may be starting or stopping. */ }
      pending=false;
      if (!closed) timer=window.setTimeout(poll,1000);
    }
    const resume=()=>{clearTimeout(timer);if(!document.hidden) void poll();};
    void poll();
    document.addEventListener("visibilitychange",resume);
    return ()=>{closed=true;clearTimeout(timer);document.removeEventListener("visibilitychange",resume);};
  },[]);
  const visible=active.filter(job=>job.kind.indexOf("lanbench")===0||job.kind.indexOf("routeload")===0||controls.indexOf(job.kind)<0);
  return <>{active.some(job=>job.kind==="drop")&&!hideDrop&&controls.indexOf("drop")<0&&<DropNotices
     read={()=>request<DropNotice[]>("drop/notices",{})} decide={(id,accept)=>request("drop/decide",{id,accept})} open={()=>onOpen("drop")}/>}
    {!!visible.length&&<aside className="active-work" aria-label="运行中">
    {visible.map(job=><span key={job.kind}><button onClick={()=>onOpen(job.kind)}>{activityText(labels[job.kind],job.target,job.progress,job.startedAt,masked)}</button>{controls.indexOf(job.kind)<0&&<button aria-label={"停止"+labels[job.kind]} onClick={()=>void request("activities/stop",{kind:job.kind}).then(()=>setError("")).catch(e=>setError(String(e)))}>停止</button>}</span>)}
    {error&&<small role="status">{error}</small>}
  </aside>}</>;
}
