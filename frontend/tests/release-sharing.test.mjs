import assert from "node:assert/strict";
import { createServer } from "vite";
import { chromium } from "playwright-core";

const fixture = `import React from "react";import ReactDOM from "react-dom/client";
 import {ShareActions} from "/src/ShareActions.tsx";import {useSharePrivacy} from "/src/sharePrivacy.ts";import "/src/share.css";
 const el=React.createElement;
 window.go={main:{App:{SaveResultPNG:async s=>{window.png=s;return "test.png"},SaveAcceptanceHTML:async a=>{window.sheet=a;return "test.html"}}}};
 function Screen(){const [mask,set]=React.useState(false),[message,say]=React.useState(""),[target,change]=React.useState("192.168.137.91");useSharePrivacy(mask);return el(React.Fragment,null,el("button",{onClick:()=>set(!mask)},"眼睛"),el("p",{id:"value",title:target},target),el("input",{id:"form",value:target,onChange:e=>change(e.target.value)}),el("select",{id:"select"},el("option",null,"192.168.137.91")),el("svg",null,el("text",{id:"svg"},target)),el(ShareActions,{mode:"ping",title:"单目标 Ping",session:window.fixture,scanID:"",masked:mask,notify:say}),el("p",{role:"status"},message))}
 ReactDOM.createRoot(document.getElementById("root")).render(el(Screen));`;
