import test from "node:test";
import assert from "node:assert/strict";
import { access, mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createServer } from "node:http";
import { spawn } from "node:child_process";
import { setTimeout as sleep } from "node:timers/promises";

import { build } from "esbuild";

const fixtures = [
  ["Chromium 分层诊断：改目标、取消后迟到、同地址切网、离线与恢复","diagnosis-scope-browser","DIAG_SCOPE_PASS"],
  ["Chromium 地址矩阵安全重读、慢计算和直传切网", "field-state-browser", "FIELD_STATE_PASS"],
  ["Chromium 现场交接：空白保护、整改复测、打码、视频证据隔离", "handover-review-browser", "HANDOVER_REVIEW_PASS"],
  ["Chromium 子网修改撤回旧结果与 AI 入口、现场名称校验与就近提示", "field-edit-browser", "FIELD_EDIT_PASS"],
  ["Chromium AI 交接：点结果带入草稿，最近结果可选，遮蔽现场网络信息","ai-handoff-browser","AI_HANDOFF_PASS",800,480],
  ["Chromium 横屏路由负载：确认、停止、台数与单机分离、脱敏交接", "routeload-browser", "ROUTE_LOAD_PASS", 800, 480],
  ["Chromium 横屏软键盘：焦点滚动避开底栏，并支持内层滚动区", "focus-input-browser", "FOCUS_INPUT_PASS", 800, 240],
  ["Chromium 横屏值守、同步时间轴、平台清单与离线分享","watchfield-browser","WATCH_FIELD_PASS",800,480],
  ["Chromium 后台任务：跨页去重而保活、长 Ping 目标与计时、停止","activity-browser","ACTIVITY_PASS"],
  ["Chromium Root 抓包：实时摘要、切页恢复、停止并原样保存","root-capture-browser","CAPTURE_PASS"],
  ["Chromium 快传后台收件：接收、拒绝、查看文字和打码隐藏","drop-notice-browser","DROP_NOTICE_PASS"],
  ["Chromium 快传中断显示两端字节与已知的清理结果","drop-progress-browser","DROP_PROGRESS_PASS"],
  ["Chromium 实时视频：兼容播放、切路、断流重连、手动停止和切页续接","live-video-browser","LIVE_VIDEO_PASS"],
  ["Chromium 三层盘点：选择网段、证据标签、停止任务和导出筛选结果","l3-browser","L3_PASS"],
  ["Chromium 固定卡跨 Ping、巡检及找回，切网立即隔离", "pinned-workflow-browser", "PIN_WORKFLOW_PASS"],
  ["Chromium 单地址查占用：四种结论、网卡绑定与切目标清除旧证据", "occupancy-browser", "OCCUPANCY_PASS"],
  ["Chromium 设备扫描：同 IP 独立勾选、复扫保留、接口隔离、摘要归属", "scan-browser", "SCAN_PASS"],
  ["Chromium 系统分享 XML：冷暖启动、撞 IP 候选和原始字节另存", "shared-xml-browser", "SHARED_XML_PASS"],
  ["Chromium 会话诊断：开关确认、所选网卡和离线阶梯", "sessionbench-browser", "BENCH_PASS"],
  ["Chromium 海康找回：网卡、MAC、密保、二维码原文与相册", "recovery-browser", "RECOVERY_PASS"],
  ["Chromium 现场图：拍照、触控、保存、CAD 和外发巡检图", "map-browser", "MAP_PASS"],
  ["Chromium 排障树：独立编辑、流程图选卡、编辑成环、删除与新建下游", "branch-tree-browser", "PLAYBOOK_PASS"],
  ["Chromium 软键盘短屏：流程图与属性区都可操作", "branch-tree-browser", "PLAYBOOK_PASS", 480, 240],
  ["Chromium 横屏工程宝：折叠区展开时流程图与卡片编辑保持独立滚动", "branch-tree-browser", "PLAYBOOK_PASS", 640, 320],
];

