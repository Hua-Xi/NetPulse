import {test} from "node:test";
import assert from "node:assert/strict";
import {makeResume,parseResumeJSON,readResume,safeEvidence} from "../src/playbookResume.ts";
const tree={schema:"netpulse.playbook/2",name:"查链路",start:"a",nodes:[
  {id:"a",title:"检查",type:"probe",action:"health",routes:[{next:"b"}]},
  {id:"b",title:"看灯",type:"choice",choices:[{label:"有信号",next:"c"},{label:"无信号",next:"c"}]},
  {id:"c",title:"记录",type:"ending",steps:["交接"]}
]};
const hash="3".repeat(64), at="2026-11-10T01:02:03.004Z";
const dev={ip:"192.0.2.4",mac:"00:11:22:33:44:55",serial:"ST-7",model:"AP-7",adapter:"eth0"};
const fresh=()=>makeResume(tree,hash,[{next:"b",status:"green",evidence:"工单 password=example9 rtsp://u:p@192.0.2.4/live secret42",at}],
  dev,{status:"yellow",evidence:"安全码：ABcD2468",at},"接班人复核 Authorization: Bearer secretXYZ",["secret42"]);
test("续查卡保留实测时间、设备、停驻节点与观察项，剔除凭据",()=>{
  const record=fresh(), text=JSON.stringify(record);
  assert.equal(record.path[0].at,at);assert.equal(record.actor,undefined);assert.deepEqual(record.device,dev);
  assert.doesNotMatch(text,/example9|secret42|u:p|ABcD2468|secretXYZ/);
  assert.deepEqual(readResume(parseResumeJSON(text),tree,hash),record);
  assert.equal(readResume({...record,path:record.path.map(s=>({...s,at:""}))},tree,hash).path[0].at,"");
  assert.match(safeEvidence("发生 DHCP 续租失败"),/DHCP/);
});
test("改版剧本、伪造中间节点、非法时间、危险字段与未知设备格式均拦截",()=>{
  for(const mutate of [
    r=>r.sha256="1".repeat(64),r=>r.templateSchema="netpulse.playbook/3",r=>r.current="c",
    r=>r.path[0].from="b",r=>r.path[0].next="a",r=>r.path[0].status="choice",
    r=>r.path[0].at="tomorrow",r=>r.device.ip="999.4.3.2",r=>r.device.token="hidden",r=>r.password="hidden",
    r=>{r.current="c";r.path.push({from:"b",next:"c",status:"",at,evidence:"伪造选项"});}
  ]){const r=fresh();mutate(r);assert.throws(()=>readResume(r,tree,hash));}
});
