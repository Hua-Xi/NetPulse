import assert from "node:assert/strict";
import { createServer } from "vite";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
const server = await createServer({
  server: { middlewareMode: true, watch: null },
  optimizeDeps: { noDiscovery: true, include: [] },
  appType: "custom",
  logLevel: "error",
});
try {
  const { knownRecoveryVendor, supportsVendorDesk, localRecoveryURL } = await server.ssrLoadModule("/src/vendorRecovery.ts");
  assert.equal(knownRecoveryVendor({ protocols:["Uniview"] }), "uniview");
  assert.equal(knownRecoveryVendor({ model:"MIPC123", protocols:["TDP"] }), "mercury");
  assert.equal(knownRecoveryVendor({ model:"TL-IPC123", protocols:["TDP"] }), "tplinkcn");
  assert.equal(knownRecoveryVendor({ model:"VIGI C340" }), "vigi");
  assert.equal(knownRecoveryVendor({ model:"C100", protocols:["TDP"] }), undefined);
  assert.equal(supportsVendorDesk({ model:"C100", protocols:["TDP"] }), true);
  assert.equal(localRecoveryURL("192.168.1.2","8443",true),"https://192.168.1.2:8443/");
  for (const invalid of ["192.168.1.2/","127.0.0.1","0.0.0.0","239.1.2.3","0x7f.1","admin@192.168.1.1"])
    assert.equal(localRecoveryURL(invalid,"",false),"");
  const { smokeBins, chartCeiling, SmokeChart } =
    await server.ssrLoadModule("/src/Smoke.tsx");
  const samples = Array.from({ length: 20 }, (_, i) => ({
    seq: i + 1,
    time: new Date(i * 1000).toISOString(),
    rttMs: i === 19 ? 500 : 2,
    status: "success",
  }));
  const slow = smokeBins(samples, 1000);
  assert.equal(slow.stride, 10);
  assert.equal(slow.bins.length, 2);
  assert.equal(slow.bins[1].median, 2);
  assert.equal(smokeBins(samples, 2000).stride, 5);
  assert(
    chartCeiling(
      samples.map((p) => p.rttMs),
      true,
    ) < 4,
  );
  assert(
    chartCeiling(
      samples.map((p) => p.rttMs),
      false,
    ) > 500,
  );
  const mixed = samples.map((v, i) => ({
    ...v,
    time: new Date(i * 100).toISOString(),
    status: i < 10 ? "timeout" : v.status,
  }));
  const fast = smokeBins(mixed, 100);
  assert.equal(fast.bins[0].loss, 1);
  assert.equal(fast.bins[1].loss, 0);
  assert(
    !renderToStaticMarkup(
      createElement(SmokeChart, {
        samples: mixed,
        interval: 100,
        robust: true,
      }),
    ).includes("<polygon"),
  );
  const { Markdown } = await server.ssrLoadModule("/src/Markdown.tsx");
  const markup = renderToStaticMarkup(
    createElement(Markdown, {
      text: "### 结论\n**正常**\n- RTT\n1. 下一步\n> 核验\n`键`\n```html\n<img src=x onerror=alert(1)>\n```",
    }),
  );
  for (const expected of [
    "<h4>结论",
    "<strong>正常",
    "<ul>",
    "<ol",
    "<blockquote>",
    "<code>键",
    "复制代码",
    "&lt;img",
  ])
    assert(markup.includes(expected));
  assert(!markup.includes("<img"));
  console.log(
    "PASS offline Markdown rendering, smoke bins, missing samples and spike scaling",
  );
  globalThis.window = { go: {} };
  const { preview } = await server.ssrLoadModule("/src/LiveScan.tsx");
  const { AssetPage } = await server.ssrLoadModule("/src/AssetPage.tsx");
  const initialPage = renderToStaticMarkup(
    createElement(AssetPage, { id: "", setID() {}, command() {} }),
  );
  for (const label of [
    "实时网段/端口扫描",
    "开始实时扫描",
    "已知服务核验",
    "导入 Nmap XML",
    "工程宝发现",
    "资产台账与巡检",
    "本机原生 Nmap 引擎",
    "扫描目标",
  ])
    assert(initialPage.includes(label), label);
  const cfg = {
    targets: "192.0.2.1-8\n198.51.100.0/30",
    exclude: "192.0.2.3",
    ports: "80,123,443",
    excludePorts: "161",
    preset: "no_ping",
    speed: 2,
    concurrency: 4,
    timeoutMs: 300,
    intervalMs: 100,
    udp: true,
    noPing: true,
  };
  const cmd = preview(cfg);
  for (const text of [
    "nmap -sT -Pn -sU",
    "T:80,123,443,U:123",
    "--exclude-ports '161'",
    "--exclude '192.0.2.3'",
    "'192.0.2.1-8' '198.51.100.0/30'",
    "--max-rate 10",
  ])
    assert(cmd.includes(text), cmd);
  console.log(
    "PASS live default tab, original tabs, scoped TCP/UDP command preview",
  );
  const pages = await server.ssrLoadModule("/src/ReleasePages.tsx");
  for (const [name, label] of [["MatrixPage","对比已选"],["TopologyPage","现场底图"],["ToolboxPage","WOL"],["BaselinePage","一键对比基准"]]) {
    const output=renderToStaticMarkup(createElement(pages[name],{analyze(){}}));
    assert(output.includes(label),name);
  }
  console.log("PASS release pages: matrix, topology, toolbox and health baseline");
} finally {
  await server.close();
}
