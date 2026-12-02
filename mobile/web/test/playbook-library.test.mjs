import assert from "node:assert/strict";
import {test} from "node:test";
import {build} from "esbuild";

const bundle=await build({entryPoints:[new URL("../src/playbookLibrary.ts",import.meta.url).pathname],
  bundle:true,write:false,format:"esm",platform:"browser"});
const lib=await import("data:text/javascript;base64,"+Buffer.from(bundle.outputFiles[0].contents).toString("base64"));
const tree=name=>({schema:"netpulse.playbook/2",name,start:"a",nodes:[]});
function fixture(){
  const storage=new Map(), records=new Map(), calls=[], old=[tree("旧端口")];
  const config={failRead:false,failWrite:false,invalid:false,acks:0};
  globalThis.localStorage={getItem:key=>storage.get(key)??null,
    setItem:(key,value)=>storage.set(key,value),removeItem:key=>storage.delete(key)};
  globalThis.location={hostname:"127.0.0.1",port:"27891"};
  globalThis.window={NetPulseNative:{
    getConnection:()=>JSON.stringify({port:location.port,token:"test"}),
    getLegacyPlaybooks:()=>JSON.stringify(old),
    ackLegacyPlaybooks:()=>{config.acks++;calls.push("ack");old.length=0;return true;}
  }};
  globalThis.XMLHttpRequest=class{
    open(method,path){this.path=path;}
    setRequestHeader(){}
    send(body){
      let value;this.status=200;calls.push(this.path);
      if(this.path==="/api/trees/library/merge"){
        const q=JSON.parse(body);
        if(config.failWrite){this.status=400;value={error:"写入失败"};}
        else {
          const names=[];let duplicates=0;
          for(const t of q.trees){
            if(records.has(t.name))duplicates++;
            else{records.set(t.name,t);names.push(t.name);}
          }
          value={names,duplicates,issues:config.invalid?["剧本无效"]:[]};
        }
      }else if(this.path==="/api/trees/library"){
        if(config.failRead){this.status=400;value={error:"回读失败"};}else value=[...records.values()];
      }else throw Error(this.path);
      this.responseText=JSON.stringify(value);queueMicrotask(()=>this.onload());
    }
  };
  return {config,calls,storage,records,old};
}

test("跨端口合并旧剧本，提交回读后确认；再次打开依旧取自 Go 库",async()=>{
  const f=fixture();
  localStorage.setItem(lib.playbookKey,JSON.stringify([tree("当前端口")]));
  assert.deepEqual((await lib.migratePlaybooks()).trees.map(t=>t.name),["当前端口","旧端口"]);
  assert.equal(f.calls[f.calls.indexOf("ack")-1],"/api/trees/library");
  assert.equal(f.config.acks,1);assert.equal(f.storage.has(lib.playbookKey),false);
  location.port="29037";
  const saved=await lib.mergeLibrary([tree("新剧本")],[]);
  assert.deepEqual(saved.names,["新剧本"]);assert.equal(f.storage.size,0);
  assert.deepEqual((await lib.loadLibrary()).map(t=>t.name),["当前端口","旧端口","新剧本"]);
});

test("部分迁移、写入失败或回读失败均不确认、不删旧来源，不回退到按端口的浏览器库",async()=>{
  const f=fixture(), raw=JSON.stringify([tree("待迁移")]);
  localStorage.setItem(lib.playbookKey,raw);
  f.config.invalid=true;assert.ok((await lib.migratePlaybooks()).issues.length);
  assert.equal(f.config.acks,0);assert.equal(localStorage.getItem(lib.playbookKey),raw);
  f.config.invalid=false;f.config.failWrite=true;
  await assert.rejects(()=>lib.migratePlaybooks(),/写入失败/);
  await assert.rejects(()=>lib.mergeLibrary([tree("写入新剧本")],[]),/写入失败/);
  f.config.failWrite=false;f.config.failRead=true;
  await assert.rejects(()=>lib.migratePlaybooks(),/回读失败/);
  assert.equal(f.config.acks,0);assert.equal(localStorage.getItem(lib.playbookKey),raw);
  f.config.failRead=false;await lib.migratePlaybooks();assert.equal(f.config.acks,1);
});

test("网页模式保留同名异内容；编辑过期副本不会覆盖现有改动",async()=>{
  fixture();delete window.NetPulseNative.getLegacyPlaybooks;
  const one=tree("同名"), other={...one,start:"b"};
  assert.equal((await lib.mergeLibrary([one,other],[])).names.length,2);
  assert.deepEqual((await lib.mergeLibrary([other],[])).matches,["同名（副本 2）"]);
  const updated={...one,start:"c"};
  await lib.mergeLibrary([updated],[],one);
  await assert.rejects(()=>lib.mergeLibrary([one],[],one),/有更新/);
  assert.deepEqual((await lib.loadLibrary())[0],updated);
});
