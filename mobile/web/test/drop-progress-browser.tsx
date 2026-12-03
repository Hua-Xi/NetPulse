// SPDX-License-Identifier: GPL-3.0-only
import {createRoot} from "react-dom/client";
import DropPanel,{type DropAPI} from "../src/DropPanel";

const sample = {kind:"file",status:"failed",peer:"测试设备",size:24*1048576,bytes:4*1048576,rate:0};
const items = [
  {...sample,id:"rx",name:"失败文件",direction:"in",partialFile:"removed",detail:"传输连接提前关闭"},
  {...sample,id:"tx",name:"发送文件",direction:"out"},
  {...sample,id:"cleanup",name:"残留文件",direction:"in",partialFile:"cleanupFailed"},
  {...sample,id:"early",name:"接收前失败",direction:"in",bytes:0}
];
const api = {start:async()=>{},stop:async()=>{},status:async()=>({active:false,items})} as DropAPI;
const root = document.querySelector("#root")!;
createRoot(root).render(<DropPanel api={api}/>);
(async()=>{
  for(let n=0;n<200 && root.querySelectorAll("article").length<4;n++){
    await new Promise(resolve=>setTimeout(resolve,10));
  }
  const rows=Array.from(root.querySelectorAll("article")).map(e=>e.textContent||"");
  if(rows.length!==4 || !rows[0].includes("已接收 4.0 MiB / 共 24.0 MiB") ||
     !rows[0].includes("临时文件已清理") || !rows[0].includes("请发送方重新发送") ||
     !rows[1].includes("本机已提交 4.0 MiB") || rows[1].includes("临时文件") ||
     !rows[2].includes("临时文件清理失败") || rows[2].includes("已清理") ||
     !rows[3].includes("已接收 0 B") || rows[3].includes("临时文件")){
    throw Error("快传的进度或清理结果不符");
  }
  document.body.dataset.result="DROP_PROGRESS_PASS";
})().catch(e=>document.body.dataset.result=String(e));
