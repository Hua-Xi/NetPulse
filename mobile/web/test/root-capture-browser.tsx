import {useState} from "react";
import {createRoot} from "react-dom/client";
import RootPanel from "../src/RootPanel";
const el=document.getElementById("root")!;
let running=false,started=0,saved="",fetched=0;
const raw=btoa("verified fixture PCAPNG");
window.NetPulseNative={
  getConnection:()=>JSON.stringify({port:location.port,token:"test"}),
  saveFieldDocument:(kind:string,data:string)=>{if(kind!=="pcapng")throw Error("保存类型错误");saved=data;}
} as typeof window.NetPulseNative;
class FakeXHR{
 url="";method="";status=200;responseText="";onload=()=>{};
 open(method:string,url:string){this.method=method;this.url=url;}
 setRequestHeader(){}
 send(){
  let value:unknown;
  const path=new URL(this.url,location.href);
  switch(path.pathname){
   case "/api/root/status":value={available:true,enabled:true};break;
   case "/api/root/capture-start":started++;running=true;value={running:true,revision:1};break;
   case "/api/root/capture-status":{
    if(this.method!=="GET")throw Error("未使用状态 GET");
    const after=Number(path.searchParams.get("after"));
    value={key:started?"eth0":"",running,revision:started,result:{bytes:started?176:0,frames:started?2:0,
     rows:started&&after<2?[{number:1,length:60,protocol:"ARP",at:1,source:"00:11:22:33:44:55",destination:"广播"},{number:2,length:68,protocol:"TCP",at:2,source:"192.0.2.2",destination:"192.0.2.10"}]:[]}};
    break;
   }
   case "/api/root/capture-result":value={key:"eth0",running:false,revision:1,result:{frames:2}};break;
   case "/api/activities/stop":running=false;value=true;break;
   case "/api/root/capture-file":fetched++;value=raw;break;
   default:throw Error(path.pathname);
  }
  this.responseText=JSON.stringify(value);setTimeout(()=>this.onload(),0);
 }
}
window.XMLHttpRequest=FakeXHR as unknown as typeof XMLHttpRequest;
function App(){const [show,setting]=useState(true);return <><button onClick={()=>setting(!show)}>切页</button>{show&&<RootPanel masked={false} adapter={{ip:"192.0.2.10",name:"eth0",gateway:"192.0.2.1",prefix:24}}/>}</>}
createRoot(el).render(<App/>);
const button=(name:string)=>Array.from(el.querySelectorAll("button")).find(b=>b.innerText===name&&!b.disabled);
async function wait(check:()=>unknown){for(let i=0;i<180;i++){if(check())return;await new Promise(r=>setTimeout(r,15));}throw Error("等待 UI 超时："+el.innerText);}
async function run(){
 const actionSelect=()=>Array.from(el.querySelectorAll("select")).find(s=>Array.from(s.options).some(o=>o.value==="radar"));
 await wait(()=>actionSelect());
 const select=actionSelect()!;select.value="radar";select.dispatchEvent(new Event("change",{bubbles:true}));
 await wait(()=>el.querySelector('input[type=checkbox]'));
 el.querySelector<HTMLInputElement>('input[type=checkbox]')!.click();
 button("开始检测")!.click();
 await wait(()=>el.textContent?.includes("抓包摘要 · 2 帧"));
 button("切页")!.click();await wait(()=>!el.querySelector("select"));
 if(!running||fetched)throw Error("切页中断监听或取出载荷");
 button("切页")!.click();await wait(()=>el.textContent?.includes("抓包摘要 · 2 帧"));
 Array.from(el.querySelectorAll("summary")).find(s=>s.textContent?.includes("抓包摘要"))!.click();
 await wait(()=>el.innerText.includes("192.0.2.2 → 192.0.2.10"));
 button("停止抓包")!.click();await wait(()=>button("保存本次 PCAPNG"));
 if(fetched||started!==1)throw Error("重复启动或提前读取文件");
 button("保存本次 PCAPNG")!.click();await wait(()=>saved===raw);
}
run().then(()=>document.body.dataset.result="CAPTURE_PASS",e=>document.body.dataset.result=String(e));