const server = await createServer({
  server: { host: "127.0.0.1", port: 0 },
  logLevel: "error",
  plugins: [
    {
      name: "local-share-test",
      configureServer(s) {
        s.middlewares.use("/share-fixture", (_req, res) => {
          res.setHeader("Content-Type", "text/html; charset=utf-8");
          res.end(
            '<!doctype html><html><head><link rel="icon" href="data:,"></head><body><div id="root"></div><script type="module" src="/entry-sharing.jsx"></script></body></html>',
          );
        });
      },
      resolveId(id) {
        if (id === "/entry-sharing.jsx") return id;
      },
      load(id) {
        if (id === "/entry-sharing.jsx") return fixture;
      },
    },
  ],
});
let browser;
try {
  const { maskAddresses } = await server.ssrLoadModule("/src/sharePrivacy.ts");
  assert.equal(maskAddresses("\\\\PRINT-SERVER\\Finance"),"共享主机/共享目录");
  assert.equal(maskAddresses("IP_192.168.56.77"),"IP_192.168.*.*");
  assert.equal(maskAddresses("MAC:02:00:de:ad:be:ef MAC:0200deadbeef IP:fe80::1%eth0"),
    "MAC:02:00:de:**:**:** MAC:02:00:de:**:**:** IP:fe80:0:*:*");
  const { probeReport, monitorReport, scanReport, brief, protectReport } =
    await server.ssrLoadModule("/src/shareReport.ts");
  const raw =
    "192.168.137.91 fd12:abcd:09ab::87 fe80::1%4 74:39:89:AB:CD:EF 7439.89ab.cdef 7439-89ab-cdef 743989ABCDEF";
  const clean = maskAddresses(raw);
  assert.equal(
    clean,
    "192.168.*.* fd12:abcd:*:* fe80:0:*:* 74:39:89:**:**:** 74:39:89:**:**:** 74:39:89:**:**:** 74:39:89:**:**:**",
  );
  assert.equal(
    maskAddresses("11:24:19 · 0.2.1 · invalid 999.22.17.1"),
    "11:24:19 · 0.2.1 · invalid 999.22.17.1",
  );
  const session = {
    kind: "ping",
    target: "192.168.137.91",
    state: "completed",
    startedAt: "2026-01-01T10:13:01Z",
    stats: { sent: 2, received: 1, lossPercent: 50, avgMs: 7.2, p95Ms: 7.2 },
    samples: [
      { seq: 1, status: "success", rttMs: 7.2, address: "192.168.137.91" },
      { seq: 2, status: "timeout", rttMs: 0, address: "192.168.137.91" },
    ],
  };
  const result = probeReport(session, "单目标 Ping"),
    summary = brief(result, true);
  assert.equal(summary.split("\n").length, 5);
  assert.match(summary, /成功 1 次/);
  assert.match(summary, /50%/);
  assert(!summary.includes(session.target));
  assert.deepEqual(result.wave, [7.2, null]);
  assert.equal(result.scope, session.target);
  assert(!JSON.stringify(protectReport(result, true)).includes(session.target));
  assert.match(
    brief(
      monitorReport({
        workspace: {
          name: "工位",
          privacy: true,
          targets: [{ name: "车间", ip: "10.0.0.3" }],
        },
        frames: [
          {
            time: 4,
            readings: [
              {
                label: "主探测",
                target: 0,
                metrics: {
                  sent: 2,
                  received: 1,
                  p95: 23,
                  loss: 50,
                  median: 20,
                },
              },
            ],
          },
        ],
        events: [],
      }),
      true,
    ),
    /1 个目标/,
  );
  assert.match(
    brief(
      scanReport({
        time: "",
        source: "导入",
        hosts: [
          {
            address: "10.0.0.3",
            state: "up",
            services: [{ port: 80, protocol: "tcp", state: "open" }],
          },
        ],
      }),
      true,
    ),
    /1 个开放端口/,
  );
  if (process.platform === "win32" || process.env.NETPULSE_TEST_BROWSER) {
    // Exercise real DOM painting, reversible masking, live updates and the production share controls.
    await server.listen();
    browser = await chromium.launch(
      process.env.NETPULSE_TEST_BROWSER
        ? { executablePath: process.env.NETPULSE_TEST_BROWSER, headless: true }
        : { channel: "msedge", headless: true },
    );
    const page = await browser.newPage();
    page.setDefaultTimeout(10000);
    page.on("pageerror", (e) => console.error("fixture", e.message));
    page.on("console", (m) => {
      if (m.type() === "error") console.error(m.text());
    });
    page.on("response", (r) => {
      if (r.status() >= 400) console.error(r.url(), r.status());
    });

    await page.addInitScript((s) => {
      window.fixture = s;
      Object.defineProperty(navigator, "clipboard", {
        value: {
          writeText: async (text) => {
            window.localClipboard = text;
          },
        },
      });
    }, session);
    await page.goto(
      new URL("/share-fixture", server.resolvedUrls.local[0]).href,
    );
    await page.getByRole("button", { name: "眼睛" }).click();
    assert.equal(await page.locator("#value").textContent(), "192.168.*.*");
    assert.equal(await page.locator("#svg").textContent(), "192.168.*.*");
    assert.equal(await page.locator("#form").inputValue(), session.target);
    assert.equal(await page.locator("#select").inputValue(), session.target);
    assert.equal(
      await page.locator("#form").getAttribute("data-masked-field"),
      "",
    );
    assert.equal(
      await page.locator("#value").getAttribute("title"),
      "192.168.*.*",
    );
    const values = await page.locator("#form").evaluate(el => {
      const transfer = (type,start,end) => {
        el.focus();
        el.setSelectionRange(start,end);
        const data = new DataTransfer();
        const event = new ClipboardEvent(type,{clipboardData:data,bubbles:true,cancelable:true});
        el.dispatchEvent(event);
        return [event.defaultPrevented,data.getData("text/plain")];
      };
      return [transfer("copy",0,el.value.length),transfer("copy",8,el.value.length),
        transfer("cut",0,el.value.length),el.value];
    });
    assert.deepEqual(values, [[true,"192.168.*.*"],[true,"[地址已打码]"],[true,"192.168.*.*"],""]);
    await page.locator("#form").fill("10.8.9.55");
    await page.waitForFunction(
      () => document.querySelector("#value").textContent === "10.8.*.*",
    );
    await page.getByRole("button", { name: "复制群聊简报" }).click();
    await page.getByText("群聊简报已复制").waitFor();
    assert.equal(await page.evaluate(() => window.localClipboard), summary);
    await page.getByRole("button", { name: "保存结果长图 (PNG)" }).click();
    await page.waitForFunction(() => window.png?.startsWith("iVBORw0KGgo"));
    await page.getByRole("button", { name: "打印 / 导出 A4 验收单" }).click();
    await page.getByLabel("点位 / 项目名").fill("现场 10.1.2.3");
    await page.getByLabel("测试人").fill("李工");
    await page.getByLabel("结论备注").fill("<img onerror=x>");
    await page.emulateMedia({ media: "print" });
    const pdf = await page.pdf({ preferCSSPageSize: true });
    assert.equal(pdf.subarray(0, 4).toString(), "%PDF");
    await page.emulateMedia({ media: "screen" });
    await page.getByRole("button", { name: "保存离线 A4 验收单" }).click();
    await page.waitForFunction(() => !!window.sheet);
    const sheet = await page.evaluate(() => window.sheet);
    assert.equal(sheet.project, "现场 10.1.*.*");
    assert.equal(sheet.tester, "李工");
    assert(!JSON.stringify(sheet).includes(session.target));
    assert.equal(sheet.rows.length, 2);
    await page.getByRole("button", { name: "眼睛" }).click();
    assert.equal(await page.locator("#svg").textContent(), "10.8.9.55");
    assert.equal(
      await page.locator("#value").getAttribute("title"),
      "10.8.9.55",
    );
    assert.equal(
      await page.locator("#form").getAttribute("data-masked-field"),
      null,
    );
    assert.equal(
      await page.locator("#select option").getAttribute("value"),
      null,
    );
  }
  console.log("PASS 外发地址打码、动态值还原、群聊简报、结果长图和 A4 验收单");
} finally {
  await browser?.close();
  await server.close();
}
