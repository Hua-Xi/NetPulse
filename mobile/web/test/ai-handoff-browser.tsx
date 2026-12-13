import { useLayoutEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import Assist from "../src/Assist";
import { AI_HANDOFF_EVENT, AskAIButton, type HandoffDraft } from "../src/aiHandoff";

let reviewed: {question:string; inventory:boolean; ghost:boolean; topology:boolean; watchdiag:boolean; reports:unknown[]} | undefined;
(window as any).NetPulseNative = {
  getConnection: () => JSON.stringify({port: Number(location.port), token: "fixture-ui"}),
  getPreference: () => "",
};
window.XMLHttpRequest = class {
  status = 200;
  path = "";
  responseText = "";
  onload?: () => void;
  open(_method: string, path: string) { this.path=path; }
  setRequestHeader() {}
  abort() {}
  send(body: string) {
    const route = this.path;
    if (route === "/api/assist/catalog")
      this.responseText=JSON.stringify({presets:[{name:"本机测试",baseUrl:"https://example.invalid",model:"local-test"}]});
    else if (route === "/api/assist/preview") {
      reviewed=JSON.parse(body);
      this.responseText=JSON.stringify({reviewed:reviewed?.question});
    } else throw Error("意外请求："+route);
    setTimeout(()=>this.onload?.(),0);
  }
} as any;

const host=document.querySelector("#root")!;
const root=createRoot(host);
function Fixture() {
  const [open,setOpen]=useState(false);
  const [masked,setMasked]=useState(true);
  const [entry,setEntry]=useState<HandoffDraft>();
  useLayoutEffect(()=>{
    function pick(ev:Event) {
      setEntry((ev as CustomEvent<HandoffDraft>).detail);
      setOpen(true);
    }
    window.addEventListener(AI_HANDOFF_EVENT,pick);
    return ()=>window.removeEventListener(AI_HANDOFF_EVENT,pick);
  },[]);
  return <><button onClick={()=>setMasked(false)}>结束外发打码</button>{open ? <Assist mode="ai" reports={[]} masked={masked} handoffDraft={entry}/> :
    <><AskAIButton moduleName="三层透视" summaryText="网段 192.168.20.0/24 · 7 台设备 · 12 ms"/>
      <button onClick={()=>setOpen(true)}>直接打开 AI</button></>}</>;
}
async function until<T>(fn:()=>T|undefined, step:string) {
  for(let i=0;i<100;i++) {
    const result=fn();
    if(result) return result;
    await new Promise(resolve=>setTimeout(resolve,15));
  }
  throw Error("等待 "+step+" 超时 · "+host.textContent?.slice(-180));
}
const button=(name:string)=>Array.from(host.querySelectorAll("button")).find(b=>b.textContent===name&&!b.disabled);
const fixtureSummary="7 台设备 · 12 ms";
async function run() {
  root.render(<Fixture/>);
  (await until(()=>button("交给 AI 分析"),"结果按钮")).click();
  const input=await until(()=>host.querySelector("textarea"),"草稿");
  if(!input.value.includes(fixtureSummary) || input.value.includes("192.168.20")) throw Error("点击后未正确带入脱敏草稿");
  (await until(()=>button("带入刚才的「三层透视」结果"),"最近结果")).click();
  await until(()=>Array.from(host.querySelectorAll("input")).some(input=>input.value==="local-test"),"服务设置");
  (await until(()=>button("预览发送内容"),"预览按钮")).click();
  const preview=await until(()=>reviewed,"预览请求");
  if(!preview.question.includes(fixtureSummary) || preview.question.includes("192.168.20") ||
    preview.inventory || preview.ghost || preview.topology || preview.reports.length)
    throw Error("预览发送内容越过了脱敏边界");
  (await until(()=>button("确认并发送"),"首个预览")).blur();
  button("结束外发打码")!.click();
  (await until(()=>button("清空并退出摘要"),"退出摘要")).click();
  const ask=await until(()=>host.querySelector("textarea"),"普通提问");
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value")!.set!.call(ask,"请整理链路波动。");
  ask.dispatchEvent(new Event("input",{bubbles:true}));
  const toggle=await until(()=>Array.from(host.querySelectorAll("label")).find(n=>n.textContent?.includes("分段丢包"))?.querySelector("input"),"诊断摘要选项");
  toggle.click();
  (await until(()=>button("预览发送内容"),"更新预览")).click();
  await until(()=>reviewed?.watchdiag&&button("确认并发送"),"带诊断的预览");
  toggle.click();
  await until(()=>!button("确认并发送"),"取消勾选后撤回旧预览");
}
run().then(()=>{document.body.dataset.result="AI_HANDOFF_PASS";},
  error=>{document.body.dataset.result=String(error);});
