import {useState} from "react";
import {createRoot} from "react-dom/client";
import OccupancyCheck from "../src/OccupancyCheck";
import type {Adapter} from "../src/types";
const a:Adapter={name:"wlan0",ip:"192.0.2.25",prefix:24,networkId:"test",gateway:"192.0.2.1"};
let state="observed";
window.NetPulseNative={getConnection:()=>JSON.stringify({port:location.port,token:"fixture"})} as typeof window.NetPulseNative;
class XHR {
  responseText=""; status=200; onload=()=>{}; abort(){} setRequestHeader(){} open(){}
  send(body:string){
    const v=JSON.parse(body);
    if(v.adapter!==a.name||v.ip!==a.ip||v.networkID!==a.networkId||v.site!=="station"||v.target!=="192.0.2.83")throw Error("未绑定现场与网卡");
    const e={ip:v.target,adapter:v.adapter,at:"2026-01-01T03:01:00Z",state,neighbor:"未获取",current:state==="observed"?["TCP/80 端口已连接"]:[],history:"",reservation:state==="recorded"?"已预留 · 大厅":"",detail:""};
    this.responseText=JSON.stringify(e);setTimeout(()=>this.onload(),10);
  }
}
window.XMLHttpRequest=XHR as unknown as typeof XMLHttpRequest;
function Fixture(){
 const [target,change]=useState("192.0.2.83");
 return <><button onClick={()=>change("192.0.2.84")}>更换目标</button><OccupancyCheck site="station" adapter={a} target={target}/></>;
}
const root=document.getElementById("root")!;
createRoot(root).render(<Fixture/>);
async function wait(fn:()=>boolean){
 for(let i=0;i<120;i++){if(fn())return;await new Promise(resolve=>setTimeout(resolve,20));}
 throw Error("未显示预期结果");
}
async function run(){
 await wait(()=>!!root.querySelector(".entry button"));
 for(const row of [["observed","本轮观测到占用"],["recorded","当前在线状态待核对"],["quiet","本轮未发现占用"],["incomplete","检测未完成"]]){
   state=row[0];(root.querySelector(".entry button") as HTMLButtonElement).click();await wait(()=>root.innerText.includes(row[1]));
 }
 (root.querySelector("button") as HTMLButtonElement).click();await wait(()=>!root.innerText.includes("检测未完成"));
 document.body.dataset.result="OCCUPANCY_PASS";
}
run().catch(err=>document.body.dataset.result=String(err));
