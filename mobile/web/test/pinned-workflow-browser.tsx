// Exercise the shipping navigation against two successive networks with the same subnet.
import type {Adapter,Device} from "../src/types";
const wifi:Adapter={name:"wlan0",ip:"192.168.120.4",prefix:24,gateway:"192.168.120.1",networkId:"11",transport:"wifi"};
let adapter=wifi;
const camera:Device={ip:"192.168.120.64",name:"固定卡测试机",mac:"02:00:00:00:00:32",serial:"TESTCAM009",vendor:"hikvision",method:"SADP",state:"online",activated:"true"};
let openSourceSeen = "";
window.NetPulseNative={
 getNetwork:()=>JSON.stringify({interfaces:[adapter],dns:[]}),
 getWifi:()=>JSON.stringify({enabled:true,results:[],timestamp:0}),
 getConnection:()=>JSON.stringify({port:location.port,token:"test"}),
 getPreference:(key:string)=>key==="openSourceNotice" ? openSourceSeen : "",
 setPreference:(key:string,value:string)=>{if(key==="openSourceNotice")openSourceSeen=value;return true;},
} as typeof window.NetPulseNative;
const calls:string[]=[];
class XHR {
 status=200;responseText="";onload=()=>{};path="";abort(){}setRequestHeader(){}open(_:string,url:string){this.path=url.slice(5);}
 send(body?:string){
  let result:unknown={};
  if(this.path==="project")result={id:"station",name:"测试现场"};
  if(this.path==="discover")result={completed:true,devices:[camera],warnings:[],adapter:adapter.name,ip:adapter.ip};
  if(this.path==="probe"){const p=JSON.parse(body||"{}");if(p.host!==camera.ip||p.adapter!==wifi.name||p.networkID!==wifi.networkId)throw Error("固定设备探测网卡错误");result={method:"ICMP",online:true,ms:1};}
  if(this.path==="specs"||this.path.indexOf("manual")===0)result=[];
  calls.push(this.path);this.responseText=JSON.stringify(result);setTimeout(()=>this.onload(),0);
 }
}
window.XMLHttpRequest=XHR as unknown as typeof XMLHttpRequest;
const root=document.getElementById("root")!;
async function wait(fn:()=>boolean, why:string){
 for(let i=0;i<160;i++){if(fn())return;await new Promise(resolve=>setTimeout(resolve,25));}throw Error(why);
}
const visibleButton=(name:string)=>Array.from(root.querySelectorAll<HTMLButtonElement>("button")).find(b=>b.textContent?.trim()===name && b.getClientRects().length>0);
async function click(name:string){await wait(()=>!!visibleButton(name) && !visibleButton(name)!.disabled,"未找到可用按钮 "+name);visibleButton(name)!.click();}
async function run(){
 await import("../src/main");
 const notice = '[role="dialog"][aria-label="免费开源说明"]';
 await wait(()=>!!root.querySelector(notice)?.textContent?.includes("在原交易平台申请退款"),"未显示免费开源说明");
 const back = new Event("netpulse-hardware-back", { cancelable: true });
 if (window.dispatchEvent(back)) throw Error("安卓返回未由开源说明处理");
 await wait(()=>openSourceSeen==="seen" && !root.querySelector(notice),"关闭说明后未保存设备偏好");
 await wait(()=>root.innerText.includes("测试现场"),"现场未加载");
 await click("无线与扫描");await click("设备扫描");await click("多协议发现");await click("固定设备");
 await wait(()=>root.querySelector(".pinned-device")?.textContent?.includes(camera.serial!)||false,"固定卡缺少序列号");
 await click("现场诊断");await wait(()=>Array.from(root.querySelectorAll("input")).some(n=>n.value===camera.ip),"Ping 未带入地址");
 await click("开始检测");await wait(()=>calls.includes("probe"),"Ping 未使用当前固定设备");
 await click("交换机 / 监控");await click("监控墙与救砖");
 await wait(()=>Array.from(root.querySelectorAll("input")).some(n=>n.value.includes(camera.ip)),"巡检未带入设备");
 await click("现场诊断");
 await click("忘记密码");
 await wait(()=>root.querySelector(".camera-fields")?.textContent?.includes(camera.serial!)||false,"找回未带入设备身份");
 adapter={...wifi,transport:"ethernet",networkId:"42",name:"eth1"};window.dispatchEvent(new CustomEvent("netpulse-network"));
 await wait(()=>root.innerText.includes("来自上一个网络"),"切网后旧卡仍然有效");
 if(Array.from(root.querySelectorAll<HTMLElement>(".camera-fields")).some(n=>n.getClientRects().length>0&&n.textContent?.includes(camera.serial!)))throw Error("旧恢复目标未清除");
 if(calls.some(p=>p.indexOf("sadp-")>=0 || p==="cctv/apply"))throw Error("自动执行设备写入");
 document.body.dataset.result="PIN_WORKFLOW_PASS";
}
run().catch(e=>document.body.dataset.result=String(e)+" 画面 "+root.innerText.slice(-650)+" 请求 "+calls.join(","));
