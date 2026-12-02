import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import path from "node:path";
import { after, before, test } from "node:test";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const web = fileURLToPath(new URL("../", import.meta.url));
const tree = {
  schema: "netpulse.playbook/2", name: "分支", start: "a",
  nodes: [
    { id: "a", title: "检查", type: "probe", action: "health", routes: [{ next: "b" }] },
    { id: "b", title: "查看", type: "choice", choices: [
      { label: "回到检查", next: "a" }, { label: "原地", next: "b" },
      { label: "已删除", next: "gone" }, { label: "尚未填写", next: "" },
    ] },
    { id: "c", title: "待连接", type: "ending", steps: ["记录现象"] },
  ],
};
let bundleDir, render;

before(async () => {
  bundleDir = await mkdtemp(path.join(tmpdir(), "netpulse-tree-map-"));
  const file = path.join(bundleDir, "render.cjs");
  await build({
    stdin: { resolveDir: web, loader: "tsx", contents: `
      import {renderToStaticMarkup} from "react-dom/server";
      import {TreeMap} from "./src/TreeMap";
      export const render = props => renderToStaticMarkup(<TreeMap {...props}/>);
    ` },
    bundle: true, platform: "node", format: "cjs", jsx: "automatic", outfile: file,
    define: { "process.env.NODE_ENV": '"production"' },
  });
  ({ render } = createRequire(import.meta.url)(file));
});
after(async () => { if (bundleDir) await rm(bundleDir, { recursive: true, force: true }); });

function tagFor(html, id) {
  const tag = html.match(new RegExp('<button\\b[^>]*data-node-id="' + id + '"[^>]*>'));
  assert.ok(tag, "应渲染节点 " + id);
  return tag[0];
}

test("编辑流程图保留双向环和自环，过滤空目标和已删除目标", () => {
  const html = render({ mode: "edit", tree, selectedId: "b", onSelect() {} });
  assert.equal((html.match(/<path\b/g) || []).length, 3);
  assert.match(html, /data-from="b" data-to="a" data-active="true"/);
  assert.match(html, /data-from="b" data-to="b" data-active="true"/);
  assert.match(html, /data-from="a" data-to="b" data-active="false"/);
  assert.doesNotMatch(html, /data-to="(?:gone|)"|NaN|Infinity/);
  assert.match(tagFor(html, "c"), /data-orphan="true"/);
  assert.match(tagFor(html, "b"), /aria-pressed="true"/);
});

test("草稿暂缺起点时，整列未连线节点依然可选且空草稿保持有效画布", () => {
  const options = { mode: "edit", selectedId: "", onSelect() {} };
  const html = render({ ...options, tree: { ...tree, start: "missing" } });
  const placements = tree.nodes.map(n => {
    const tag = tagFor(html, n.id);
    assert.match(tag, /data-orphan="true"/);
    assert.doesNotMatch(tag, /disabled/);
    return tag.match(/left:([\d.]+)px/)[1];
  });
  assert.equal(new Set(placements).size, 1);
  const empty = render({ ...options, tree: { ...tree, start: "", nodes: [] } });
  assert.doesNotMatch(empty, /<button\b|<path\b|NaN|Infinity/);
});

test("运行流程图仅允许回到已走节点，忙碌时禁止回退", () => {
  const props = { tree, current: "b", visited: ["a"], busy: false, onRewind() {} };
  const html = render(props); // Existing callers may omit mode.
  assert.doesNotMatch(tagFor(html, "a"), /disabled/);
  assert.match(tagFor(html, "b"), /aria-current="step"/);
  assert.match(tagFor(html, "c"), /disabled/);
  assert.match(html, /data-from="a" data-to="b" data-active="true"/);
  assert.match(tagFor(render({ ...props, mode: "run", busy: true }), "a"), /disabled/);
});
