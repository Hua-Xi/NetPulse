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
