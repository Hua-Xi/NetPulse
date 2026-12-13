// SPDX-License-Identifier: GPL-3.0-only
// Use the actual mobile shell so network callbacks and saved state are exercised together.
const home={name:"wlan0",ip:"192.0.2.100",gateway:"192.0.2.1",prefix:24,networkId:"first",transport:"wifi"};
let network:unknown = {interfaces:[home],dns:[]};
const prefs:Record<string,string>={openSourceNotice:"seen"};
window.NetPulseNative={
 getConnection:()=>JSON.stringify({port:location.port,token:"fixture"}),
 getNetwork:()=>JSON.stringify(network),
 getPreference:k=>prefs[k]||"",
 setPreference:(k,v)=>{prefs[k]=v;return true}
} as typeof window.NetPulseNative;
let late:(()=>void)|undefined;
let slow=false;
class Core {
  status=200;path="";responseText="";
  onload=()=>{};
  // A reply may be queued before the page sends abort.
  abort(){}
  setRequestHeader(){}
  open(_:string,path:string){this.path=path.slice(5).split("?")[0];}
  send(){
    let reply:unknown={};
    if(this.path==="project")reply={id:"station",name:"南门",createdAt:"2026-11-03"};
    if(this.path==="probe")reply={method:"ICMP",online:true,detail:"上个目标在线",ms:17};
    if(this.path==="diagnose")reply={stages:["网关","DNS","TCP/TLS","首字节"].map(name=>({
      name,ok:true,status:"passed",detail:"测试通过",ms:16
    }))};
    this.responseText=JSON.stringify(reply);
    if(this.path==="diagnose"&&slow)late=()=>this.onload();
    else setTimeout(()=>this.onload(),0);
  }
}
window.XMLHttpRequest=Core as unknown as typeof XMLHttpRequest;
const root=document.getElementById("root")!;
const tick=()=>new Promise(done=>setTimeout(done,18));
const has=(s:string)=>root.innerText.includes(s);
async function wait(condition:()=>boolean, step:string) {
 for(let i=0;i<120;i++){if(condition())return;await tick();}
 throw Error(step);
}
async function click(title:string) {
 const get=()=>Array.from(root.querySelectorAll("button")).find(b=>b.textContent?.includes(title)&&b.getClientRects().length&&!b.disabled);
 await wait(()=>!!get(),"按钮："+title);
 get()!.click();
 await tick();
}
function field(label:string) {
 const input=Array.from(root.querySelectorAll("label")).find(l=>l.textContent?.includes(label))?.querySelector("input");
 if(!input)throw Error("字段："+label);
 return input;
}
function edit(label:string,value:string) {
 const input=field(label);
 Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value")!.set!.call(input,value);
 input.dispatchEvent(new Event("input",{bubbles:true}));
}
function publish(interfaces:unknown) {
 network={interfaces,dns:[]};
 window.dispatchEvent(new Event("netpulse-network"));
}
const count=()=>root.querySelectorAll(".stage").length;
async function run() {
 await import("../src/main");
 await wait(()=>has("南门")&&has(home.ip),"初始化");
 document.documentElement.setAttribute("data-theme","light");
 const ask = document.querySelector(".network-card .hero-content > button")!;
 const style = getComputedStyle(ask);
 if(style.color !== "rgb(239, 248, 237)" || style.backgroundColor !== "rgb(39, 69, 64)")
   throw Error("户外模式首页 AI 按钮在深色网卡区域对比度不足");
 document.documentElement.setAttribute("data-theme","dark");
 await click("一键轻体检");
 await wait(()=>has("上个目标在线"),"读取轻体检");
 edit("目标 IP","192.0.2.31");
 await wait(()=>!has("上个目标在线"),"修改目标后撤回轻体检");
 await click("网络分层诊断");
 edit("HTTP(S) 目标","http://192.0.2.31/");
 await click("开始检测");
 await wait(()=>count()===4,"初次分层诊断");
 edit("HTTP(S) 目标","http://192.0.2.32/");
 await wait(()=>count()===0,"改变网址撤回结论");
 slow=true;
 await click("开始检测");
 await wait(()=>!!late,"保持一个旧请求");
 edit("HTTP(S) 目标","http://192.0.2.33/");
 late!(); await tick();
 if(count()||has("检测于"))throw Error("已取消请求覆盖新目标");
 slow=false;
 await click("开始检测");
 await wait(()=>count()===4,"重新检测");
 await click("无线与扫描");
 await click("现场诊断");
 await wait(()=>count()===4,"同一网络恢复上次结果");
 publish([{...home,networkId:"other"}]);
 await wait(()=>!count()&&!has("检测于"),"切网串用旧诊断");
 network={interfaces:[],dns:[],mobilePaused:true};
 window.dispatchEvent(new Event("netpulse-network"));
 await wait(()=>has("移动网络已暂停")&&!has(home.ip)&&!has(home.gateway),"移动数据暂停清除旧地址");
 publish(null);
 await wait(()=>has("重试连接")&&!has(home.ip)&&!has("接口已连接"),"断网清空接口");
 publish([{...home,ip:"198.51.100.50",gateway:"198.51.100.1",networkId:"new"}]);
 await wait(()=>has("198.51.100.50")&&!has("重试连接"),"恢复新接口");
 document.body.dataset.result="DIAG_SCOPE_PASS";
}
run().catch(e=>document.body.dataset.result=String(e)+" "+root.innerText.slice(-250));
