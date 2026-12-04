// SPDX-License-Identifier: GPL-3.0-only
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "vite";

const vite=await createServer({server:{middlewareMode:true,ws:false},optimizeDeps:{noDiscovery:true,include:[]},appType:"custom"});
try {
  const { DeviceIdentity, identitySummary }=await vite.ssrLoadModule("/src/DeviceIdentityView.tsx");
  const device={kind:"录像机",model:"DS-7608",mac:"02:03:04:05:06:07",vendor:"海康威视",serial:"ORIGINAL"};
  const markup=renderToStaticMarkup(createElement(DeviceIdentity,{device}));
  const copied=identitySummary("192.168.50.31",device);
  for(const field of ["类型","型号","MAC","序列号",...Object.values(device)]){
    assert(markup.includes(field),field);
    assert(copied.includes(field),field);
  }
  for(const field of ["未识别","未上报","未获取"]){
    assert(renderToStaticMarkup(createElement(DeviceIdentity,{device:{}})).includes(field));
  }
  if(process.env.NETPULSE_MOBILE_IDENTITY){
    const {deviceSummary}=await vite.ssrLoadModule("/src/scanObservation.ts");
    const row={...device,ip:"192.168.50.31",state:"online",method:"SADP"};
    const mobile=deviceSummary({at:"2026-12-04T00:00:00Z",adapter:"eth0",ip:"192.168.50.1",link:"test",devices:[row]},row,false);
    assert(mobile.includes("类型：录像机")&&mobile.includes("型号：DS-7608")&&mobile.includes("序列号：ORIGINAL"));
  }
  console.log("PASS 设备身份显示、占位提示和复制摘要");
}finally{await vite.close();}
