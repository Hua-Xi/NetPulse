// SPDX-License-Identifier: GPL-3.0-only
import assert from "node:assert/strict";
import { createServer } from "vite";
import { chromium } from "playwright-core";

const cameraA = { protocol: "SADP", serial: "TEST-SERIAL-A", ip: "192.0.2.1", mac: "02-00-00-00-00-01", index: 1 };
const cameraB = { ...cameraA, serial: "TEST-SERIAL-B", ip: "192.0.2.2", mac: "02-00-00-00-00-02" };
const devices = [cameraA, cameraB, { ...cameraA, protocol: "DHIP", serial: "OTHER", ip: "192.0.2.3" }];
const form = `import React, {useState} from 'react';
import {createRoot} from 'react-dom/client';
import {HikReceiptList} from '/src/HikReceiptList.tsx';
function TestForm() {
  const [devices,setDevices] = useState(${JSON.stringify(devices)});
  return <><HikReceiptList candidates={devices} onApply={(row,code,password) => window.chosen.push([row.serial,code,password || null])}/>
    <button onClick={()=>setDevices(rows=>rows.slice(1))}>更新设备</button></>;
}
window.chosen=[];
createRoot(document.getElementById('app')).render(<TestForm/>);`;
const server = await createServer({
  logLevel: "error",
  server: { host: "127.0.0.1", port: 0 },
  plugins: [{
    name: "test-hik-receipt-entry",
    configureServer(s) {
      s.middlewares.use("/receipt-form", (_req,res) => {
        res.setHeader("Content-Type", "text/html; charset=utf-8");
        res.end('<html><div id="app"></div><script type="module" src="/receipt-entry.jsx"></script></html>');
      });
    },
    resolveId(id) { if (id === "/receipt-entry.jsx") return id; },
    load(id) { if (id === "/receipt-entry.jsx") return form; },
  }],
});
let browser;
try {
  const {matchHikReceipts: match, validHikResetPassword: validPassword} = await server.ssrLoadModule("/src/HikReceiptList.tsx");
  for (const valid of ["12345678", "安".repeat(5), "🎥".repeat(4), "a".repeat(16)]) assert(validPassword(valid));
  for (const invalid of ["a".repeat(7), "a".repeat(17), "安".repeat(6), "abcde\u0085xyz", "abcde\ud800xyz", "abcde\nxyz"]) assert(!validPassword(invalid));
  const valid = "TEST-SERIAL-A 00070000\r\n\n192.0.2.2\t00070001";
  const result = match(valid, devices);
  assert.deepEqual(result.errors, []);
  assert.deepEqual(result.matches, [{device:cameraA, code:"00070000", line:1},{device:cameraB, code:"00070001", line:3}]);
  for (const [text, rows, message] of [
    [valid + "\n192.0.2.1 99990000", devices, /第 4 行.*第 1 行/],
    ["192.0.2.1 00070000\n192.0.2.1 00070000", devices, /第 2 行.*第 1 行/],
    ["192.0.2.1 00070000", [...devices, {...cameraB,ip:cameraA.ip,index:2}], /多台设备/],
    ["TEST-SERIAL-A 00070000", [...devices, {...cameraB,serial:cameraA.serial}], /多台设备/],
    ["192.0.2.1 00070000", [{...cameraA,serial:""}], /缺少序列号/],
    ["192.0.2.1 00070000", [{...cameraA,mac:""}], /缺少序列号/],
    ["OTHER 00070000", devices, /没有匹配/],
    ["192.0.2. 00070000", devices, /没有匹配/],
    ["TEST-SERIAL-A 999900000", devices, /8 位数字/],
    ["TEST-SERIAL-A ９９９９００００", devices, /8 位数字/],
    ["TEST-SERIAL-A 00070000 trailing", devices, /8 位数字/],
    [" ", devices, /请先粘贴/],
  ]) {
    const invalid = match(text, rows);
    assert.equal(invalid.matches.length, 0);
    assert.match(invalid.errors.join(" "), message);
    assert.doesNotMatch(invalid.errors.join(" "), /99990000|00070000/);
  }
  if (process.platform === "win32" || process.env.NETPULSE_TEST_BROWSER) {
    await server.listen();
    browser = await chromium.launch(process.env.NETPULSE_TEST_BROWSER
      ? { executablePath: process.env.NETPULSE_TEST_BROWSER, headless: true }
      : { channel: "msedge", headless: true });
    const page = await browser.newPage();
    page.setDefaultTimeout(8000);
    await page.goto(server.resolvedUrls.local[0] + "receipt-form");
    await page.locator("summary").click();
    await page.locator("textarea").fill(valid);
    await page.getByRole("button", {name:"匹配当前设备"}).click();
    assert.equal(await page.locator("textarea").inputValue(), "");
    assert.equal(await page.getByRole("button", {name:"填入此设备"}).count(), 2);
    assert.doesNotMatch(await page.locator("body").innerText(), /0007000[01]/);
    assert.deepEqual(await page.evaluate(()=>window.chosen), []);
    await page.getByRole("button", {name:"填入此设备"}).nth(1).click();
    assert.deepEqual(await page.evaluate(()=>window.chosen), [["TEST-SERIAL-B","00070001",null]]);
    assert.equal(await page.getByRole("button", {name:"填入此设备"}).count(), 1);
    await page.locator("summary").click();
    await page.locator("summary").click();
    assert.equal(await page.getByRole("button", {name:"填入此设备"}).count(), 0);
    await page.locator("textarea").fill(valid);
    await page.getByRole("button", {name:"匹配当前设备"}).click();
    const common = page.getByLabel("为清单中的设备使用同一新密码");
    assert.equal(await page.locator("input[type=password]").count(), 0);
    await common.check();
    const first = page.getByLabel("共用新密码（8–16 字节）", {exact:true});
    const repeat = page.getByLabel("确认共用新密码", {exact:true});
    const fillRow = page.getByRole("button", {name:"填入此设备"}).first();
    await first.fill("安".repeat(6));
    await repeat.fill("安".repeat(6));
    assert(await fillRow.isDisabled());
    const shared = "🎥".repeat(3);
    await first.fill(shared);
    assert(await fillRow.isDisabled());
    await repeat.fill(shared);
    await fillRow.click();
    await fillRow.click();
    assert.deepEqual((await page.evaluate(()=>window.chosen)).slice(-2),
      [["TEST-SERIAL-A","00070000",shared],["TEST-SERIAL-B","00070001",shared]]);
    assert.equal(await page.locator("input[type=password]").count(), 0);
    await page.locator("textarea").fill(valid);
    await page.getByRole("button", {name:"匹配当前设备"}).click();
    assert.equal(await common.isChecked(), false);
    await common.check();
    assert.equal(await first.inputValue(), "");
    await first.fill(shared);
    await repeat.fill(shared);
    await page.getByRole("button", {name:"更新设备"}).click();
    await page.locator("summary").click();
    assert.equal(await page.getByRole("button", {name:"填入此设备"}).count(), 0);
  }
} finally {
  await browser?.close();
  await server.close();
}
