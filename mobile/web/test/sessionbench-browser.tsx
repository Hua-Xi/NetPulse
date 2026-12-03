import {createRoot} from "react-dom/client";
import SessionBench from "../src/SessionBench";

const el=document.getElementById("root")!;
const root=createRoot(el);
const calls:string[]=[];
let sequence=0;
let copied="";
window.NetPulseNative={
  getConnection:()=>JSON.stringify({port:location.port,token:"test"}),
  copyText:(text:string)=>{copied=text;},
} as typeof window.NetPulseNative;
let running=false;
class FakeXHR{
  url="";responseText="";status=200;onload=()=>{};
  open(_:string,url:string){this.url=url;}
  setRequestHeader(){}
  send(body:string){
    const name=this.url.split("/").pop()!,q=JSON.parse(body);calls.push(name);
    const sink={running,listen:"192.168.2.10",ports:4,basePort:19100,active:0};
    let value:unknown;
    switch (name){
      case "open": value={view:"page-"+(++sequence)};break;
      case "close":running=false;value=true;break;
      case "status":value={sink,probe:{phase:"idle",running:false,failures:0,samples:0,total:0}};break;
      case "sink":
        if(q.adapter!=="eth0" || q.source!==sink.listen || !q.view)throw Error("绑定了错误的网卡");
        running=true;value={sink:{...sink,running:true},token:"010101"};break;
      case "simulate":
        if(q.target!==2000)throw Error("移动端缺省目标错误");
        value={peak:1400,steps:15,elapsedSeconds:30,fused:true,reason:"模拟容量不足"};break;
      default:throw Error("意外调用 "+name);
    }
    this.responseText=JSON.stringify(value);setTimeout(()=>this.onload(),0);
  }
}
window.XMLHttpRequest=FakeXHR as unknown as typeof XMLHttpRequest;
const btn=(text:string)=>Array.from(el.querySelectorAll("button")).find(b=>b.textContent?.trim()===text&&!b.disabled);
async function until(check:()=>unknown){
  for(let i=0;i<100;i++){if(check())return;await new Promise(r=>setTimeout(r,15));}
  throw Error("页面未就绪 "+el.textContent);
}
async function exercise(){
  root.render(<SessionBench site="甲" masked={false} adapter={{ip:"192.168.2.10",name:"eth0",prefix:24,gateway:"192.168.2.1"}}/>);
  await until(()=>btn("本机接收端"));btn("本机接收端")!.click();
  await until(()=>btn("开启本机接收端"));btn("开启本机接收端")!.click();
  await until(()=>btn("确认执行"));if(calls.includes("sink"))throw Error("未确认即监听");
  btn("确认执行")!.click();
  await until(()=>btn("复制地址"));btn("复制地址")!.click();
  await until(()=>copied==="192.168.2.10:19100");btn("复制口令")!.click();await until(()=>copied==="010101");
  btn("离线模拟")!.click();await until(()=>btn("计算离线阶梯"));if(!running)throw Error("切页停止了后台接收端");
  const start=calls.length;
  btn("计算离线阶梯")!.click();await until(()=>el.textContent?.includes("模拟稳定峰值 1400"));
  if(calls.slice(start).join(",")!=="simulate")throw Error("离线模型触发诊断连接");
  btn("本机接收端")!.click();
  await until(()=>btn("紧急停止"));btn("紧急停止")!.click();await until(()=>!running);
  root.unmount();
}
exercise().then(()=>document.body.dataset.result="BENCH_PASS",e=>document.body.dataset.result=String(e));
