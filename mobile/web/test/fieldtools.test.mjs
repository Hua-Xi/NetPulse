import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";
import React from "react";
import { renderToStaticMarkup as render } from "react-dom/server";

test("现场工具入口可离线渲染，打码时同时撤下下载链接、二维码和复制按钮", async () => {
  const bundle = await build({
    entryPoints: [
      fileURLToPath(new URL("../src/FieldTools.tsx", import.meta.url)),
    ],
    platform: "node",
    format: "cjs",
    packages: "external",
    bundle: true,
    write: false,
    jsx: "automatic",
    loader: { ".css": "empty" },
  });
  const module = { exports: {} };
  new Function("module", "exports", "require", bundle.outputFiles[0].text)(
    module,
    module.exports,
    createRequire(import.meta.url),
  );
  const { DownloadLink, default: FieldTools } = module.exports;
  const view = (component, props) =>
    render(React.createElement(component, props));
  const url = "http://192.168.3.7:8123/download/secret-invite";
  const shown = view(DownloadLink, { url, masked: false, onCopy() {} });
  assert.ok(shown.includes(url));
  assert.match(shown, /src="data:image\/gif;base64,/);
  const masked = view(DownloadLink, { url, masked: true, onCopy() {} });
  assert.match(masked, /已隐藏/);
  assert.doesNotMatch(masked, /192\.168|secret-invite|data:image|<img|<button/);
  const tools = view(FieldTools, { masked: true });
  assert.equal((tools.match(/<option /g) || []).length, 6);
  assert.match(tools, /type="password"/);
  assert.doesNotMatch(tools, /192\.168/);
  assert.match(view(FieldTools, { mode: "share", masked: false }), /选择文件/);
});
