import assert from "node:assert/strict";
import {readFile} from "node:fs/promises";
import test from "node:test";
import {describeMaterial,materialMismatch,recoveryBrand,recoveryBrands,recoveryDocumentLabel} from "../src/recoveryBrands.ts";

test("按现场设备区分安防品牌，允许选择无厂商标识的 ONVIF 设备",()=>{
  for(const [method,vendor,name,want] of [
    ["ONVIF","MERcury","IPC","mercury"],["ONVIF","TP-LINK","VIGI C500","vigi"],["TDP","TP-LINK","TL-IPC","tplink"],["TDP","TP-LINK","C100",""],["TDP","TP-LINK","Tapo C100","tapo"],
    ["DHIP","","","dahua"],["SADP","","","hikvision"],["ONVIF","宇视","","uniview"],["DVRIP","","","xiongmai"],["ONVIF","","test",""],
  ]) assert.equal(recoveryBrand({method,vendor,name}),want);
  assert.match(recoveryDocumentLabel("dahua","Result.xml"),/回件/);
  assert.match(recoveryDocumentLabel("dahua","ExportFile.xml"),/申请/);
  assert.equal(recoveryDocumentLabel("hikvision","Result.xml"),"XML 文件");
});

test("Android 官方支持白名单与离线生成的入口二维码一致",async()=>{
 const native=await readFile(new URL("../../android/app/src/main/java/org/netpulse/mobile/MainActivity.kt",import.meta.url),"utf8");
 for(const [key,guide] of Object.entries(recoveryBrands)){
   assert.equal(new URL(guide.url).protocol,"https:");
   assert(native.includes('"'+key+'" -> "'+guide.url+'"'));
 }
});

test("取件前提示已知品牌、所选设备不匹配与不明来源",()=>{
 const m={vendor:"dahua",ip:"192.168.1.20",serial:"ABC",source:"operator-selected"};
 assert.match(describeMaterial(m),/人工关联/);
 assert.match(materialMismatch(m,"hikvision"),/品牌/);
 assert.match(materialMismatch(m,"dahua",{ip:m.ip,serial:"OTHER"}),/序列号/);
 assert.match(materialMismatch(m,"dahua",{ip:"192.168.1.1",serial:"ABC"}),/IP/);
 assert.equal(materialMismatch(m,"dahua",{ip:m.ip,serial:m.serial}),"");
 assert.match(describeMaterial({vendor:"",source:""}),/品牌未确认.*IP 未提供.*序列号 未提供.*来源未确认/);
});
