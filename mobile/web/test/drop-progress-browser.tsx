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
let stops=0,starts=0;
let records=items;
let active=false;
const discovery:boolean[]=[];
const api = {
 start:async()=>{starts++;active=true;},
 stop:async()=>{stops++;active=false;},
 status:async()=>({active,items:records,addresses:[],self:{pinHint:"1234"}}),
 discoveryActive:value=>discovery.push(value),
} as DropAPI;
const root = document.querySelector("#root")!;
const first=createRoot(root);
first.render(<DropPanel api={api}/>);
(async()=>{
  for(let n=0;n<200 && root.querySelectorAll("article").length<4;n++){
    await new Promise(resolve=>setTimeout(resolve,10));
  }
  const received=Array.from(root.querySelectorAll('[aria-label="收件箱"] article')).map(e=>e.textContent||"");
  const sent=Array.from(root.querySelectorAll('[aria-label="发件记录"] article')).map(e=>e.textContent||"");
  if(received.length!==3 || sent.length!==1 || !received[0].includes("已接收 4.0 MiB / 共 24.0 MiB") ||
     !received[0].includes("临时文件已清理") || !received[0].includes("请发送方重新发送") ||
     !sent[0].includes("本机已提交 4.0 MiB") || sent[0].includes("临时文件") ||
     !received[1].includes("临时文件清理失败") || received[1].includes("已清理") ||
     !received[2].includes("已接收 0 B") || received[2].includes("临时文件")){
    throw Error("快传的进度或清理结果不符");
  }
  if(starts!==0)throw Error("快传页面挂载时自动开启监听");
  if(!root.querySelector<HTMLInputElement>('input[type="checkbox"]')?.checked)throw Error("快传应默认切页后继续监听");
  first.unmount();
  if(stops!==0)throw Error("默认切页后监听被关闭");
  records=[];
  const second=createRoot(root);
  second.render(<DropPanel api={api}/>);
  for(let n=0;n<200&&!root.querySelector('[aria-label="收件箱"]');n++)await new Promise(resolve=>setTimeout(resolve,10));
  if(!root.querySelector('[aria-label="收件箱"]')?.textContent?.includes("对方发来的文字、链接、APK 或海康回执 XML 会显示在这里"))throw Error("收件箱空态缺失");
  const enable=Array.from(root.querySelectorAll("button")).find(button=>button.textContent?.startsWith("开启快传监听"));
  if(!enable)throw Error("未找到显式开启快传按钮");
  if(starts!==0)throw Error("刷新收件箱意外开启监听");
  enable.click();
  if(Number(starts)!==1)throw Error("点击开启没有启动快传");
  for(let n=0;n<200 && discovery.filter(Boolean).length<2;n++)await new Promise(resolve=>setTimeout(resolve,10));
  if(discovery.filter(Boolean).length<2)throw Error("监听状态轮询没有续租组播锁");
  Array.from(root.querySelectorAll("button")).find(button=>button.textContent==="关闭快传监听")!.click();
  for(let n=0;n<200 && discovery[discovery.length-1]!==false;n++)await new Promise(resolve=>setTimeout(resolve,10));
  if(Number(stops)!==1 || discovery[discovery.length-1]!==false)throw Error("关闭监听后没有释放快传组播租约");
  root.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
  second.unmount();
  if(Number(stops)!==2)throw Error("关闭后台监听后离开未停服");
  document.body.dataset.result="DROP_PROGRESS_PASS";
})().catch(e=>document.body.dataset.result=String(e));
