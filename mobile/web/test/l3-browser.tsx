import {createRoot} from "react-dom/client";
import {L3Inventory,type L3API,type L3Device} from "../src/L3Inventory";
let starts=0,stops=0,saved:L3Device[]=[];
const row:L3Device={ip:"10.11.12.8",mac:"",vendor:"",name:"IPC",kind:"",segment:"10.11.12.0/24",interface:"",port:"",open:[554],rtt:6,evidence:["L3-TCP","L3-ONVIF"],urls:[]};
const api:L3API={
 candidates:async()=>["10.11.12.0/24"],
 start:async (c)=>{if(c.scope!=="10.11.12.0/24"||!c.confirmed)throw Error("无效现场范围");starts++},
 status:async()=>({running:starts>stops,done:starts,total:starts,started:starts?"now":"",devices:starts?[row]:[],routes:[],error:"",report:""}),
 stop:async()=>{stops++},
};
const root=document.querySelector("#root")!;
createRoot(root).render(<L3Inventory api={api} exportRows={v=>{saved=v}}/>);
const button=(text:string)=>Array.from(root.querySelectorAll("button")).find(b=>b.textContent===text&&!b.disabled);
async function click(text:string){for(let i=0;i<200;i++){const b=button(text);if(b){b.click();return};await new Promise(resolve=>setTimeout(resolve,12))}throw Error("缺少按钮"+text)}
(async()=>{
 await click("读取本机候选网段");await click("10.11.12.0/24");await click("开始盘点所选现场");await click("停止三层盘点");
 if(stops!==1||starts!==1||!root.textContent?.includes("L3-ONVIF"))throw Error("任务与证据不一致");
 await click("导出当前筛选清单");if(saved.length!==1||saved[0].ip!==row.ip)throw Error("导出证据不一致");
 document.body.dataset.result="L3_PASS";
})().catch(e=>{document.body.dataset.result=String(e)});
