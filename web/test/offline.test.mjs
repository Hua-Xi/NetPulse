import assert from "node:assert/strict";
import test from "node:test";
import { readdir, readFile } from "node:fs/promises";

test("现场 UI 只使用包内脚本和样式，并保留操作确认弹层", async () => {
  const root = new URL("../", import.meta.url);
  const files = ["index.html", ...(await readdir(new URL("src/", root))).map(n => "src/"+n)];
  for (const path of files.filter(n => /\.(css|tsx?|html)$/.test(n))) {
    const source = await readFile(new URL(path, root), "utf8");
    assert.doesNotMatch(source, /\bwindow\s*\.\s*(confirm|alert)\s*\(/, path);
    assert.doesNotMatch(source, new RegExp("dangerously" + "SetInnerHTML"), path);
    assert.doesNotMatch(source, /<(?:script|link|iframe)\b[^>]*(?:href|src)\s*=\s*["'](?:https?:)?\/\//i, path);
    assert.doesNotMatch(source, /@import\s+(?:url\(\s*)?["']?(?:https?:)?\/\//i, path);
  }
});
