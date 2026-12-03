import {createRoot} from "react-dom/client";
import {useState} from "react";
import DropNotices,{type DropNotice,markTextSeen} from "../src/DropNotices";
const items:DropNotice[]=[
 {id:"allow",peer:"工程宝 · 10.0.0.8",kind:"file",status:"pending",size:524288},
 {id:"deny",peer:"手机 · 10.0.0.9",kind:"text",status:"pending",size:172},
 {id:"old",peer:"旧设备",kind:"text",status:"done",size:10},
 {id:"new",peer:"新设备",kind:"text",status:"done",size:8},
];
const decisions:string[]=[];let opened=0;
markTextSeen("old");
function App(){
 const [visible,setVisible]=useState(false);
 return <><button onClick={()=>setVisible(!visible)}>切换打码</button>{visible&&<DropNotices read={async()=>items} decide={async(id,yes)=>{decisions.push(id+":"+yes);items.splice(items.findIndex(i=>i.id===id),1)}} open={()=>{opened++}}/>}</>
}
const root=document.querySelector("#root")!;createRoot(root).render(<App/>);
const text=()=>root.textContent||"";
async function until(test:()=>boolean){for(let i=0;i<200;i++){if(test())return;await new Promise(r=>setTimeout(r,10))}throw Error("收件卡状态不符："+text())}
async function click(label:string,id=0){let b:HTMLButtonElement|undefined;await until(()=>!!(b=Array.from(root.querySelectorAll("button")).filter(b=>b.textContent===label&&!b.disabled)[id]));b!.click()}
(async()=>{
 await until(()=>text().includes("切换打码"));if(text().includes("工程宝"))throw Error("打码时泄露对方");
 await click("切换打码");await until(()=>text().includes("512 KiB")&&text().includes("收到 1 条文字"));
 await click("接收");await until(()=>!text().includes("工程宝"));
 await click("拒绝");await until(()=>!text().includes("10.0.0.9"));
 await click("查看文字");await until(()=>opened===1&&!text().includes("收到 1 条文字"));
 if(decisions.join(",")!=="allow:true,deny:false")throw Error("收件确认路由错误");
 document.body.dataset.result="DROP_NOTICE_PASS";
})().catch(e=>document.body.dataset.result=String(e))
