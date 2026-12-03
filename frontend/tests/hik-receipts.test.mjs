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
import {HikRecoveryBatch} from '/src/HikRecoveryBatch.tsx';
import {DecisionProvider} from '/src/Dialog.tsx';
function TestForm() {
  const [devices,setDevices] = useState(${JSON.stringify(devices)});
  return <><HikReceiptList candidates={devices} onApply={(row,code,password) => window.chosen.push([row.serial,code,password || null])}/>
    <button onClick={()=>setDevices(rows=>rows.slice(1))}>更新设备</button></>;
}
window.chosen=[];
const batchDevices = ${JSON.stringify([cameraA, {...cameraA,index:7,ip:"192.0.2.001",mac:"02:00:00:00:00:01",model:"当前网卡的设备"}, {...cameraB, ip:cameraA.ip,index:7}])}.map(d => ({...d, details:{activation:"true"}}));
function Batch() {
  const [stored,setStored] = useState([]);
  const [busy,setBusy] = useState(false);
  return <DecisionProvider><fieldset disabled={busy}><HikRecoveryBatch candidates={batchDevices} nic={7} observedAt="" busy={busy} setBusy={setBusy}
    invalidate={d=>setStored(s=>s.filter(i=>i.serial!==d.serial))} stored={stored} store={r=>setStored(s=>[...s,r])}
    showQR={(_,raw)=>window.viewed=raw}/></fieldset></DecisionProvider>;
}
window.resets = [];
window.go={main:{App:{
  CameraSADPResetActivated:async(index,mac,ip,serial,code,password)=>{
    window.resets.push([mac,serial,code]);
    if(serial===batchDevices[0].serial)throw Error("结果待核对：已发出请求，未收到明确回执");
    return "";
  },
  InspectCameraSADP:async(_,mac)=>({serial:batchDevices.find(d=>d.mac===mac).serial}),
  CameraSADPRequest:async(_,mac)=>({qrText:"fixture-"+mac,filename400:"fixture.xml"}),
  SaveHik400Requests:async files=>{window.archive=files;return "fixture.zip"},
}}};
createRoot(document.getElementById('app')).render(location.pathname.endsWith("/batch") ? <Batch/> : <TestForm/>);`;
const server = await createServer({
  logLevel: "error",
  cacheDir: "node_modules/.vite-hik-receipts",
  server: { host: "127.0.0.1", port: 0, hmr: false },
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
  const {matchHikReceipts: match, dedupeRecoveryCandidates, hasRecoveryIPConflict, validHikCode, validHikResetPassword: validPassword} = await server.ssrLoadModule("/src/HikReceiptList.tsx");
  for (const valid of ["12345678", "安".repeat(5), "🎥".repeat(4), "a".repeat(16)]) assert(validPassword(valid));
  for (const invalid of ["a".repeat(7), "a".repeat(17), "安".repeat(6), "abcde\u0085xyz", "abcde\ud800xyz", "abcde\nxyz"]) assert(!validPassword(invalid));
  const duplicate = {...cameraA,index:7,ip:"192.0.2.001",mac:"02:00:00:00:00:01"};
  const another = {...cameraB,ip:cameraA.ip};
  assert.deepEqual(dedupeRecoveryCandidates([cameraA,duplicate,another],7),[duplicate,another]);
  assert.equal(hasRecoveryIPConflict(cameraA,[duplicate]),false);
  assert.equal(hasRecoveryIPConflict(cameraA,[duplicate,{...another,mac:""}]),false);
  assert.equal(hasRecoveryIPConflict(cameraA,[duplicate,another]),true);
  assert.equal(match(cameraA.ip+" A1b2C3d4",[cameraA,duplicate]).matches.length,1);
  const longCode = "m25r".repeat(43);
  assert(validHikCode(longCode));
  assert.equal(match("TEST-SERIAL-A " + longCode, devices).matches[0]?.code, longCode);
  assert(!validHikCode(longCode + "\n"));
  const {recoveryQRText} = await server.ssrLoadModule("/src/recoveryGuides.ts");
  const challenge = "CAAAAAAAAAAAAAAAAAAAAAAA";
  const material = {qrText: challenge, challenge, requestType: "getcode"};
  const model = "DS-K1T6QT-F71AM";
  assert.equal(recoveryQRText(material, model), "https://support.hikvision.com/online?code=B:" + model + "**" + challenge);
  assert.equal(recoveryQRText(material, undefined), challenge);
  const rawIPC = "+/AA".repeat(43) + "+w==";
  const encryptMaterial = {qrText:rawIPC, challenge:rawIPC, requestType:"getencryptstring"};
  for (const [name, serial] of [
    ["DS-2CD3T46WD-I3", "DS-2CD3T46WD-I320261203CCD62346169"],
    ["DS-7816NB-K2", "DS-7816NB-K220261203CCD72346169"],
  ]) {
    const expected = `https://support.hikvision.com/online?code=${name}**${rawIPC}${serial}`;
    assert.equal(recoveryQRText(encryptMaterial, name, serial), expected);
    assert.equal(recoveryQRText({...encryptMaterial, qrText:expected}, name, serial), expected);
    assert.equal(recoveryQRText(encryptMaterial, name, serial.slice(-9)), rawIPC);
    assert.equal(recoveryQRText(encryptMaterial, undefined, serial), rawIPC);
    assert.equal(encryptMaterial.challenge, rawIPC);
  }
  const valid = "TEST-SERIAL-A G0c700aB\r\n\n192.0.2.2\t00070001";
  const result = match(valid, devices);
  assert.deepEqual(result.errors, []);
  assert.deepEqual(result.matches, [{device:cameraA, code:"G0c700aB", line:1},{device:cameraB, code:"00070001", line:3}]);
  for (const [text, rows, message] of [
    [valid + "\n192.0.2.1 99990000", devices, /第 4 行.*第 1 行/],
    ["192.0.2.1 00070000\n192.0.2.1 00070000", devices, /第 2 行.*第 1 行/],
    ["192.0.2.1 00070000", [...devices, {...cameraB,ip:cameraA.ip,index:2}], /多台设备/],
    ["TEST-SERIAL-A 00070000", [cameraA, {...cameraB,serial:cameraA.serial}], /多台设备/],
    ["192.0.2.1 00070000", [{...cameraA,serial:""}], /缺少序列号/],
    ["192.0.2.1 00070000", [{...cameraA,mac:""}], /缺少序列号/],
    ["OTHER 00070000", devices, /没有匹配/],
    ["192.0.2. 00070000", devices, /没有匹配/],
    ["TEST-SERIAL-A 999900000", devices, /8 位官方安全码或单行长口令/],
    ["TEST-SERIAL-A ９９９９００００", devices, /8 位官方安全码或单行长口令/],
    ["TEST-SERIAL-A 00070000 trailing", devices, /8 位官方安全码或单行长口令/],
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
    page.on("pageerror", error => console.error(error.message));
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
    const first = page.getByLabel("共用新密码（8–16 位字母/数字/符号）", {exact:true});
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
      [["TEST-SERIAL-A","G0c700aB",shared],["TEST-SERIAL-B","00070001",shared]]);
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
    await page.goto(server.resolvedUrls.local[0] + "receipt-form/batch");
    await page.getByText("海康批量激活 / 重置", {exact:true}).click();
    assert.equal(await page.getByRole("checkbox").count(),2);
    assert.equal(await page.getByText(/当前网卡的设备/).count(),1);
    for (const row of [cameraA,cameraB]) await page.getByRole("checkbox", {name:new RegExp(row.serial)}).check();
    const text = page.getByLabel("粘贴安全码清单", {exact:false});
    const fill = page.getByRole("button", {name:"填入已勾选设备"});
    await text.fill("192.0.2.1 12Ab34Cd");
    await fill.click();
    await page.getByText(/设备标识有歧义/).waitFor();
    await page.getByRole("button",{name:"获取所选设备二维码并导出 ZIP"}).click();
    await page.getByRole("button",{name:"确认执行"}).click();
    await page.getByText(/2 份申请已保存为 ZIP/).waitFor();
    assert.equal(await page.getByRole("button",{name:"查看此设备二维码"}).count(),2);
    assert.deepEqual(await page.evaluate(()=>window.archive.map(r=>r.serial)), [cameraA.serial,cameraB.serial]);
    await text.fill("TEST-SERIAL-A 12Ab34Cd\nTEST-SERIAL-B d4b6e84a");
    await fill.click();
    await page.getByLabel("本批新密码（8–16 位字母/数字/符号）",{exact:true}).fill("Test!Secure9");
    await page.getByLabel("再次输入本批新密码",{exact:true}).fill("Test!Secure9");
    const submit = page.getByRole("button",{name:"提交所选设备重置"});
    await submit.click();
    await page.getByRole("button",{name:"取消",exact:true}).click();
    assert.deepEqual(await page.evaluate(()=>window.resets), []);
    await submit.click();
    await page.getByRole("button",{name:"确认执行"}).click();
    await page.getByText(/结果待核对：已发出请求/).waitFor();
    await page.getByText("已受理，请用新密码登录核对。").waitFor();
    assert.deepEqual(await page.evaluate(()=>window.resets), [
      ["02:00:00:00:00:01",cameraA.serial,"12Ab34Cd"],[cameraB.mac,cameraB.serial,"d4b6e84a"],
    ]);
    assert(await submit.isDisabled());
  }
} finally {
  await browser?.close();
  await server.close();
}
