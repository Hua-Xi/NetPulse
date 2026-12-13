// SPDX-License-Identifier: GPL-3.0-only
import { native,request } from "./api";
import type { IssuePreview } from "./IssueTransfer";

function documentResult(importing:boolean,start:()=>void) {
  return new Promise<string>((resolve,reject)=>{
    const resultEvent=importing?"netpulse-issues-picker":"netpulse-document";
    function finish(){
      window.removeEventListener(resultEvent,result);
      window.removeEventListener("netpulse-issues-file",data);
      window.clearTimeout(timer);
    }
    function result(e:Event) {
      finish();
      try {
        const value=(e as CustomEvent).detail;
        const r=typeof value==="string"?JSON.parse(value):value;
        if (r.cancelled) resolve("");
        else if (r.ok && !importing) resolve("整改单已保存，可通过跨端直传发送。");
        else reject(Error(r.error||"整改单操作未完成，请重试。"));
      } catch {reject(Error("无法处理整改单，请重新选择文件。"));}
    }
    function data(e:Event){
      finish();
      const value=(e as CustomEvent).detail;
      if(typeof value!=="string" || !value.trim() || new Blob([value]).size>3*1024*1024)
        reject(Error("请选择不超过 3 MiB 的网脉整改单。"));
      else resolve(value);
    }
    const timer=window.setTimeout(()=>{finish();reject(Error("系统文件选择超时，请重新操作。"));},180000);
    window.addEventListener(resultEvent,result);
    if(importing) window.addEventListener("netpulse-issues-file",data);
    try {start();} catch(e){finish();reject(e);}
  });
}
export function pickIssues(){
  const bridge=native();
  if (!bridge.pickRectifications) throw Error("当前设备没有整改单文件选择器。");
  return documentResult(true,()=>bridge.pickRectifications!());
}
export async function exportIssues(revision:string) {
  const bridge=native();
  if (!bridge.saveFieldDocument) throw Error("当前设备无法保存文件。");
  const v=await request<{base64:string}>("rectifications/export",{revision});
  return await documentResult(false,()=>bridge.saveFieldDocument!("issues",v.base64,false)) || "已取消保存。";
}
export function previewIssues(revision:string,data:string):Promise<IssuePreview> {
  return request<IssuePreview>("rectifications/preview",{revision,data});
}
