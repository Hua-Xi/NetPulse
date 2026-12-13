// SPDX-License-Identifier: GPL-3.0-only
import { createRoot } from "react-dom/client";
import Wireless from "../src/Wireless";
import LanLink from "../src/LanLink";
import { Budget, Fiber } from "../src/Calculators";

const parent = document.getElementById("root")!;
const root = createRoot(parent);
const adapter = {name:"wlan0",ip:"192.0.2.100",prefix:24,gateway:"192.0.2.1",transport:"wifi",networkId:"lab-a"};
const noop = () => {};
window.NetPulseNative = {getConnection:()=>JSON.stringify({port:location.port,token:"fixture"})} as typeof window.NetPulseNative;
let failedRead = false, writes = 0, logs = 0;
const scans: typeof adapter[] = [];
let finishCalculation: (()=>void) | undefined;
let finishStatus: (()=>void) | undefined;
let failStatus = true, pin = "";
class LabRequest {
  status = 200;
  url = "";
  responseText = "";
  onload = noop;
  setRequestHeader() {}
  open(_:string, url:string) { this.url = url.slice(5).split("?")[0]; }
  send(body?:string) {
    const q = body ? JSON.parse(body) : {};
    const finish = (data:unknown, status=200) => {
      this.status = status;
      this.responseText = JSON.stringify(data);
      this.onload();
    };
    switch(this.url) {
      case "ipam":
        if (failedRead) return finish({error:"记录暂时不可读"},503);
        return finish({cells:Array.from({length:254},(_,i)=>({ip:"192.0.2."+(i+1),note:"",reserved:i===0}))});
      case "reservation": writes++; failedRead=true; return finish({});
      case "scan":
        scans.push(q);
        return finish({error:"测试网卡已断开"},400);
      case "specs": return finish([{id:"1g-sm-10",name:"千兆单模"}]);
      case "estimate":
      case "power":
        finishCalculation = () => finish({conclusion:"测试光功率",marginDB:8,videoMbps:8,retentionDays:30,poeW:24});
        return;
      case "link":
        if(q.direction==="pair"){pin=q.pin; return finish({paired:true,origin:q.origin});}
        if(failStatus) return finish({error:"本机未就绪"},503);
        finishStatus=()=>finish({paired:false});
        return;
      default: return finish({});
    }
  }
}
window.XMLHttpRequest = LabRequest as unknown as typeof XMLHttpRequest;
const button = (label:string) => [...parent.querySelectorAll("button")].find(b => b.textContent === label);
const tick = () => new Promise(done => setTimeout(done,20));
async function wait(test:()=>boolean, reason:string) {
  for(let n=0;n<120;n++){if(test())return;await tick();}
  throw Error(reason);
}
function expect(ok:unknown, text:string) { if(!ok)throw Error(text); }
function fill(input:HTMLInputElement, text:string){
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value")!.set!.call(input,text);
  input.dispatchEvent(new Event("input",{bubbles:true}));
}
async function addresses(){
  const matrix=()=>parent.querySelectorAll<HTMLButtonElement>(".ipam-cells button");
  root.render(<Wireless masked={false} adapter={adapter} siteId="lab" log={noop}
    onProbe={noop} onBatch={noop} onCameras={noop} onRecovery={noop}/>);
  await wait(()=>!!button("IPAM"),"无线工具未打开");
  button("IPAM")!.click();
  await wait(()=>matrix().length===254,"未读到 254 格");
  expect(matrix()[0].getAttribute("aria-label")?.includes("网关"),"网关被当作普通地址");
  expect(matrix()[99].getAttribute("aria-label")?.includes("本机"),"本机未保护");
  expect(parent.textContent!.includes("2 / 254"),"网关被重复计数");
  matrix()[55].click();
  await wait(()=>!!button("保存"),"未打开地址编辑");
  const note=parent.querySelector<HTMLInputElement>(".ipam-dialog input[maxlength]")!;
  fill(note,"测".repeat(171));
  await wait(()=>!!button("保存")?.disabled,"超出 512 字节仍可保存");
  fill(note,"会议室");
  await wait(()=>button("保存")?.disabled===false,"合法中文备注不能保存");
  button("保存")!.click();
  await wait(()=>parent.innerText.includes("已保存，但刷新失败"),"刷新失败被当作写入失败");
  expect(!matrix().length&&!button("保存")&&writes===1,"保留旧记录或重复写入");
  failedRead=false;
  button("只读现场记录")!.click();
  await wait(()=>matrix().length===254,"不能重读记录");
  expect(!scans.length && writes===1,"读取触发了额外操作");
  button("扫描并刷新 254 格")!.click();
  await wait(()=>parent.innerText.includes("测试网卡已断开"),"未显示网卡异常");
  expect(scans.length===1 && scans[0].ip===adapter.ip && scans[0].networkId===adapter.networkId &&
    (scans[0] as any).adapter===adapter.name && !matrix().length,"网卡绑定或旧记录处理错误");
}
async function calculators(){
  for (const [Component,submit,summary,value] of [
    [Budget,"计算带宽、录像与供电","算账结果","7"],
    [Fiber,"计算收光余量","接收余量","-80"]
  ] as const){
    root.render(<Component log={()=>logs++} masked={false}/>);
    await wait(()=>button(submit)?.disabled===false,submit);
    const input=parent.querySelector<HTMLInputElement>("form input")!;
    const before=logs;
    for(const late of [false,true]){
      finishCalculation=undefined;
      button(submit)!.click();
      await wait(()=>!!finishCalculation,"未启动计算");
      if(late)fill(input,value);
      (finishCalculation as unknown as ()=>void)();
      await wait(()=>button(submit)?.disabled===false,"计算未完成");
      expect(parent.innerText.includes(summary)!==late,"计算结果与输入错位");
    }
    expect(logs===before+1,"过期结果写入了现场日志");
  }
}
async function pairing(){
  function show(networkId:string){
    root.render(<LanLink section={1} onSection={noop} adapter={{...adapter,networkId}} onSite={noop}/>);
  }
  show("lab-a");
  await wait(()=>parent.innerText.includes("读取配对状态失败"),"静默吞掉状态错误");
  failStatus=false;
  show("lab-b");
  await wait(()=>!!finishStatus,"切换网卡未重读");
  const address=parent.querySelector<HTMLInputElement>('input[placeholder^="http"]')!;
  const code=parent.querySelector<HTMLInputElement>('input[type="password"]')!;
  fill(address,"http://192.0.2.4:8080");
  fill(code,"abc123");
  await tick();
  expect(button("连接电脑")?.disabled&&button("推送到电脑")?.disabled,"非数字配对码可提交");
  fill(code,"０００１２３");
  await wait(()=>button("连接电脑")?.disabled===false,"全角数字未转换");
  button("连接电脑")!.click();
  await wait(()=>!!button("断开电脑"),"配对未生效");
  finishStatus!();
  await tick();
  expect(pin==="000123"&&button("断开电脑")&&!button("连接电脑"),"旧状态覆盖新配对");
  show("lab-c");
  await wait(()=>!!button("连接电脑"),"切网后还显示旧连接");
  expect(button("推送到电脑")?.disabled,"切网后可以误发现场包");
}
async function run(){
  await addresses();
  await calculators();
  await pairing();
  document.body.dataset.result="FIELD_STATE_PASS";
}
run().catch(err=>document.body.dataset.result=String(err));
