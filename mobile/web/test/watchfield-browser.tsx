// SPDX-License-Identifier: GPL-3.0-only
import {createRoot} from "react-dom/client";
import {WatchField,type FieldAPI} from "../src/WatchField";

const root=createRoot(document.getElementById("root")!);
const targets=[{ip:"10.0.0.1",group:"本侧接入"},{ip:"10.0.0.2",group:"对侧核心"}];
let active=false,started=0,exported=false,shared=false;
const api:FieldAPI={
 canShare:true,
 view:async()=>({Started:started,Running:active,Ended:0,Rounds:3,Total:1,Note:"",Events:[{Number:1,Start:started,Last:started,Recovered:0,Peak:145,PeakLoss:50,Devices:targets.map(t=>t.ip),Groups:targets.map(t=>t.group),Overlaps:[{Groups:"本侧接入 + 对侧核心",First:started,Last:started,Rounds:1}]}]}),
 start:async(i,s,c)=>{if(i!==2||s!=="10.0.0.8"||c.hours!==8||c.interval!==5||c.targets.length!==2)throw Error("配置未带入");active=true;started=Date.now()},
 stop:async()=>{active=false},
 sheet:async()=>({Count:2,Rows:[{IP:"10.0.0.1",Issue:"录像机归属不一致",Actual:"10.0.0.3",Name:"北门",Serial:"123"}]}),
 html:async(_s,mask,share)=>{if(!mask)throw Error("外发未脱敏");exported=true;shared=share}
};
const render=(segment:boolean)=>root.render(<WatchField key={String(segment)} api={api} segment={segment} source="10.0.0.8" adapter={2} masked={false} network targets={targets}/>);
const button=(text:string)=>Array.from(document.querySelectorAll("button")).find(b=>b.textContent===text&&!b.disabled);
async function wait(check:()=>unknown){for(let i=0;i<150;i++){if(check())return;await new Promise(r=>setTimeout(r,20))}throw Error(document.body.innerText)}
async function run(){
 render(true);await wait(()=>button("开始过夜值守"));button("开始过夜值守")!.click();
 await wait(()=>document.body.innerText.includes("同轮同步 本侧接入 + 对侧核心"));
 button("停止值守")!.click();await wait(()=>!active&&document.body.innerText.includes("值守已结束"));
 render(false);await wait(()=>button("导入平台 CSV / XLSX（8 MiB 以内）"));button("导入平台 CSV / XLSX（8 MiB 以内）")!.click();
 await wait(()=>document.body.innerText.includes("录像机归属不一致"));button("分享 HTML 报告")!.click();await wait(()=>exported&&shared);
}
run().then(()=>document.body.dataset.result="WATCH_FIELD_PASS",e=>document.body.dataset.result=String(e));
