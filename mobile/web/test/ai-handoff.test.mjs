import assert from "node:assert/strict";
import { test } from "node:test";
import { build } from "esbuild";

const bundle=await build({entryPoints:[new URL("../src/aiHandoff.tsx",import.meta.url).pathname],
  bundle:true,format:"esm",write:false,jsx:"automatic",platform:"browser"});
const ai=await import("data:text/javascript;base64,"+Buffer.from(bundle.outputFiles[0].contents).toString("base64"));

test("AI 交接保留实测统计，始终删除凭证，打码时隐藏可识别网络与设备信息", ()=>{
  const r=ai.prepareHandoff({
    moduleName:"交换机与光口体检",
    suggestedQuestion:"区分已测数据与待复核项",
    privateValues:["PLC-West","FT-0023","WarehouseRadio"],
    summaryText:[
      "网关 192.168.18.43 · 7.5 ms，丢包 0%",
      "IPv6 fe80::e21:73ff:fe2c:0190%eth0",
      "SSID：WarehouseRadio，主机名：PLC-West",
      "序列号 FT-0023 采用新固件",
      "主机 DNS 为 office-r1.mesh.local",
      "密码：priv-01",
      '{"apiKey":"priv-02","token":"priv-03"}',
      "Authorization: Bearer priv-04",
      "rtsp://admin:priv-05@10.0.0.2/camera",
      "-----BEGIN OPENSSH PRIVATE KEY-----\npriv-06\n-----END OPENSSH PRIVATE KEY-----",
    ].join("\n"),
  });
  for(const text of [r.plain,r.masked]){
    assert.match(text,/7\.5 ms，丢包 0%/);
    assert.match(text,/区分已测数据与待复核项/);
    assert.doesNotMatch(text,/priv-0[1-6]/);
  }
  assert.match(r.plain,/192\.168\.18\.43/);
  assert.doesNotMatch(r.masked,/192\.168|fe80|WarehouseRadio|PLC-West|FT-0023|office-r1/);
});

test("打码兼容无分隔符 MAC 和带前缀的地址，保留时间和测量值", () => {
  assert.equal(ai.scrubAIText("MAC:02:00:de:ad:be:ef IPv6:fe80::1%eth0",true),
    "MAC:[MAC 已打码] IPv6:[IP 已打码]");
  const raw="12:54:06 IP_192.0.2.193 MAC_02009CEEFF04 0200.9cee.ff04 02-00-9c-ee-ff-04 02:00:9c:ee:ff:04 34.8 ms";
  const draft=ai.prepareHandoff({moduleName:"接口",summaryText:raw});
  assert.ok(draft.plain.includes(raw));
  assert.match(draft.masked,/12:54:06.*34\.8 ms/);
  assert.doesNotMatch(draft.masked,/192\.0\.2|9cee|9c[:-]ee/i);
  assert.equal(draft.masked.match(/MAC 已打码/g)?.length,4);
});

test("最近结果交接事件使用最新摘要，点击直接携带整理过的草稿", ()=>{
  globalThis.window=new EventTarget();
  try {
    let recentChanges=0;
    let draft;
    window.addEventListener("netpulse-ai-recent-results",()=>recentChanges++);
    window.addEventListener(ai.AI_HANDOFF_EVENT,event=>{draft=event.detail;});
    const base={moduleName:"Ping",summaryText:"应答 4 次 · 延迟 10 ms"};
    ai.rememberHandoff(base);
    ai.rememberHandoff({...base});
    assert.equal(recentChanges,1);
    ai.askHandoff({...base,summaryText:"应答 8 次 · 延迟 5 ms\n配对码 5678"});
    assert.equal(recentChanges,2);
    assert.match(draft.plain,/应答 8 次/);
    assert.doesNotMatch(draft.plain,/5678/);
  } finally {
    delete globalThis.window;
  }
});

test("找回与激活只向 AI 摘要提供结果计数",()=>{
  const summary=ai.recoveryOutcomeSummary([
    "设备 ABCXYZ12 已受理。请使用新密码核对登录。","设备已拒绝 token 12345678","等待超时 192.168.2.11",
    "已取得二维码与 400 申请 AAAAAABBBB", "正在提交",
  ]);
  assert.equal(summary,"设备已受理 1 台 · 设备明确拒绝 1 台 · 结果待核对 1 台 · 已取得官方材料 1 台");
});

test("外发打码隐藏华为和思科三段 MAC", () => {
  const text = "华为 AAbb-CCdd-EEff，思科 aabb.ccdd.eeff";
  assert.equal(ai.scrubAIText(text, true), "华为 [MAC 已打码]，思科 [MAC 已打码]");
  assert.equal(ai.scrubAIText(text), text);
});
