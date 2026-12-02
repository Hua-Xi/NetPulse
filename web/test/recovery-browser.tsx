// Use the real recovery screen, offline QR renderer and gallery bridge.
import {createRoot} from "react-dom/client";
import qrCode from "qrcode-generator";
import CameraRecovery from "../src/CameraRecovery";
import type {Adapter, Device} from "../src/types";
import "../src/layout.css";

const wlan: Adapter={ip:"192.168.1.2",prefix:24,name:"wlan0",gateway:""};
const wired: Adapter={...wlan,ip:"192.168.9.3",name:"eth0"};
const device: Device={ip:"192.168.1.60",mac:"AA:BB:CC:DD:EE:FE",vendor:"Hikvision",method:"SADP",name:"工程摄像机",state:"online"};
const second: Device={...device,name:"备用摄像机",mac:"aa-bb-cc-dd-ee-10"};
const withoutMAC: Device={...device,name:"缺少 MAC",mac:"",ip:"192.168.1.70"};
const root=createRoot(document.getElementById("root")!);
let candidates=[device,second,withoutMAC];
function render(adapter=wlan,masked=false) {
  root.render(<CameraRecovery adapter={adapter} incoming={candidates} masked={masked}/>);
}
const check=(b:unknown,m:string)=>{if(!b)throw Error(m);};
let saved="",copied="",locks=0;
window.NetPulseNative={
  getConnection:()=>JSON.stringify({port:location.port,token:"test"}),
  saveQrImage:(data:string)=>{saved=data;window.dispatchEvent(new CustomEvent("netpulse-qr-saved",{detail:"二维码已保存至相册"}));},
  copyText:(value:string)=>{copied=value;},
  enableDiscovery:()=>{locks++;},
} as typeof window.NetPulseNative;
const code=btoa("mobile-fixture"+String.fromCharCode(255,255,254,253,252,251,1));
const body: {adapter:string;source:string;mac:string}[]=[];
let discoveryBody: {adapter?:string;ip?:string}={};
let wire={qrText:code,questionsKnown:true,enabledQuestions:[2,9],questionError:""};
let pending:(()=>void)|undefined, blocked=false;
class FixtureXHR {
  url="";
  responseText="";
  status=200;
  onload=()=>{};
  onabort=()=>{};
  open(_:string,url:string){this.url=url;}
  abort(){this.onabort();}
  setRequestHeader(){}
  send(payload?:string) {
    let reply:unknown;
    if (this.url==="/api/discover") {
      discoveryBody=JSON.parse(payload!);
      reply={devices:[device,second,withoutMAC]};
    }
    else if (this.url==="/api/cctv/sadp-recovery") {
      body.push(JSON.parse(payload!)); reply={...wire};
    } else if (this.url==="/api/cctv/recovery-qr") reply={code:"fixture-email-qr"};
    else if (this.url==="/api/link/recovery/list") reply={documents:[],session:"fixture"};
    else throw Error("意外接口 "+this.url);
    this.responseText=JSON.stringify(reply);
    if(this.url==="/api/cctv/sadp-recovery" && blocked) pending=()=>this.onload();
    else setTimeout(()=>this.onload(),10);
  }
}
window.XMLHttpRequest=FixtureXHR as unknown as typeof XMLHttpRequest;
const button=(text:string)=>Array.from(document.querySelectorAll("button")).find(b=>b.textContent===text);
const picture=()=>document.querySelector<HTMLImageElement>('img[alt="设备重置二维码"]');
async function until(test:()=>unknown,msg:string) {
  for(let i=0;i<200;i++){if(test())return;await new Promise(done=>setTimeout(done,10));}
  throw Error(msg);
}
async function read() {
  button("一键生成重置二维码")!.click();
  await until(()=>!!picture(),"设备未显示二维码");
}
function select(index:number) {
  const list=document.querySelector("select")!;
  list.selectedIndex=index;
  list.dispatchEvent(new Event("change",{bubbles:true}));
}
async function checkPNG(img:HTMLImageElement) {
  await until(()=>img.complete&&img.naturalWidth>0,"图像解码失败");
  const qr=qrCode(0,"M");qr.addData(code);qr.make();
  const n=qr.getModuleCount(), scale=img.naturalWidth/(n+8);
  const canvas=document.createElement("canvas");canvas.width=canvas.height=img.naturalWidth;
  const ctx=canvas.getContext("2d")!;ctx.drawImage(img,0,0);
  for(let y=-4;y<n+4;y++)for(let x=-4;x<n+4;x++){
    const pixel=ctx.getImageData(Math.floor((x+4.5)*scale),Math.floor((y+4.5)*scale),1,1).data;
    const dark=x>=0&&x<n&&y>=0&&y<n&&qr.isDark(y,x);
    check((pixel[0]<128)===dark && pixel[3]===255,"二维码内容或留白错误");
  }
}
async function exercise(){
  render();
  await until(()=>button("一键生成重置二维码"),"未发现本机入口");
  check(body.length===0,"选择设备时自动发出了恢复申请");
  check(!document.body.innerText.includes("生成官方入口二维码") && !document.body.innerText.includes("读取恢复邮箱二维码"),"高级功能未折叠");
  check(document.body.innerText.includes("海康威视") && document.body.innerText.includes("序列号"),"缺少设备摘要");
  await read();
  check(locks===1 && JSON.stringify(body[0])===JSON.stringify({adapter:"wlan0",source:wlan.ip,mac:"aa-bb-cc-dd-ee-fe"}),"使用了错误的接口或 MAC");
  check(document.body.innerText.includes("已启用的密保题号：2、9"),"未显示密保题号");
  check(document.body.innerText.includes("海康威视客户服务") && document.body.innerText.includes("选择相册扫码"),"缺少官方回件说明");
  await checkPNG(picture()!);
  button("一键保存到相册")!.click();check(saved===picture()!.src,"相册收到的 PNG 与显示不同");
  button("复制原文")!.click();check(copied===code,"复制时更改了设备返回的密文");
  const summary=(label:string)=>Array.from(document.querySelectorAll<HTMLElement>("summary")).find(s=>s.textContent===label)!;
  summary("更多找回方式（XML / 电脑直传 / 手工原文）").click();
  summary("从设备读取恢复邮箱二维码").click();
  const password=document.querySelector<HTMLInputElement>('input[type="password"]')!;
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value")!.set!.call(password,"fixture");
  password.dispatchEvent(new Event("input",{bubbles:true}));
  await until(()=>!button("认证并读取设备二维码")?.disabled,"邮箱二维码认证入口不可用");
  button("认证并读取设备二维码")!.click();
  await until(()=>document.querySelector('img[alt="设备返回的恢复邮箱二维码"]'),"邮箱二维码未显示");
  check(!picture() && password.value==="","邮箱模式仍显示旧码或保留原密码");
  summary("取回电脑已选的材料").click();button("读取材料目录")!.click();
  await until(()=>document.body.innerText.includes("电脑尚未选定要共享的材料"),"电脑配对目录不可用");
  wire={...wire,questionsKnown:false,enabledQuestions:[],questionError:"设备超时。"};
  await read();
  await until(()=>document.body.innerText.includes("密保启用状态未知"),"密保查询失败被当作未设置");
  // Two devices can claim the same IPv4; MAC remains part of the selection.
  select(2);
  await until(()=>!picture(),"切换同 IP 设备未清除旧码");
  wire={...wire,questionsKnown:true,enabledQuestions:[],questionError:""};
  await read();check(body[body.length-1].mac===second.mac,"同 IP 的设备选择不正确");
  check(document.body.innerText.includes("设备未启用密保问题"),"已知空题号未区分");
  select(3);await until(()=>button("一键生成重置二维码")?.disabled,"没有 MAC 时仍可申请");
  select(1);await until(()=>!button("一键生成重置二维码")?.disabled,"无法重新选择设备");
  blocked=true;button("一键生成重置二维码")!.click();await until(()=>pending,"申请未到接口");
  render(wired);await until(()=>document.body.innerText.includes("eth0"),"网卡未切换");
  pending!();await new Promise(done=>setTimeout(done,30));check(!picture(),"旧网卡的迟到响应覆盖当前网卡");
  blocked=false;await read();check(body[body.length-1].source===wired.ip,"请求未绑定新网卡");
  render(wired,true);await until(()=>!picture()&&!button("一键生成重置二维码"),"打码时仍显示设备材料");
  candidates=[];render();await until(()=>button("发现摄像头"),"未显示发现入口");
  button("发现摄像头")!.click();await until(()=>button("一键生成重置二维码"),"发现结果丢失设备或 MAC");
  check(discoveryBody.ip===wlan.ip && discoveryBody.adapter===wlan.name,"发现未绑定选定网卡");
  await read();check(body[body.length-1].mac==="aa-bb-cc-dd-ee-fe","发现后丢失 MAC");
  for(const ip of ["0.0.0.0","192.0.2.20"]) {
    candidates=[{...device,ip}];render();
    await until(()=>document.querySelector("select")?.selectedOptions[0]?.textContent?.includes(ip),"无管理地址设备显示失败");
    check(!button("认证并读取设备二维码"),"无管理地址仍提供邮箱认证");
    summary("更多找回方式（XML / 电脑直传 / 手工原文）").click();
  summary("从设备读取恢复邮箱二维码").click();
    check(document.body.innerText.includes("需要可用的局域网管理地址"),"缺少邮箱地址不可用提示");
    await read();
    check(body[body.length-1].mac==="aa-bb-cc-dd-ee-fe","邮箱地址问题阻断了 MAC 申请");
  }
  candidates=[{...device,ip:"192.168.1.80",vendor:"大华",method:"DHIP"}];render();
  await until(()=>document.body.innerText.includes("ConfigTool"),"未显示大华指引");
  check(!button("一键生成重置二维码") && button("打开官方指引")?.offsetWidth && !document.body.innerText.includes("生成官方入口二维码"),"非海康流程显示错误");
  document.body.dataset.result="RECOVERY_PASS";
}
exercise().catch(error=>{document.body.dataset.result=String(error);});
