import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { access, mkdtemp, readFile, readdir, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { build } from "vite";

const web = fileURLToPath(new URL("../", import.meta.url));

test("生产构建仅渲染文本和普通 React 子节点", { timeout: 60000 }, async t => {
  const dir = await mkdtemp(path.join(tmpdir(), "netpulse-renderer-"));
  try {
    // Use the shipping Vite configuration, CommonJS conversion and minifier.
    await build({
      root: web, logLevel: "silent",
      build: { outDir: dir, emptyOutDir: true, copyPublicDir: false,
        rollupOptions: { input: path.join(web, "test/fixtures/raw-html-renderer.mjs") } },
    });
    const assets = (await readdir(path.join(dir, "assets"))).filter(name => name.endsWith(".js"));
    assert.equal(assets.length, 1);
    const script = await readFile(path.join(dir, "assets", assets[0]), "utf8");
    assert.doesNotMatch(script, /dangerouslySetInnerHTML/);
    await t.test("Chromium 检查挂载、更新与 SVG", async browserTest => {
      let executable;
      for (const candidate of [process.env.CHROME_BIN, "/usr/bin/chromium", "/usr/bin/google-chrome"].filter(Boolean)) {
        try { await access(candidate); executable = candidate; break; } catch {}
      }
      if (!executable) return browserTest.skip("未配置 Chromium；生产构建检查已执行。");
      const page = '<!doctype html><meta charset=utf-8><div id="mount" data-raw-prop="dangerouslySetInnerHTML"></div><script defer src="/renderer.js"></script><script defer src="/result.js"></script>';
      let finish;
      const result = new Promise(resolve => { finish = resolve; });
      const server = createServer((req, res) => {
        if (req.url === "/") { res.setHeader("Content-Type", "text/html"); res.end(page); }
        else if (req.url === "/renderer.js") { res.setHeader("Content-Type", "application/javascript"); res.end(script); }
        else if (req.url === "/result.js") {
          res.setHeader("Content-Type", "application/javascript");
          res.end("fetch('/result', {method:'POST', body:document.body.dataset.check || 'renderer did not run'});");
        } else if (req.method === "POST" && req.url === "/result") {
          let message = "";
          req.on("data", chunk => { message += chunk; });
          req.on("end", () => { res.end("OK"); finish(message); });
        } else { res.writeHead(404); res.end(); }
      });
      await new Promise((resolve, reject) => server.once("error", reject).listen(0, "127.0.0.1", resolve));
      const chrome = spawn(executable, ["--headless", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
        "--disable-background-networking", "--user-data-dir=" + path.join(dir, "profile"), "http://127.0.0.1:" + server.address().port],
        { stdio: "ignore" });
      const exit = new Promise(resolve => chrome.once("exit", resolve));
      let timer;
      try {
        const actual = await Promise.race([result, exit, new Promise(resolve => {
          timer = setTimeout(() => resolve("Chromium timeout"), 30000);
        })]);
        assert.equal(actual, "passed");
      } finally {
        clearTimeout(timer);
        chrome.kill();
        await exit;
        server.closeAllConnections();
        server.close();
      }
    });
  } finally {
    await rm(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
  }
});
