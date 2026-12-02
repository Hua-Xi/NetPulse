import assert from "node:assert/strict";
import test from "node:test";
import {reviewSummary} from "../src/pointReview.ts";
test("20 行清单分别统计身份与实测媒体，打码摘要隐藏现场标识",()=>{
  const rows=Array.from({length:20},(_,i)=>({ip:"192.0.2."+(i+1),name:"门岗"+i,serial:"example-"+i,
    state:i<15?"已匹配":i<18?"未发现":"身份冲突",deviceIndex:i<15?i:-1, media:i<5}));
  const devices=rows.map(r=>({ip:r.ip,name:r.name,serial:r.serial})).concat({ip:"192.0.2.199",name:"清单外",serial:"EXTRA"});
  const frame=devices.map((_,i)=>i>=5 && i<10);
  const r={rows,extra:[20]};
  const plain=reviewSummary(r,devices,frame,false);
  assert.match(plain.counts,/清单 20 行 · 已匹配 15 · 未发现 3 · 身份冲突 2/);
  assert.match(plain.counts,/额外发现 1 台。已匹配设备中 5 台媒体未确认/);
  assert.equal(plain.issues.length,11);
  assert.match(plain.copy,/额外发现 · 清单外 · 192.0.2.199/);
  assert.doesNotMatch(reviewSummary(r,devices,frame,true).copy,/192\.0\.2\.|example-|EXTRA|门岗/);
});
