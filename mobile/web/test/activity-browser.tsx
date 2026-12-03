// SPDX-License-Identifier: GPL-3.0-only
import {createRoot} from "react-dom/client";
import RunningWork from "../src/RunningWork";

const start=Date.now()-65000;
let running=true, stopped="", opened="",keep="";
window.NetPulseNative={getConnection:()=>JSON.stringify({port:location.port,token:"activity-test"}),setRunningJobs:(keys:string)=>{keep=keys;}} as typeof window.NetPulseNative;
class XHR {
  url="";status=200;responseText="";onload?:()=>void;
  open(_:string,url:string){this.url=url;}
  setRequestHeader(){}
  send(body:string){
    if(this.url==="/api/activities?details=1")this.responseText=JSON.stringify(running?[{kind:"batch",target:"192.0.2.4 等 2 个目标",progress:"已探测 5 轮",startedAt:start}]:[]);
    else if(this.url==="/api/activities/stop"){stopped=JSON.parse(body).kind;running=false;this.responseText="{}";}
    else throw Error(this.url);
    setTimeout(()=>this.onload?.(),0);
  }
}
window.XMLHttpRequest=XHR as unknown as typeof XMLHttpRequest;
const root=document.getElementById("root")!;
const panel=document.createElement("section");
panel.dataset.taskControls="batch";
panel.textContent="本页长 Ping 控件";
panel.hidden=true;document.body.appendChild(panel);
const app=createRoot(root);
app.render(<RunningWork onOpen={kind=>{opened=kind;panel.hidden=false;}}/>);
async function until(f:()=>boolean){
 for(let i=0;i<150;i++){if(f())return;await new Promise(r=>setTimeout(r,20));}
 throw Error(root.innerText);
}
(async()=>{
 await until(()=>!!root.querySelector("aside button"));
 if(!/批量长 Ping · 192\.0\.2\.4 等 2 个目标（已探测 5 轮） · 已运行 01:0[5-9]/.test(root.textContent||""))throw Error("格式");
 (root.querySelector("button") as HTMLButtonElement).click();
 await until(()=>!root.querySelector("aside"));if(keep!=="batch"||opened!=="batch")throw Error("当前页去重影响保活");
 panel.hidden=true;await until(()=>!!root.querySelector("aside"));
 (root.querySelector('button[aria-label="停止批量长 Ping"]') as HTMLButtonElement).click();
 await until(()=>keep===""&&!root.querySelector("aside"));if(stopped!=="batch")throw Error("停止目标错误");
 app.unmount();document.body.dataset.result="ACTIVITY_PASS";
})().catch(e=>{document.body.dataset.result=String(e);});
