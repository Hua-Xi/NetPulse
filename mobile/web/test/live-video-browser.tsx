import {createRoot} from "react-dom/client";
import LiveVideo from "../src/LiveVideo";
import type {Camera} from "../src/cctvWall";
import type {Native} from "../src/types";
const target:Camera={url:"http://192.168.1.42",channel:1,vendor:"hikvision",user:"",password:""};
const rtsp="rtsp://192.168.1.42:554/Streaming/Channels/102",note="建议将子码流改为 H.264/MJPEG 或用电脑/现代手机查看";
let status:any={active:false,fps:0,mbps:0},stopped=0,copied="",photo="",modeOK=false;
window.NetPulseNative={getConnection:()=>JSON.stringify({port:location.port,token:"test"}),readManagedSecret:()=>JSON.stringify({user:"owner",password:"local-fixture"}),
 copyText:(s:string)=>{copied=s},saveCameraImage:(s:string)=>{photo=s}} as unknown as Native;
class FakeXHR {
 path="";responseText="";status=200;onload?:()=>void;
 open(_:string,path:string){this.path=path.split("/").pop()!}
 setRequestHeader(){}
 send(data?:string){const body=data?JSON.parse(data):{};let result:any;
 switch(this.path){
 case "start":modeOK=body.device.user==="owner"&&body.device.password==="local-fixture"&&!body.main&&!body.h264;
 status={active:true,id:"fixture",rtsp,mode:"MJPEG",codec:"JPEG",width:1280,height:720,fps:3,mbps:1};break;
 case "capture":result={image:"data:image/jpeg;base64,TEST"};break;
 case "stop":stopped++;status={...status,active:false};break;
 }
 this.responseText=JSON.stringify(result||status);setTimeout(()=>this.onload?.(),1)}
}
window.XMLHttpRequest=FakeXHR as unknown as typeof XMLHttpRequest;
const host=document.getElementById("root")!,root=createRoot(host);
const render=()=>root.render(<LiveVideo site="test" devices={[target]}/>);
const button=(s:string)=>Array.from(host.querySelectorAll("button")).find(b=>b.textContent===s);
async function wait(f:()=>unknown){for(let i=0;i<150;i++){if(f())return;await new Promise(r=>setTimeout(r,20))}throw Error(host.innerText)}
async function test(){render();await wait(()=>button("开始预览"));
 const mode=host.querySelectorAll("select")[2];mode.value="compat";mode.dispatchEvent(new Event("change",{bubbles:true}));await new Promise(r=>setTimeout(r,20));
 button("开始预览")!.click();await wait(()=>host.querySelector('img[alt="实时兼容画面"]'));if(!modeOK)throw Error("credential or default-stream mismatch");
 button("高清抓拍存相册")!.click();await wait(()=>photo.endsWith("TEST"));
 root.render(<span>其他页面</span>);await wait(()=>host.innerText==="其他页面");if(stopped)throw Error("切页中断");
 render();await wait(()=>button("停止预览"));button("停止预览")!.click();await wait(()=>stopped===1);
 status={...status,error:note};await wait(()=>host.innerText.includes(note));button("复制 RTSP 地址")!.click();if(copied!==rtsp)throw Error("复制地址错误");
 document.body.dataset.result="LIVE_VIDEO_PASS";
}
test().catch(e=>{document.body.dataset.result=String(e)});
