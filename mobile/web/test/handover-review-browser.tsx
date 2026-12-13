// SPDX-License-Identifier: GPL-3.0-only
import { createRoot } from "react-dom/client";
import { Handoff } from "../src/Handoff";
import { linkKey, lastObservation, sampleCandidate, rememberObservation, deviceChecks, recordMedia, resetFieldObservations, confirmedMedia } from "../src/scanObservation";
import type { Observation } from "../src/scanObservation";
import type { IssueBoard, IssueEdit } from "../src/followUp";

let board: IssueBoard={revision:"one",items:[]};
let copied="";
window.NetPulseNative={getConnection:()=>JSON.stringify({port:location.port,token:"fixture"}),copyText:(v:string)=>{copied=v;}} as typeof window.NetPulseNative;
class Local {
  status=200;responseText="";url="";onload=()=>{};
  setRequestHeader(){}
  open(_:string,url:string){this.url=url;}
  send(raw:string){
    if (this.url.endsWith("rectifications")) {
      if(raw){
        const req:IssueEdit=JSON.parse(raw);
        if(req.revision!==board.revision) throw Error("stale revision");
        board={revision:"two",items:[{...req.item!,id:"x",updatedAt:"2026-01-01T00:00:00Z"}]};
      }
      this.responseText=JSON.stringify(board);
    }else this.responseText=JSON.stringify({available:false,revision:"fixture"});
    this.onload();
  }
}
window.XMLHttpRequest=Local as unknown as typeof XMLHttpRequest;
const host=document.getElementById("root")!;
const root=createRoot(host);
const site={name:"测试现场",id:"default",siteNote:""};
const adapter={name:"eth0",ip:"192.0.2.10",gateway:"192.0.2.1",prefix:24};
const button=(label:string)=>Array.from(host.querySelectorAll("button")).find(b=>b.textContent===label);
async function wait(test:()=>boolean,msg:string) {
  for(let k=0;k<100;k++){if(test())return;await new Promise(r=>setTimeout(r,15));}
  throw Error(msg);
}
function check(ok:boolean,msg:string){if(!ok)throw Error(msg);}
async function run(){
  const d={ip:"192.0.2.9",name:"机房",mac:"02:00:00:00:00:09",serial:"test-device",state:"up",vendor:"fixture",method:"测试"};
  const view:Observation={site:site.id,link:linkKey(site.id,adapter),at:1,ip:adapter.ip,adapter:adapter.name,completed:true,devices:[d],target:"192.0.2.0/24",warnings:[],multicast:false};
  rememberObservation(view);
  const sample=sampleCandidate(site.id,adapter,d.ip);
  recordMedia(sample,adapter.ip,"样本已确认",3);
  check(confirmedMedia(view,d) && deviceChecks(view,d)[2][1].includes("样本已确认"),"本轮样本未归属到设备");
  const other={...view,at:2};
  rememberObservation(other);
  check(!confirmedMedia(other,d) && deviceChecks(other,d)[2][1]==="未测","跨轮沿用旧视频证据");
  resetFieldObservations();
  check(!lastObservation(site.id),"同 ID 现场继承旧扫描");
  root.render(<Handoff site={site} adapter={adapter} masked={false} reports={[]} save={()=>{}}/>);
  await wait(()=>!!button("＋ 登记问题"),"无法进入交接");
  check(!!button("生成 PNG 预览")?.disabled && !!button("复制脱敏微信简报")?.disabled,"错误允许空白交付");
  button("＋ 登记问题")!.click();
  await wait(()=>!!button("保存整改记录"),"未打开登记表单");
  const fill=(key:string,text:string)=>{
    const input=host.querySelector<HTMLInputElement>('[aria-label="'+key+'"]')!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value")!.set!.call(input,text);
    input.dispatchEvent(new Event("input",{bubbles:true}));
  };
  fill("点位或设备","东区入口");
  fill("现场问题","画面抖动");
  const state=host.querySelector<HTMLSelectElement>('[aria-label="处理状态"]')!;
  state.value="done";state.dispatchEvent(new Event("change",{bubbles:true}));
  await wait(()=>host.innerText.includes("标为复测通过前"),"缺少复测提醒");
  check(!!button("保存整改记录")?.disabled,"没有结果允许通过");
  state.value="retest";state.dispatchEvent(new Event("change",{bubbles:true}));
  await wait(()=>!button("保存整改记录")!.disabled,"不能保存待复测记录");
  button("保存整改记录")!.click();
  await wait(()=>!!button("更新记录"),"登记未落地");
  button("复制脱敏微信简报")!.click();
  check(copied.includes("待复测 1") && !/画面抖动|东区入口|测试现场/.test(copied),"简报泄漏原文或漏项");
  document.body.dataset.result="HANDOVER_REVIEW_PASS";
}
run().catch(e=>document.body.dataset.result=String(e));
