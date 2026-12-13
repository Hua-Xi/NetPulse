import test from "node:test";
import assert from "node:assert/strict";
import {build} from "esbuild";

const built = await build({entryPoints:["src/handoverImage.ts"],bundle:true,write:false,format:"esm"});
const {handoverSections,rememberRosterIssues,drawHandover} =
  await import("data:text/javascript;base64,"+Buffer.from(built.outputFiles[0].contents).toString("base64"));

test("100 条待处理项的最后一行仍在 PNG 画布内，打码排除现场、完整标识和手写原文", () => {
  const snapshot = {completed:true,at:10000,devices:[{ip:"192.0.2.8",ipConflict:true,serial:"SERIAL-SECRET",name:"门卫办公室"}]};
  const records = [{title:"分层诊断",at:"08:01",text:"raw-secret",publicText:"已完成 2 项检查"}];
  rememberRosterIssues(snapshot, Array.from({length:100},(_,i)=>({label:"施工点位 "+(i+1),reason:"未发现"})));
  const sections = handoverSections(records,snapshot,"物业联系电话",true);
  assert.equal(sections[2].lines[99],"待处理项 100 · 未发现");
  let bounds;
  const drawn = [];
  const ctx = {measureText:s=>({width:s.length*21}),fillRect(){},
    fillText(t,x,y){drawn.push([t,x,y]);}};
  const canvas={getContext:()=>ctx,width:0,height:0,toDataURL(){bounds=[this.width,this.height];return "data:image/png;base64,AA==";}};
  globalThis.document={createElement:()=>canvas};
  try {drawHandover("班组私名",sections,true);} finally {delete globalThis.document;}
  assert.match(JSON.stringify(drawn),/待处理项 100/);
  assert.doesNotMatch(JSON.stringify(drawn),/班组私名|施工点位|SERIAL-SECRET|192\.0\.2|物业联系电话|raw-secret|门卫办公室/);
  for(const [,x,y] of drawn){assert(x>=0 && x<bounds[0]);assert(y>=0 && y<bounds[1]);}
  const plain = handoverSections(records,snapshot,"主管已核对",false);
  assert.match(JSON.stringify(plain),/SERIAL-SECRET/); assert.match(JSON.stringify(plain),/主管已核对/);
  assert.doesNotMatch(JSON.stringify(handoverSections(records,{...snapshot}, "",false)),/施工点位 100/);
});

test("交接图不接受空白材料，打码不带出负责人、点位和复测原文",async()=>{
  const api=await import("data:text/javascript;base64,"+Buffer.from(built.outputFiles[0].contents).toString("base64"));
  const item={place:"东门",issue:"摄像机信号断续",owner:"张工",stage:"retest",proof:"已换水晶头"};
  assert(!api.canPreview([],undefined,[],"",false));
  assert(!api.canPreview([],undefined,[],"原文",true));
  assert(api.canPreview([],undefined,[],"原文",false));
  assert(api.canPreview([],undefined,[item],"",true));
  const summary=JSON.stringify(api.handoverSections([],undefined,"",true,[item]));
  assert.match(summary,/待复测 1 条/);
  assert.doesNotMatch(summary,/东门|张工|水晶头|摄像机信号/);
  assert.match(JSON.stringify(api.handoverSections([],undefined,"",false,[item])),/张工/);
});

test("待核对项只统计实际疑点，重复地址合并且排除空闲网格",async()=>{
  const api=await import("data:text/javascript;base64,"+Buffer.from(built.outputFiles[0].contents).toString("base64"));
  const obs={completed:true,devices:[{ip:"192.0.2.3",mac:"02:00:00:00:00:03",state:"up"},
    {ip:"192.0.2.3",mac:"02:00:00:00:00:13",state:"up"},
    {ip:"192.0.2.4",state:"flapping"},{ip:"192.0.2.5",state:"down"}]};
  const found=api.scanFindings(obs);
  assert.deepEqual(found.map(i=>i.issue),["地址冲突","疑似休眠或抖动"]);
  assert.deepEqual(api.scanFindings({...obs,completed:false}),[]);
});
