import {useEffect, useState} from "react";

// A mounted panel can still be hidden behind a tab, a closed disclosure or a standalone workspace.
export function useTaskControls() {
  const [controls, setControls] = useState<string[]>([]);
  useEffect(() => {
    let frame = 0;
    function read() {
      frame = 0;
      const next:string[] = [];
      const nodes = document.querySelectorAll("[data-task-controls]");
      for (let i=0; i<nodes.length; i++) {
        if (nodes[i].getClientRects().length) {
          const keys = nodes[i].getAttribute("data-task-controls") || "";
          next.push(...keys.split(" "));
        }
      }
      next.sort();
      setControls(old => old.join(" ") === next.join(" ") ? old : next);
    }
    function schedule(){ if (!frame) frame = requestAnimationFrame(read); }
    read();
    const observer = new MutationObserver(schedule);
    observer.observe(document.body, {subtree:true, childList:true, attributes:true,
      attributeFilter:["hidden","open","class","style","data-task-controls"]});
    window.addEventListener("resize", schedule);
    return () => { observer.disconnect(); window.removeEventListener("resize",schedule); cancelAnimationFrame(frame); };
  }, []);
  return controls;
}

export function activityText(name:string,target:string,progress:string|undefined,startedAt:number,masked:boolean,now=Date.now()) {
  const seconds = Math.max(0,Math.floor((now-startedAt)/1000));
  const two = (value:number) => (value<10?"0":"")+value;
  const clock = two(Math.floor(seconds/60))+":"+two(seconds%60);
  if (name === "内网测速") return name+" · "+(progress || "准备中")+" · 已跑 "+clock;
  if (name === "测速接收端") return name+" · "+(masked ? "监听中" : target);
  const subject = masked ? "目标已打码" : (target || "本机");
  return name+" · "+subject+(progress?"（"+progress+"）":"")+" · 已运行 "+clock;
}
