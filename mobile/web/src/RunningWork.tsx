import { useEffect, useState } from "react";
import DropNotices,{type DropNotice} from "./DropNotices";
import { request } from "./api";

type Group = "share" | "morse" | "lan" | "ghost" | "batch" | "capture" | "power" | "video" | "l3" | "sink" | "bench" | "drop";

const labels: Record<Group,string> = { capture:"小白抓包",power:"上电计时",video:"实时预览",l3:"三层透视",sink:"会话接收端",bench:"会话诊断",drop:"局域网快传",share:"文件共享中", morse:"正在闪灯找线", lan:"测速与外网检测中", ghost:"正在记录网络通断", batch:"批量长 Ping 运行中" };

export default function RunningWork({onOpen,hideDrop=false}: {hideDrop?:boolean;onOpen:(key:Group)=>void}) {
  const [error,setError]=useState("");
  const [active, setActive] = useState<Group[]>([]);
  useEffect(() => {
    let closed = false, pending = false, timer = 0;
    async function poll() {
      if (closed || pending || document.hidden) return;
      pending=true;
      try {
        const work = await request<Record<Group,boolean>>("activities");
        const jobs = (Object.keys(labels) as Group[]).filter(k=>work[k]);
        if (!closed) {
          setActive(jobs);
          window.NetPulseNative?.setRunningJobs?.(jobs.join(","));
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
  return active.length ? <>{active.indexOf("drop")>=0&&!hideDrop&&<DropNotices
     read={()=>request<DropNotice[]>("drop/notices",{})} decide={(id,accept)=>request("drop/decide",{id,accept})} open={()=>onOpen("drop")}/>}<aside className="active-work" aria-label="运行中">
    {active.map(k=><span key={k}><button onClick={()=>onOpen(k)}>{labels[k]} ›</button><button aria-label={"停止"+labels[k]} onClick={()=>void request("activities/stop",{kind:k}).then(()=>setError("")).catch(e=>setError(String(e)))}>停止</button></span>)}
    {error&&<small role="status">{error}</small>}
  </aside></> : null;
}
