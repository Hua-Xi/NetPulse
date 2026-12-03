import React from "react";
import {createRoot} from "react-dom/client";
import {SharedXMLPreview,useSharedRecoveryXML,type SharedXML} from "../src/SharedRecoveryXML";
import {RecoveryMaterials} from "../src/HikRecovery";
import {makeQR} from "../src/recoveryQR";
import {deviceKey} from "../src/deviceIdentity";
import type {Device} from "../src/types";
const first: Device={ip:"10.20.30.1", mac:"02:01:02:03:04:01",serial:"SERIAL-A",name:"A",vendor:"",method:"fixture",state:"online"};
const second={...first,mac:"02:01:02:03:04:02",serial:"SERIAL-B",name:"B"};
const raw="\xef\xbb\xbf<?xml version=\"1.0\"?>\r\n<Receipt><DeviceSN>SERIAL-B</DeviceSN></Receipt>\r\n";
let current: Partial<SharedXML>={id:"cold", name:"cold.xml", data:btoa(raw)};
const challenge = btoa("0123456789+".repeat(12)), serial = "DS-" + "C".repeat(24) + "D62346169";
const name = "D62346169.xml", original = btoa(challenge + serial);
// The unpadded challenge has no delimiter before this unfamiliar model prefix.
const pairedSerial = "X+?/&#" + "Q".repeat(21) + "D62346169", pairedData = btoa(challenge + pairedSerial);
const item = {kind:"xml", vendor:"hikvision", serial:pairedSerial, mediaType:"application/xml", name, size:212, etag:"fixture", sha256:"a".repeat(64), source:"vendor-export"};
let saved: string[] = [], shared: string[] = [], savedPicture = "", picked: Device | undefined;
let chosen = original;
window.NetPulseNative={
 getConnection:()=>JSON.stringify({port:location.port,token:"fixture"}),
 sharedRecoveryXml:()=>JSON.stringify(current),
 dismissSharedXml:(_:string,id:string)=>{if(current.id===id)current={};return "{}";},
 shareRecoveryXml:(...args:string[])=>{shared=args;window.dispatchEvent(new CustomEvent("netpulse-document",{detail:"{}"}));},
 saveQrImage:(data:string)=>{savedPicture=data;window.dispatchEvent(new CustomEvent("netpulse-qr-saved",{detail:"二维码已保存至相册"}));},
 pickRecoveryXml:()=>window.dispatchEvent(new CustomEvent("netpulse-recovery-xml",{detail:JSON.stringify({name,data:chosen})})),
 saveRecoveryFile:(...args:string[])=>{saved=args;window.dispatchEvent(new CustomEvent("netpulse-document",{detail:"{}"}));},
} as typeof window.NetPulseNative;
class CheckXML {
 responseText=""; status=200; onload=()=>{}; setRequestHeader(){}
 path="";
 open(method:string,url:string){if(method!=="POST")throw Error("unexpected method");this.path=url;}
 send(value:ArrayBuffer|string){
   if(this.path === "/api/link/recovery/list") this.responseText=JSON.stringify({documents:[item],session:"paired"});
   else if(this.path === "/api/link/recovery/xml") this.responseText=JSON.stringify({data:pairedData,mediaType:"application/xml"});
   else if(this.path.split("?")[0] === "/api/link/recovery/check-xml" && value instanceof ArrayBuffer) {
     const bytes=new Uint8Array(value);
     let binary="";for(let i=0;i<bytes.length;i++)binary+=String.fromCharCode(bytes[i]);
     if(btoa(binary)===pairedData && this.path.endsWith("?serial="+encodeURIComponent(pairedSerial))) this.responseText=JSON.stringify({format:"hikvision-400",root:"",size:212,serial:pairedSerial,challenge});
     else if(btoa(binary)===original && !this.path.includes("?")) this.responseText=JSON.stringify({format:"hikvision-400",root:"",size:212,serial,challenge});
     else if(binary===raw || binary.slice(0,2)==="\xff\xfe") this.responseText=JSON.stringify({format:"xml",root:"Receipt",size:bytes.length});
     else {this.status=400;this.responseText=JSON.stringify({error:"无法识别的 XML 申请材料。"});}
   } else throw Error("unexpected request " + this.path);
   setTimeout(()=>this.onload(),5);
 }
}
window.XMLHttpRequest=CheckXML as unknown as typeof XMLHttpRequest;
function App() {
 const [file,close]=useSharedRecoveryXML();
 return file ? <SharedXMLPreview file={file} devices={[first,second]} onSelect={d=>{picked=d;}} onDismiss={close}/> : <p>empty</p>;
}
const root=createRoot(document.getElementById("root")!);
const text=()=>document.body.textContent || "";
const btn=(label:string)=>Array.from(document.querySelectorAll("button")).find(b=>b.textContent===label)!;
async function until(assertion:()=>boolean){for(let i=0;i<200;i++){if(assertion())return;await new Promise(r=>setTimeout(r,10));}throw Error("timeout " + text());}
async function check400(saveLabel:string, expectedSerial=serial, expectedData=original) {
 await until(()=>text().includes("海康 400 申请文件（纯文本格式）") && text().includes(expectedSerial) && text().includes("212 字节"));
 if(document.querySelector('img[alt="文件申请串二维码"]'))throw Error("旧二维码未清除");
 btn("将此文件申请串绘制为二维码").click();
 const qr=()=>document.querySelector<HTMLImageElement>('img[alt="文件申请串二维码"]');
 await until(()=>!!qr());
 if(qr()!.src!==makeQR(challenge))throw Error("二维码没有精确使用文件申请串");
 btn("保存申请二维码到相册").click();if(savedPicture!==qr()!.src)throw Error("相册图像不一致");
 saved=[];shared=[];
 btn(saveLabel).click();btn("分享 XML 原文件").click();
 if(saved.join("|")!==["recovery-xml",expectedData,name].join("|") || shared.join("|")!==[expectedData,name].join("|"))throw Error("文件名或原始内容有变化");
}
async function exercise(){
 root.render(<App/>);
 await until(()=>text().includes("一台设备") && text().includes("文件中的序列号：SERIAL-B"));
 if(picked || !btn("使用选中设备").disabled)throw Error("implicit target");
 const selector=document.querySelector("select")!;
 selector.value=deviceKey(second);selector.dispatchEvent(new Event("change",{bubbles:true}));
 await until(()=>!btn("使用选中设备").disabled);btn("使用选中设备").click();
 if(picked!==second)throw Error("wrong duplicate IP");
 btn("原样另存 XML").click();
 if(saved.join("|")!==["recovery-xml",btoa(raw),"cold.xml"].join("|"))throw Error("BOM or CRLF damaged");
 btn("关闭材料").click();await until(()=>text()==="empty");
 let utf16="\xff\xfe"; for(const c of "<Receipt><SN>SERIAL-A</SN><SN>SERIAL-B</SN></Receipt>")utf16+=c+"\x00";
 current={id:"warm",name:"warm.xml",data:btoa(utf16)};
 window.dispatchEvent(new CustomEvent("netpulse-shared-xml"));
 await until(()=>text().includes("材料未能唯一匹配"));
 if(!btn("使用选中设备").disabled)throw Error("stale selection");
 btn("原样另存 XML").click();if(saved[1]!==btoa(utf16))throw Error("UTF-16 payload changed");
 current={id:"plain",name,data:original};window.dispatchEvent(new CustomEvent("netpulse-shared-xml"));
 await check400("原样另存 XML");
 current={id:"broken",error:"仅支持分享 XML 文件。"};window.dispatchEvent(new CustomEvent("netpulse-shared-xml"));
 await until(()=>text().includes("仅支持分享 XML 文件。"));if(btn("原样另存 XML"))throw Error("invalid file accepted");
 root.render(<RecoveryMaterials brand="hikvision" adapter={{name:"wlan0",ip:"192.168.1.2",prefix:24,gateway:""}} qrImage={makeQR}/>);
 await until(()=>!!btn("从文件导入 XML"));btn("从文件导入 XML").click();await check400("选择位置并保存");
 chosen=btoa("garbage");btn("从文件导入 XML").click();await until(()=>text().includes("无法识别的 XML 申请材料。"));
 if(btn("分享 XML 原文件") || document.querySelector('img'))throw Error("无效导入沿用了上一轮预览");
 document.querySelector("summary")!.click();btn("读取材料目录").click();const fetchLabel="取回 "+name+"（1 KiB）";
 await until(()=>!!btn(fetchLabel));btn(fetchLabel).click();await check400("选择位置并保存",pairedSerial,pairedData);
 btn("清除本次材料").click();await until(()=>!btn("分享 XML 原文件") && !document.querySelector('img'));
 root.unmount();
}
exercise().then(()=>document.body.dataset.result="SHARED_XML_PASS",e=>document.body.dataset.result=String(e));
