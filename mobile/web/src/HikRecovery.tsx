import { useLayoutEffect, useRef, useState } from "react";
import { native, request } from "./api";
import { Notice, useJob } from "./ui";
import type { Adapter, Device } from "./types";

import {sadpBody,sadpMAC,verifySADP400,type SADPReply} from "./sadpRecovery";
export type { SADPReply } from "./sadpRecovery";

export function SADPRecoveryRequest({device, adapter, current, ambiguous, begin, show}: {
  device: Device; adapter?: Adapter; current?: SADPReply; ambiguous?:boolean;
  begin: () => number; show: (requestId: number, reply: SADPReply) => boolean;
}) {
  const job=useJob();
  const inflight=useRef<XMLHttpRequest|null>(null);
  const live=useRef(true);
  const saving=useRef(false);
  const [saveNote, say]=useState("");
  useLayoutEffect(()=>{
    live.current=true;
    const finished=(e:Event)=>{
      if (!saving.current) return;
      saving.current=false;
      try {
        const event=JSON.parse(String((e as CustomEvent).detail));
        say(event.error || (event.cancelled ? "已取消保存。" : "申请文件已保存。"));
      } catch { say(""); }
    };
    window.addEventListener("netpulse-document",finished);
    return ()=>{
      live.current=false;
      inflight.current?.abort();
      window.removeEventListener("netpulse-document",finished);
    };
  },[]);
  const hasMAC=!!sadpMAC(device);
  async function getMaterial(exportXML:boolean) {
    if (!adapter || !hasMAC || ambiguous || saving.current) return;
    say("");
    let reply=current;
    if (!reply || !exportXML) {
      const id=begin();
      native().enableDiscovery?.();
      try {
        reply=await request<SADPReply>("cctv/sadp-recovery",{...sadpBody(adapter,device),serial:device.serial,model:device.name},xhr=>{inflight.current=xhr});
      } finally { inflight.current=null; }
      if (!live.current) return;
      if (!reply.qrText) throw Error("设备未返回可生成二维码的申请串。");
      if (!show(id,reply)) return;
    }
    if (!exportXML) return;
    const serial=device.serial || "";
    verifySADP400(reply,serial);
    const bridge=native();
    if(!bridge.exportHikvision400) throw Error("本机未提供申请文件保存入口。");
    saving.current=true;
    try {bridge.exportHikvision400(reply.challenge || reply.qrText,serial,false);}
    catch(e) {saving.current=false;throw e;}
  }
  const disabled=!adapter || !hasMAC || ambiguous || job.busy;
  return <div>
    <div className="buttons">
      <button className="primary" disabled={disabled} onClick={()=>void job.run(()=>getMaterial(false))}>一键获取重置二维码</button>
      <details><summary>合作伙伴 400 XML 导出（可选）</summary><button disabled={disabled} onClick={()=>void job.run(()=>getMaterial(true))}>一键导出 400 XML</button></details>
    </div>
    {!adapter && <p>请先选择连接摄像头的现场网卡。</p>}
    {!hasMAC && <p>尚未取得设备 MAC，请在当前网卡重新发现摄像头。</p>}
    <Notice>{job.busy?"正在读取设备材料…":job.error || saveNote}</Notice>
  </div>;
}

