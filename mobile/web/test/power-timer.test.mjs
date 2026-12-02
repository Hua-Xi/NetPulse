import assert from "node:assert/strict";
import test from "node:test";
import { beginPowerTimer } from "../src/powerTimer.ts";
const tick=()=>new Promise(r=>setTimeout(r,0));
test("from tap, independent substages; credentials absent means untested",async()=>{
  let view; const calls=[];
  beginPowerTimer(async stage=>{
    calls.push(stage);
    return stage==="management" ? {state:"ok",detail:"TCP/443 握手成功",responded:true,atMs:1008}
      : {state:"ok",detail:"ICMP 应答",responded:true,atMs:1002};
  },false,r=>{view=r},2000,1,()=>calls.length?1020:1000);
  await tick();
  assert.deepEqual(calls,["discovery","management"]); assert.equal(view.discovery.ms,2);
  assert.equal(view.management.ms,8); assert.equal(view.media.state,"untested");assert.equal(view.active,false);
});
test("stop cancels sockets and late discoveries cannot change completed stages",async()=>{
  let view;let late;let aborted=false;
  const stop=beginPowerTimer((stage,track)=>stage==="media" ? new Promise(resolve=>{late=resolve;track(()=>{aborted=true})})
    :Promise.resolve({state:"ok",detail:"已应答",responded:true}),true,r=>{view=r});
  await tick();stop();
  assert.equal(view.discovery.state,"ok");assert.equal(view.management.state,"ok");assert.equal(view.media.state,"stopped"); assert.equal(aborted,true);
  const frozen=JSON.stringify(view);late({state:"ok",detail:"过期帧",responded:true});await tick();assert.equal(JSON.stringify(view),frozen);
});
test("auth failure preserves other stages and does not retry credentials",async()=>{
  let view;let media=0;
  beginPowerTimer(async stage=>{
    if(stage==="media"){media++;return {state:"failed",detail:"认证失败"}}
    return {state:"ok",responded:true,detail:"已有应答"};
  },true,r=>{view=r},250,1);await tick();
  assert.equal(media,1);assert.equal(view.media.state,"failed");assert.equal(view.management.state,"ok");assert.equal(view.active,false);
});
test("partial timeout retains discovery but port refusal is not management success",async t=>{
  t.mock.timers.enable({apis:["Date","setTimeout"],now:1000});
  let view;
  beginPowerTimer(async stage=>stage==="management" ? {state:"waiting",detail:"端口拒绝连接",responded:true,atMs:1000} :
     {state:"waiting",detail:"等待应答"}, false,r=>{view=r},20,2);
  await Promise.resolve();
  assert.equal(view.discovery.state,"ok");
  assert.equal(view.management.state,"waiting");
  t.mock.timers.tick(20);
  assert.equal(view.discovery.state,"ok");assert.equal(view.management.state,"timeout");assert.equal(view.media.state,"untested");
});
test("ambiguous response invalidates location and pending observations",async()=>{
  let view;beginPowerTimer(async()=>({state:"ambiguous",detail:"撞 IP，归属待核对"}),false,r=>{view=r});
  await tick();assert.equal(view.active,false);assert.equal(view.discovery.state,"ambiguous");
});
