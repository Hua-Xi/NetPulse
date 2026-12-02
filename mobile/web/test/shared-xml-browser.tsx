import React from "react";
import {createRoot} from "react-dom/client";
import {SharedXMLPreview,useSharedRecoveryXML,type SharedXML} from "../src/SharedRecoveryXML";
import {deviceKey} from "../src/deviceIdentity";
import type {Device} from "../src/types";
const first: Device={ip:"10.20.30.1", mac:"02:01:02:03:04:01",serial:"SERIAL-A",name:"A",vendor:"",method:"fixture",state:"online"};
const second={...first,mac:"02:01:02:03:04:02",serial:"SERIAL-B",name:"B"};
const raw="\xef\xbb\xbf<?xml version=\"1.0\"?>\r\n<Receipt><DeviceSN>SERIAL-B</DeviceSN></Receipt>\r\n";
let current: Partial<SharedXML>={id:"cold", name:"cold.xml", data:btoa(raw)};
let saved: string[] = [], picked: Device | undefined;
window.NetPulseNative={
 getConnection:()=>JSON.stringify({port:location.port,token:"fixture"}),
 sharedRecoveryXml:()=>JSON.stringify(current),
 dismissSharedXml:(_:string,id:string)=>{if(current.id===id)current={};return "{}";},
 saveRecoveryFile:(...args:string[])=>{saved=args;window.dispatchEvent(new CustomEvent("netpulse-document",{detail:"{}"}));},
} as typeof window.NetPulseNative;
class CheckXML {
 responseText='{"root":"Receipt"}'; status=200; onload=()=>{}; setRequestHeader(){}
 open(method:string,url:string){if(method!=="POST"||url!=="/api/link/recovery/check-xml")throw Error("unexpected request");}
 send(bytes:ArrayBuffer){if(bytes.byteLength!==atob(current.data!).length)throw Error("raw XML mutated");setTimeout(()=>this.onload(),5);}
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
 current={id:"broken",error:"仅支持分享 XML 文件。"};window.dispatchEvent(new CustomEvent("netpulse-shared-xml"));
 await until(()=>text().includes("仅支持分享 XML 文件。"));if(btn("原样另存 XML"))throw Error("invalid file accepted");
 root.unmount();
}
exercise().then(()=>document.body.dataset.result="SHARED_XML_PASS",e=>document.body.dataset.result=String(e));
