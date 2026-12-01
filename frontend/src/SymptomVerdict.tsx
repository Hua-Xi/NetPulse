import { useEffect, useState } from "react";
import { SupportSystem } from "../wailsjs/go/main/App";

export type Tone = "ok" | "warn" | "fail" | "idle";
export type Verdict = {tone:Tone; title:string; reason:string; action:string; checks:string};
// Only caller-authored labels and counts enter the help text, never raw diagnostic output.
export function helpBrief(page:string, v:Verdict, os:string, code:string) {
  const version = os.match(/Windows\s+(?:Server(?:\s+\d{4})?|11|10|8\.1|8|7)\b/i)?.[0] || "系统版本未读到";
  const build = os.match(/\bBuild\s+\d{4,6}\b/i)?.[0];
  const error = code.trim().match(/^(?:0x[\da-f]{1,8}|\d{1,5})$/i)?.[0];
  return [page+" · 现场求助", [version,build].filter(Boolean).join(" ")+" · 错误码 "+(error||"未提供"),v.title,v.checks,"下一步："+v.action].join("\n");
}
export function SymptomVerdict({page,v,os="",code="",act,disabled=false}:{page:string;v:Verdict;os?:string;code?:string;act:()=>void;disabled?:boolean}){
  const [system,setSystem]=useState(""),[note,say]=useState("");
  useEffect(()=>{let live=true;SupportSystem().then(s=>{if(live)setSystem(s||"")}).catch(()=>{});return()=>{live=false}},[]);
  return <section className="symptom-verdict" data-tone={v.tone} aria-label={page+"结论"}>
    <h3>{v.title}</h3><p>{v.reason}</p>
    <div><button className="primary" disabled={disabled} onClick={act}>{v.action}</button>
    <button type="button" onClick={async()=>{try{await navigator.clipboard.writeText(helpBrief(page,v,system||os,code));say("已复制脱敏求助")}catch{say("复制失败，请允许剪贴板访问后重试")}}}>还是不会修？一键复制脱敏求助发微信</button></div>
    {note&&<small role="status">{note}</small>}
  </section>
}
export function virtualQueue(q:{name:string;port:string;driver:string;portType?:string}){
  return q.portType==="虚拟端口" || /^(?:FILE:|PORTPROMPT:|NUL:)/i.test(q.port)||/Microsoft (?:Print to PDF|XPS Document Writer)|OneNote|Adobe PDF/i.test(q.name+" "+q.driver);
}
export function officeTone(f:{level:string;detail:string}):Tone {
  if(f.level==="fail" || (f.level==="warn" && /超时|拒绝连接|未能连|连接失败|没连上/.test(f.detail)))return "fail";
  return f.level==="warn"?"warn":f.level==="ok"?"ok":"idle";
}
export const toneLabels={ok:"正常",warn:"需留意",fail:"异常",idle:"提示"};
export function officeText(text:string){return text.replace(/MIMO Power Save Mode/gi,"多天线省电模式").replace(/WLAN · /g,"无线网卡 · ").replace(/Auto SMPS/gi,"自动节能，若锁屏断网可关闭")}

