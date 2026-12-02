// Exercise the handset controls against deterministic discovery and timeout responses.
import {useState} from "react";
import {createRoot} from "react-dom/client";
import {Scanner} from "../src/Wireless";
import {lastObservation, linkKey, sampleCandidate, recordMedia} from "../src/scanObservation";
import type {Adapter, Device} from "../src/types";
import "../src/tokens.css";
import "../src/layout.css";

const wifi: Adapter = {name:"wlan0", ip:"192.168.7.5", prefix:23, gateway:"192.168.6.1", networkId:"wifi"};
const usb: Adapter = {...wifi, name:"eth1", ip:"192.168.7.6", networkId:"usb"};
const a: Device = {ip:"192.168.6.81",mac:"02-00-00-00-00-01",serial:"CAMERA-A-00112233",name:"A 型",
  vendor:"Hikvision",method:"SADP",state:"online"};
const b: Device = {...a,mac:"02:00:00:00:00:02",serial:"CAMERA-B-99001122",name:"B 型"};
let outcome: "collision" | "single" | "timeout" | "none" = "collision";
let handoff: Device[] = [], clipboard = "", lastBody: Record<string,string> = {};
window.NetPulseNative = {
  getConnection: () => JSON.stringify({port:location.port,token:"fixture"}),
  copyText: (s: string) => {clipboard=s;}
} as typeof window.NetPulseNative;
class FakeRequest {
  status = 200; responseText = ""; onload = () => {}; path = "";
  open(_: string, path: string) { this.path = path; }
  setRequestHeader() {}
  send(payload: string) {
    const target = outcome;
    lastBody=JSON.parse(payload);
    const list = target === "single" ? [a] : target === "none" ? [] : [a,b];
    setTimeout(() => {
      this.status = target === "timeout" ? 504 : 200;
      this.responseText = JSON.stringify(target === "timeout" ? {error:"等待应答超时"} : {
        adapter:lastBody.adapter, ip:lastBody.ip, scope:lastBody.cidr || lastBody.ip,
        completed:true, devices:list, warnings:[]
      });
      this.onload();
    }, 30);
  }
}
window.XMLHttpRequest=FakeRequest as unknown as typeof XMLHttpRequest;
function App() {
  const [adapter,setAdapter] = useState(wifi);
  return <><button onClick={()=>setAdapter(usb)}>切换 USB 网卡</button>
    <Scanner masked={false} siteId="station" adapter={adapter} log={()=>{}}
      onCameras={()=>{}} onProbe={()=>{}} onBatch={()=>{}} onRecovery={devices=>{handoff=devices;}}/></>;
}
const root=document.getElementById("root")!;
createRoot(root).render(<App/>);
const buttons = () => Array.from(root.querySelectorAll<HTMLButtonElement>("button"));
const find = (text:string) => buttons().find(b=>b.textContent===text);
const rows = () => Array.from(root.querySelectorAll<HTMLElement>(".device"));
const check = (i:number) => rows()[i]?.querySelector<HTMLInputElement>("input")!;
const tick = () => new Promise(resolve=>setTimeout(resolve,12));
async function wait(check:()=>unknown, label:string) {
  for(let i=0;i<180;i++) { if(check())return; await tick(); }
  throw Error(label);
}
function assert(ok:unknown, label:string) { if(!ok)throw Error(label); }
async function run() {
  await wait(()=>find("多协议发现"),"未渲染扫网段工作区");
  assert(root.innerText.includes("192.168.6.0/23"),"未显示真实子网掩码");
  find("多协议发现")!.click();
  await wait(()=>rows().length===2,"未分别显示撞 IP 设备");
  assert(lastBody.adapter==="wlan0"&&lastBody.ip===wifi.ip,"未传当前网卡");
  assert(rows().every(r=>r.innerText.includes("IP 冲突")),"未标注地址冲突");
  check(1).click();
  await tick();
  assert(!check(0).checked&&check(1).checked,"第一台设备被误选");
  find("忘记密码向导")!.click();
  assert(handoff.length===1&&handoff[0].serial===b.serial&&handoff[0].ipConflict,"恢复目标串台或丢失冲突标志");
  rows()[1].querySelector("button")!.click();
  assert(clipboard.includes(b.serial!)&&!clipboard.includes(a.serial!)&&clipboard.includes("管理端口：未测")&&clipboard.includes("RTSP 媒体帧：未测"),"复制时使用错误设备或虚构检测证据");
  outcome="timeout";find("多协议发现")!.click();await tick();
  assert(rows().length===2,"复扫中丢失了旧结果");
  await wait(()=>root.innerText.includes("本轮扫描超时"),"未显示超时");
  assert(rows().length===2&&check(1).checked&&find("忘记密码向导")!.disabled,"超时丢失现场或允许从旧记录操作");
  outcome="none";find("多协议发现")!.click();
  await wait(()=>root.innerText.includes("未收到设备发现应答"),"空应答没有给出原因");
  assert(rows().length===2,"无应答后未保留上次结果");
  outcome="single";find("多协议发现")!.click();
  await wait(()=>rows().length===1&&root.innerText.includes("本轮未发现 1 台"),"同场景变化数不正确");
  const candidate=sampleCandidate("station",wifi,a.ip);
  assert(candidate,"无法对同一台可识别设备归属采样");
  recordMedia(candidate,usb.ip,"错误来源");
  rows()[0].querySelector("button")!.click();
  assert(!clipboard.includes("错误来源"),"混入其他接口证据");
  recordMedia(candidate,wifi.ip,"收到 19 帧");
  rows()[0].querySelector("button")!.click();
  assert(clipboard.includes("收到 19 帧"),"实际采样没有出现在摘要里");
  check(0).click();await tick();
  find("切换 USB 网卡")!.click();
  await wait(()=>root.innerText.includes("其他网卡或网络的上次结果"),"换网卡未标记旧记录");
  assert(!find("忘记密码向导")&&!check(0).checked&&check(0).disabled,"跨网卡沿用了旧勾选");
  assert(!sampleCandidate("station",usb,a.ip),"跨接口复用设备身份");
  find("多协议发现")!.click();
  await wait(()=>lastObservation("station")?.link===linkKey("station",usb),"新接口未产生新快照");
  assert(!root.innerText.includes("较上次新增"),"用两次不相关的快照作了比较");
  document.body.dataset.result="SCAN_PASS";
}
run().catch(e=>{document.body.dataset.result=String(e);});
