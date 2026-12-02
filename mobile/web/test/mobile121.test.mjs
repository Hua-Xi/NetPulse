import assert from "node:assert/strict";
import test from "node:test";
import {readQrFields} from "../src/qrFields.ts";
import {extractSwitchConfig} from "../src/aiSwitch.ts";
import {actionNames,escapeKeyword,readKeyword} from "../src/playbookCards.ts";

test("离线二维码解析保留 Wi-Fi 转义并识别设备字段",()=>{
  assert.deepEqual(readQrFields(String.raw`WIFI:T:WPA;S:Room\;2;P:a\:b\\c;;`),
    [["Wi-Fi 名称","Room;2"],["Wi-Fi 密码","a:b\\c"]]);
  assert.deepEqual(readQrFields("https://example.test/p?deviceSerial=SN123456789&verificationCode=A1B2C3"),
    [["设备序列号","SN123456789"],["设备验证码","A1B2C3"]]);
});

test("交换机配置只从唯一标记块取出逐行草案",()=>{
  const config="```switch-config\r\nconfigure terminal\r\nvlan 7\r\nend\r\n```";
  assert.equal(extractSwitchConfig(config),"configure terminal\nvlan 7\nend");
  assert.equal(extractSwitchConfig(config+"\n"+config),"");
  assert.equal(extractSwitchConfig("configure terminal\nvlan 7\nend"),"");
});

test("22 种排障积木可显示，关键词按字面匹配",()=>{
  assert.equal(Object.keys(actionNames).length,22);
  const keyword="警报 [A+B]?";
  const pattern=escapeKeyword(keyword);
  assert.equal(readKeyword(pattern),keyword);
  assert(new RegExp(pattern).test("设备返回 "+keyword));
  assert(!new RegExp(pattern).test("设备返回 警报 B"));
});
