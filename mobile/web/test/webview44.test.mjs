import assert from "node:assert/strict";
import test from "node:test";
import vm from "node:vm";
import { parse } from "acorn";
import { build } from "vite";
import postcss from "postcss";

test("Chrome 44 离线前端以 ES5 启动，先加载本地 Polyfill 和配色回退", async () => {
  const bundle = await build({ logLevel: "silent", build: { write: false } });
  const asset = name => String(bundle.output.find(file => file.fileName === name).source);
  const html = asset("index.html");
  const tags = [...html.matchAll(/<script\b[^>]*>/g)].map(match => match[0]);
  assert.equal(tags.length, 2);
  assert.match(tags[0], /src="\.\/webview-compat\.js"/);
  assert.doesNotMatch(tags[0], /\b(?:async|defer|module)\b/);
  assert.doesNotMatch(tags[1], /\b(?:async|module)\b/);

  const chunk = bundle.output.find(file => file.type === "chunk" && file.isEntry);
  assert.ok(tags[1].includes('src="./' + chunk.fileName + '"'));
  const boot = asset("webview-compat.js");
  for (const script of [boot, chunk.code]) parse(script, { ecmaVersion: 5 });
  const css = asset(bundle.output.find(file => /\/style-.+\.css$/.test(file.fileName)).fileName);
  assert.match(css, /background:\s*#101b1c;\s*background:\s*var\(--bg\)/);
  assert.match(css, /color:\s*#e9f1e9;\s*color:\s*var\(--ink\)/);
  const light = asset("assets/legacy-light.css");
  for (const stylesheet of [css, light]) {
    postcss.parse(stylesheet).walkDecls(({ prop, value }) => {
      assert.doesNotMatch(prop, /^(?:gap|row-gap|column-gap|grid(?:-.+)?|aspect-ratio)$/i);
      if (prop === "display") assert.doesNotMatch(value, /^(?:inline-)?grid$/i);
      if (prop === "position") assert.doesNotMatch(value, /^(?:-webkit-)?sticky$/i);
    });
  }
  assert.doesNotMatch(light, /var\(--/);
  assert.match(light, /background:\s*#f2f4ec/);
  assert.match(light, /color:\s*#17231c/);
  assert.match(html, /id="legacy-light-theme"[^>]*media="not all"/);

  const mount = new Error("Reached React root");
  const context = vm.createContext({
    setTimeout, clearTimeout,
    document: { getElementById(id) { assert.equal(id, "root"); throw mount; } },
  });
  vm.runInContext(`
    window = this;
    delete Object.assign;
    delete Object.getOwnPropertyDescriptors;
    delete Object.entries;
    delete Object.values;
    delete Array.prototype.includes;
    delete Array.prototype.find;
    delete Array.prototype.findIndex;
    delete Array.from;
    delete String.prototype.startsWith;
    delete String.prototype.endsWith;
    delete String.prototype.includes;
    delete Promise;
    delete Map;
    delete Set;
    delete Symbol;
  `, context);
  assert.equal(vm.runInContext("typeof Array.prototype.findIndex", context), "undefined");
  vm.runInContext(boot, context);
  assert.equal(vm.runInContext(`
    (function () {
      var symbol = Symbol("field"), source = {};
      Object.defineProperty(source, symbol, { get: function () { return 23; } });
      Object.defineProperty(source, "__proto__", { value: 44 });
      var result = Object.defineProperties({}, Object.getOwnPropertyDescriptors(source));
      return result[symbol] === 23 && result.__proto__ === 44 &&
        !Object.getOwnPropertyDescriptor(result, symbol).enumerable &&
        !Object.getOwnPropertyDescriptor(Object, "getOwnPropertyDescriptors").enumerable;
    })()
  `, context), true);
  assert.equal(await vm.runInContext(`
    Promise.resolve(Object.assign({}, { n: 44 })).then(function (result) {
      var values = Array.from(new Set(Object.values(result)));
      return Object.entries(result)[0][0] === 'n' && values.includes(44) &&
        values.find(function (n) { return n === 44; }) === 44 &&
        values.findIndex(function (n) { return n === 44; }) === 0 &&
        values.findIndex(function (n) { return n === 45; }) === -1 &&
        'chrome44'.startsWith('chrome') && 'chrome44'.endsWith('44') &&
        'chrome44'.includes('ome') && new URL('http://127.0.0.1:8080/').port === '8080';
    })
  `, context), true);
  assert.throws(() => vm.runInContext(chunk.code, context), error => error === mount);
});
