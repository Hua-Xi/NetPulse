import assert from "node:assert/strict";
import test from "node:test";
import { inactiveSADP, matchSADPCodes, sadpMAC, validSADPCode, validSADPPassword } from "../src/sadpRecovery.ts";

const devices = [
  {ip:"192.168.0.3",mac:"AA:BB:CC:DD:EE:10",serial:"TEST-DEVICE-D12345678",activated:"false"},
  {ip:"192.168.0.4",mac:"AA-BB-CC-DD-EE-11",serial:"TEST-DEVICE-D23456789",activated:"true"},
];
test("安全码按完整或短序列号、IP 一对一匹配",()=>{
  for (const identifier of [devices[0].ip,devices[0].serial,"d12345678"]) {
    const result=matchSADPCodes(identifier+" ABcd1234\r\n192.168.0.4 87654321",devices);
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
  assert.equal(validSADPCode("AbCd1234"),true);
  assert.equal(validSADPCode("AbCd123!"),false);
  assert.equal(inactiveSADP(devices[0]),true);
  assert.equal(inactiveSADP(devices[1]),false);
  assert.equal(inactiveSADP({...devices[0],activated:undefined}),false);
  assert.equal(sadpMAC({...devices[0],mac:"01:00:5e:00:00:01"}),"");
});
