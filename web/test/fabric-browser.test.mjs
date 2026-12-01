import test from "node:test";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";

import { access, mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

test(
  "Chromium 从凭据库读取交换机、取消单口供电预览、确认单次写入",
  { timeout: 60000 },
  async (t) => {
    const candidates = [
      process.env.CHROME_BIN,
      "/usr/bin/chromium",
      "/usr/bin/google-chrome",
    ];
    let chrome;
    for (const candidate of candidates.filter(Boolean)) {
      try {
        await access(candidate);
        chrome = candidate;
        break;
      } catch {}
    }
    if (!chrome) return t.skip("本机未配置 Chromium");
    const web = fileURLToPath(new URL("../", import.meta.url));
    const script = await build({
      stdin: {
        resolveDir: web,
        loader: "tsx",
        contents: `
      import {createRoot} from "react-dom/client";
      import Fabric from "./src/Fabric";
      const root=createRoot(document.querySelector("#app"));
      const host="10.19.0.8";
      const tick=()=>new Promise(resolve=>setTimeout(resolve,20));
      const until=async f=>{for(let i=0;i<180;i++){const v=f();if(v)return v;await tick()}throw Error("missing control "+f)};
      const button=s=>[...document.querySelectorAll("button")].find(b=>b.textContent.trim()===s&&!b.disabled);
      window.NetPulseNative={
        getConnection:()=>JSON.stringify({port:location.port,token:"fixture"}),
        readManagedSecret:(_,scope)=>JSON.parse(scope)[3]==="write"?"fixture-write":"fixture-read"
      };
      root.render(<Fabric mode="audit" siteId="fixture-site" masked={false} onJump={()=>{}}/>);
      (async()=>{
        const input=await until(()=>document.querySelector("input"));
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(input,host);
        input.dispatchEvent(new Event("input",{bubbles:true}));
        (await until(()=>button("读取交换机"))).click();
        await until(()=>document.querySelectorAll(".fabric-ports button").length===48);
        (await until(()=>button("重启此口供电"))).click();
        (await until(()=>button("取消"))).click();
        if(document.querySelector("[role=alertdialog]")) await until(()=>!document.querySelector("[role=alertdialog]"));
        (await until(()=>button("重启此口供电"))).click();
        (await until(()=>button("确认断电并恢复"))).click();
        await until(()=>document.querySelector(".notice")?.textContent.includes("已重新启用"));
        if (/fixture-read|fixture-write/.test(document.body.innerText)) throw Error("rendered credential");
      })().then(()=>fetch("/finished",{method:"POST",body:"passed"}),e=>fetch("/finished",{method:"POST",body:String(e)}))
    `,
      },
      outdir: "fixture",
      bundle: true,
      jsx: "automatic",
      write: false,
      define: { "process.env.NODE_ENV": '"production"' },
    });
    const js = script.outputFiles.find((f) => f.path.endsWith(".js")).contents;
    const calls = [];
    let finish;
    const finished = new Promise((resolve) => {
      finish = resolve;
    });
    const server = createServer(async (req, res) => {
      if (req.url === "/") {
        res.setHeader("Content-Type", "text/html;charset=utf-8");
        res.end(
          '<meta charset="utf-8"><div id="app"></div><script src="test.js"></script>',
        );
        return;
      }
      if (req.url === "/test.js") {
        res.setHeader("Content-Type", "text/javascript");
        res.end(js);
        return;
      }
      if (req.url === "/finished") {
        let body = "";
        for await (const chunk of req) body += chunk;
        res.end("OK");
        finish(body);
        return;
      }
      if (!req.url.startsWith("/api/fabric/")) {
        res.writeHead(404);
        res.end();
        return;
      }
      const action = req.url.split("/").pop();
      let body = "";
      for await (const chunk of req) body += chunk;
      const q = JSON.parse(body);
      calls.push({ action, q });
      res.setHeader("Content-Type", "application/json");
      let result;
      if (action === "audit")
        result = {
          target: q.target,
          system: { name: "fixture-switch" },
          ports: Array.from({ length: 48 }, (_, i) => ({
            index: String(i + 1),
            name: "GE" + (i + 1),
            up: i % 2 === 0,
          })),
          poe: {
            ports: [{ group: "1", port: "6", adminEnabled: true }],
            budgets: [],
          },
        };
      else if (action === "poe-preview")
        result = {
          group: q.group,
          port: q.port,
          target: q.target,
          ticket: "preview" + calls.length,
        };
      else result = { restored: true };
      res.end(JSON.stringify(result));
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    const profile = await mkdtemp(path.join(tmpdir(), "netpulse-fabric-"));
    const child = spawn(
      chrome,
      [
        "--headless",
        "--no-sandbox",
        "--disable-gpu",
        "--disable-dev-shm-usage",
        "--disable-background-networking",
        "--user-data-dir=" + profile,
        "http://127.0.0.1:" + server.address().port,
      ],
      { stdio: "ignore" },
    );
    const exited = new Promise((resolve) => child.once("exit", resolve));
    let timer;
    try {
      const result = await Promise.race([
        finished,
        exited,
        new Promise((resolve) => {
          timer = setTimeout(() => resolve("Chromium timeout"), 35000);
        }),
      ]);
      assert.equal(result, "passed");
      assert.deepEqual(
        calls.map((c) => c.action),
        ["audit", "poe-preview", "poe-preview", "poe-cycle"],
      );
      const [audit, first, second, cycle] = calls.map((c) => c.q);
      assert.equal(audit.community, "fixture-read");
      assert.equal(first.community, undefined);
      assert.equal(second.community, undefined);
      assert.equal(cycle.community, "fixture-write");
      assert.equal(cycle.ticket, "preview3");
      assert.equal(cycle.confirmed, true);
      assert.equal(cycle.target, audit.target);
      assert.equal(cycle.port, "6");
      assert.equal(cycle.siteId, "fixture-site");
    } finally {
      clearTimeout(timer);
      child.kill();
      await exited;
      server.closeAllConnections();
      await new Promise((resolve) => server.close(resolve));
      await rm(profile, { force: true, recursive: true, maxRetries: 3 });
    }
  },
);
