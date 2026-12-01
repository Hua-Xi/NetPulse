import { useEffect, useState } from "react";
import { request } from "./api";

type Group = "share" | "morse" | "lan" | "ghost" | "batch";

const labels: Record<Group,string> = { share:"文件共享中", morse:"正在闪灯找线", lan:"测速与外网检测中", ghost:"正在记录网络通断", batch:"批量长 Ping 运行中" };

export default function RunningWork({onOpen}: {onOpen:(key:Group)=>void}) {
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
      if (!closed) timer=window.setTimeout(poll,4000);
    }
    const resume=()=>{clearTimeout(timer);if(!document.hidden) void poll();};
    void poll();
    document.addEventListener("visibilitychange",resume);
    return ()=>{closed=true;clearTimeout(timer);document.removeEventListener("visibilitychange",resume);};
  },[]);
  return active.length ? <aside className="active-work" aria-label="运行中">
    {active.map(k=><button key={k} onClick={()=>onOpen(k)}>{labels[k]} ›</button>)}
    <small>退出工作台后停止</small>
  </aside> : null;
}