for (const [title, fixture, expected, width = 360, height = 800] of fixtures) test(
  title,
  { timeout: 90000 },
  async (t) => {
    const candidates = [
      process.env.CHROME_BIN,
      "/usr/bin/chromium",
      "/usr/bin/google-chrome",
      "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
      ...[process.env.ProgramFiles, process.env["ProgramFiles(x86)"]]
        .filter(Boolean)
        .flatMap((dir) => [
          path.join(dir, "Google/Chrome/Application/chrome.exe"),
          path.join(dir, "Microsoft/Edge/Application/msedge.exe"),
        ]),
    ];
    let chrome;
    for (const exe of candidates.filter(Boolean)) {
      try {
        await access(exe);
        chrome = exe;
        break;
      } catch {}
    }
    if (!chrome) {
      t.skip("本机未找到 Chromium，可用 CHROME_BIN 指定路径。");
      return;
    }
    const entry = fileURLToPath(new URL("./" + fixture + ".tsx", import.meta.url));
    const bundle = await build({
      entryPoints: [entry],
      plugins: [{name:"vite-raw-text",setup(builder) {
        builder.onResolve({filter:/\?raw$/}, args=>({path:path.resolve(args.resolveDir,args.path.slice(0,-4)),namespace:"raw-text"}));
        builder.onLoad({filter:/.*/,namespace:"raw-text"}, async args=>({contents:await readFile(args.path,"utf8"),loader:"text"}));
      }}],
      outdir: "test-assets",
      write: false,
      bundle: true,
      jsx: "automatic",
      define: { "process.env.NODE_ENV": '"production"' },
    });
    const resources = new Map(
      bundle.outputFiles.map((f) => [path.basename(f.path), f.contents]),
    );
    // Exercise the same offline compatibility script shipped inside the Android APK.
    const legacyRecovery = fixture === "recovery-browser";
    if (legacyRecovery) {
      const compat = new URL("../../android/app/src/main/assets/www/webview-compat.js", import.meta.url);
      resources.set("webview-compat.js", await readFile(compat));
    }
    const server = createServer((req, res) => {
      if (req.url === "/") {
        res.setHeader("content-type", "text/html;charset=utf-8");
        res.end(
          '<!doctype html><html><meta name="viewport" content="width=device-width,initial-scale=1"><meta charset="utf-8"><link rel="stylesheet" href="' + fixture + '.css">' +
          (legacyRecovery ? "<script>delete Array.prototype.findIndex; window.findIndexMissingAtBoot = typeof [].findIndex === 'undefined';</script>" +
            '<script src="webview-compat.js"></script>' : '') +
          '<div id="root"></div><script src="' + fixture + '.js"></script></html>',
        );
        return;
      }
      if (fixture === "live-video-browser" && req.url.startsWith("/api/cctv/live/media/")) {
        res.setHeader("content-type", "image/svg+xml");
        res.end('<svg xmlns="http://www.w3.org/2000/svg" width="16" height="9"><rect width="16" height="9" fill="green"/></svg>');
        return;
      }
      const resource = resources.get(req.url.slice(1));
      if (!resource) {
        res.writeHead(404);
        res.end();
        return;
      }
      res.setHeader(
        "content-type",
        req.url.endsWith(".css") ? "text/css" : "text/javascript",
      );
      res.end(resource);
    });
    await new Promise((resolve, reject) => {
      server.once("error", reject);
      server.listen(0, "127.0.0.1", resolve);
    });
    const dir = await mkdtemp(path.join(tmpdir(), "netpulse-map-test-"));
    const child = spawn(
      chrome,
      [
        "--headless",
        "--disable-gpu",
        "--no-sandbox",
        "--disable-dev-shm-usage",
        "--disable-background-networking",
        "--no-first-run",
        "--remote-debugging-port=0",
        "--user-data-dir=" + dir,
        "about:blank",
      ],
      { stdio: "ignore" },
    );
    let socket;
    try {
      let port;
      for (let i = 0; i < 150; i++) {
        if (child.exitCode !== null)
          throw Error("Chromium 已退出 " + child.exitCode);
        try {
          port = (
            await readFile(path.join(dir, "DevToolsActivePort"), "utf8")
          ).split("\n")[0];
          break;
        } catch {
          await sleep(100);
        }
      }
      assert.ok(port, "Chromium 启动超时");
      let target;
      // The DevTools port can be ready before Chromium creates the first page.
      for (let i = 0; i < 30; i++) {
        const targets = await (await fetch("http://127.0.0.1:" + port + "/json/list")).json();
        target = targets.find(item => item.type === "page");
        if (target) break;
        await sleep(100);
      }
      assert.ok(target, "Chromium 调试页面创建超时");
      socket = new WebSocket(target.webSocketDebuggerUrl);
      await new Promise((resolve, reject) => {
        socket.onopen = resolve;
        socket.onerror = reject;
      });
      let serial = 0;
      const pending = new Map();
      socket.onmessage = (e) => {
        const msg = JSON.parse(e.data);
        if (!pending.has(msg.id)) return;
        const done = pending.get(msg.id);
        pending.delete(msg.id);
        msg.error
          ? done.reject(Error(msg.error.message))
          : done.resolve(msg.result);
      };
      function cdp(method, params = {}) {
        const id = ++serial;
        return new Promise((resolve, reject) => {
          pending.set(id, { resolve, reject });
          socket.send(JSON.stringify({ id, method, params }));
        });
      }
      await cdp("Emulation.setDeviceMetricsOverride", {
        width,
        height,
        deviceScaleFactor: 1,
        mobile: true,
      });
      if (fixture === "focus-input-browser") await cdp("Emulation.setFocusEmulationEnabled", { enabled: true });
      await cdp("Page.navigate", {
        url: "http://127.0.0.1:" + server.address().port + "/",
      });
      let result = "";
      for (let i = 0; i < 250; i++) {
        const v = await cdp("Runtime.evaluate", {
          expression: "document.body?.dataset.result || ''",
          returnByValue: true,
        });
        result = v.result.value;
        if (result) break;
        await sleep(100);
      }
      if (!result) {
        const state = await cdp("Runtime.evaluate", {
          expression: "document.body?.innerText",
          returnByValue: true,
        });
        throw Error("浏览器回归未完成 " + state.result.value);
      }
      assert.equal(result, expected);
    } finally {
      socket?.close();
      if (child.exitCode === null) {
        child.kill();
        await Promise.race([
          new Promise((r) => child.once("exit", r)),
          sleep(1500),
        ]);
      }
      await new Promise((r) => server.close(r));
      await rm(dir, {
        recursive: true,
        force: true,
        maxRetries: 5,
        retryDelay: 100,
      });
    }
  },
);
