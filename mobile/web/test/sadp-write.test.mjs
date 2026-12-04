import assert from "node:assert/strict";
import test from "node:test";
import {build} from "esbuild";

const bundle = await build({entryPoints:[new URL("../src/sadpRecovery.ts", import.meta.url).pathname], bundle:true, write:false, format:"esm"});
const {inactiveSADP, matchSADPCodes, sadpMAC, validSADPCode, validSADPPassword, verifySADP400} = await import(
  "data:text/javascript;base64," + Buffer.from(bundle.outputFiles[0].contents).toString("base64"));

const devices = [
  {ip:"192.168.0.3",mac:"AA:BB:CC:DD:EE:10",serial:"TEST-DEVICE-D12345678",activated:"false"},
  {ip:"192.168.0.4",mac:"AA-BB-CC-DD-EE-11",serial:"TEST-DEVICE-D23456789",activated:"true"},
];
test("安全码按完整或短序列号、IP 一对一匹配",()=>{
  for (const identifier of [devices[0].ip,devices[0].serial,"d12345678","１９２。１６８．０．３","ＴＥＳＴ－ＤＥＶＩＣＥ－Ｄ１２３４５６７８"]) {
    const result=matchSADPCodes(identifier+"　ABcd1234\r\n192.168.0.4 87654321",devices);
    assert.equal(result["aa-bb-cc-dd-ee-10"],"ABcd1234");
    assert.equal(result["aa-bb-cc-dd-ee-11"],"87654321");
  }
  assert.throws(()=>matchSADPCodes("192.168.0.3 12345678",[{...devices[0],ipConflict:true}]),/IP 有冲突/);
  assert.throws(()=>matchSADPCodes("192.168.0.77 12345678",devices),/唯一匹配/);
  assert.throws(()=>matchSADPCodes("192.168.0.3 12345678\nD12345678 12345678",devices),/重复/);
  assert.throws(()=>matchSADPCodes("D12345678 12345678",devices.concat({...devices[1],serial:"ANOTHER-D12345678"})),/唯一匹配/);
});
test("密码按 UTF-8 字节数计数，激活状态与设备 MAC 要求明确",()=>{
  assert.equal(validSADPPassword("AbCd1234"),true);
  assert.equal(validSADPPassword("新密码1234567"),true);
  assert.equal(validSADPPassword("新密码12345678"),false);
  assert.equal(validSADPPassword("12345678\u0000"),false);
  assert.equal(validSADPPassword("12345678\u0009"),false);
  assert.equal(validSADPCode("AbCd1234"),true);
  assert.equal(validSADPCode("AbCd123!"),false);
  assert.throws(()=>matchSADPCodes("Ｄ１２３４５６７８　ＡＢｃｄ１２３４",devices),/第 1 行/);
  assert.equal(inactiveSADP(devices[0]),true);
  assert.equal(inactiveSADP(devices[1]),false);
  assert.equal(inactiveSADP({...devices[0],activated:undefined}),false);
  assert.equal(sadpMAC({...devices[0],mac:"01:00:5e:00:00:01"}),"");
});

test("400 XML 按当前材料和完整序列号逐字节核对，保留可见标点",()=>{
  const code=btoa("外".charCodeAt(0).toString(16).repeat(13));
  const file=(challenge,serial)=>({qrText:challenge,xml400:{name:serial.slice(-9)+".xml",data:btoa(challenge+serial)}});
  for(const size of [16,33,36,38,64]) {
    const serial="A/.-"+"x".repeat(size-13)+"D62346169";
    const reply=file(code,serial);
    assert.doesNotThrow(()=>verifySADP400(reply,serial));
    assert.equal(atob(reply.xml400.data),code+serial);
    assert.throws(()=>verifySADP400({...reply,qrText:"A".repeat(64)},serial));
    assert.throws(()=>verifySADP400({...reply,xml400:{...reply.xml400,name:"else.xml"}},serial));
  }
  const serial="ABCDEFGD62346169";
  assert.doesNotThrow(()=>verifySADP400(file("QUJD".repeat(6),serial),serial));
  for(const invalid of ["A".repeat(15),"A".repeat(2049),"A".repeat(65),code+"\n",code+"*",code+"=A"])
    assert.throws(()=>verifySADP400(file(invalid,serial),serial));
  for(const invalid of [serial.slice(1),serial+"!",serial.repeat(5),serial+"\r","A B/678D62346169"])
    assert.throws(()=>verifySADP400(file(code,invalid),invalid));
  assert.throws(()=>verifySADP400({qrText:code,xml400Error:"缺少完整序列号"},serial),/缺少完整序列号/);
});
