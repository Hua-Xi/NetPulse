// SPDX-License-Identifier: GPL-3.0-only
import type { Tree } from "./BranchTree";

export type ResumeStep = { next:string; status:string; evidence:string; at?:string };
export type ResumeDevice = { ip:string; mac:string; serial:string; model:string; adapter:string };
export type ResumeCard = {
  schema:"netpulse.playbook-resume/1"; name:string; templateSchema:string; sha256:string;
  current:string; path:(ResumeStep & {from:string})[]; device:ResumeDevice|null;
  pending:{status:string; evidence:string; at:string}; observation:string;
};

const schema = "netpulse.playbook-resume/1";
const limit = 384 * 1024;

export function safeEvidence(text:string, secrets:string[] = []): string {
  let result=text;
  for(const value of secrets) if(value) result=result.split(value).join("[已隐藏]");
  return result
    .replace(/(\b[a-z][a-z0-9+.-]*:\/\/)[^/\s?#]*@/gi,"$1[已隐藏]@")
    .replace(/(\bBearer\s+)[^\s,，;；]+/gi,"$1[已隐藏]")
    .replace(/((?:安全码|配对码|密码|团体[字名]|令牌|口令)\s+)[^\s,，;；&]+/g,"$1[已隐藏]")
    .replace(/((?:password|passwd|pwd|community|token|authorization|security[_ -]?code|api[_ -]?key|snmp团体[字名]|团体[字名]|配对码|口令|密码|安全码|令牌)\s*["']?\s*(?:[:=：]|为|是)\s*)("[^"]*"|'[^']*'|[^\s,，;；&]+)/gi,"$1[已隐藏]");
}
function fail(why:string): never { throw new Error("续查卡"+why); }
function fields(obj:unknown,keys:string[]): Record<string,unknown> {
  if(!obj||typeof obj!=="object"||Array.isArray(obj)) fail("格式不正确");
  const actual=Object.keys(obj);
  if(actual.length!==keys.length||actual.some(k=>keys.indexOf(k)<0)) fail("包含缺失或未知字段");
  return obj as Record<string,unknown>;
}
function str(v:unknown,max:number):string {
  if(typeof v!=="string"||v.length>max||/[\u0000-\u0008\u000b\u000c\u000e-\u001f]/.test(v)) fail("文本格式不正确或过长");
  return v;
}
function stamp(v:unknown):string {
  const s=str(v,35);
  if(!s)return ""; // Older local runs did not record a timestamp.
  const parsed=new Date(s);
  if(!Number.isFinite(parsed.getTime())||parsed.toISOString()!==s)fail("测量时间格式不正确");
  return s;
}
function status(v:unknown,choice=false):string {
  if(choice && v==="") return "";
  if(v!=="green"&&v!=="yellow"&&v!=="red") fail("包含未知观测状态");
  return v;
}
export function parseResumeJSON(raw:string):unknown {
  if(!raw.length||raw.length>limit||new Blob([raw]).size>limit)fail("为空或超过 384 KiB");
  return JSON.parse(raw.replace(/^\uFEFF/,""));
}
export function readResume(input:unknown,tree:Tree,digest:string):ResumeCard {
  const c=fields(input,["schema","name","templateSchema","sha256","current","path","device","pending","observation"]);
  if(c.schema!==schema || c.name!==tree.name || c.templateSchema!==tree.schema || c.sha256!==digest || !/^[a-f0-9]{64}$/.test(digest))
    fail("与当前剧本版本或内容不一致，请先导入对应版本的剧本");
  if(!Array.isArray(c.path)||c.path.length>=tree.nodes.length) fail("路径长度与剧本不符");
  const path:ResumeCard["path"]=[];
  let here=tree.start;
  const visited=new Set<string>([here]);
  for(const raw of c.path) {
    const row=fields(raw,["from","next","at","status","evidence"]);
    const node=tree.nodes.find(n=>n.id===here);
    const next=str(row.next,48);
    if(!node||row.from!==here||visited.has(next)||!tree.nodes.some(n=>n.id===next)) fail("包含失效或重复的节点");
    const evidence=safeEvidence(str(row.evidence,8192)), level=status(row.status,node.type==="choice");
    const allowed=node.type==="probe" ? node.routes?.some(r=>r.next===next && (!r.status || r.status===level))
      : node.type==="choice" && level==="" && node.choices?.some(choice=>choice.next===next && safeEvidence(choice.label)===evidence);
    if(!allowed) fail("路径与剧本分支不一致");
    path.push({from:here,next,status:level,evidence,at:stamp(row.at)});
    here=next;
    visited.add(here);
  }
  if(c.current!==here||!tree.nodes.some(n=>n.id===here)) fail("停驻节点与已走路径不一致");
  let device:ResumeDevice|null=null;
  if(c.device!==null) {
    const d=fields(c.device,["ip","mac","serial","model","adapter"]);
    const ip=str(d.ip,45), mac=str(d.mac,17);
    if(!/^\d{1,3}(\.\d{1,3}){3}$/.test(ip)||ip.split(".").some(p=>+p>255))fail("设备 IPv4 地址无效");
    if(mac && !/^([a-f\d]{2}[:-]){5}[a-f\d]{2}$/i.test(mac))fail("设备 MAC 地址无效");
    device={ip,mac,serial:safeEvidence(str(d.serial,160)),model:safeEvidence(str(d.model,256)),adapter:safeEvidence(str(d.adapter,128))};
  }
  const pending=fields(c.pending,["status","evidence","at"]);
  return {schema,name:tree.name,templateSchema:tree.schema,sha256:digest,current:here,path,device,
    pending:{status:status(pending.status),evidence:safeEvidence(str(pending.evidence,8192)),at:stamp(pending.at)},
    observation:safeEvidence(str(c.observation,1000))};
}

export function makeResume(tree:Tree,digest:string,history:ResumeStep[],device:ResumeDevice|null,
    pending:ResumeCard["pending"],observation:string,secrets:string[]):ResumeCard {
  let current=tree.start;
  const path=history.map(step=>{
    const row={from:current,next:step.next,status:step.status,evidence:safeEvidence(step.evidence,secrets),at:step.at||""};
    current=step.next;
    return row;
  });
  const card=readResume({schema,name:tree.name,templateSchema:tree.schema,sha256:digest,current,path,device,
    pending:{...pending,evidence:safeEvidence(pending.evidence,secrets)},observation:safeEvidence(observation,secrets)},tree,digest);
  if(new Blob([JSON.stringify(card)]).size>limit) fail("超过 384 KiB");
  return card;
}
