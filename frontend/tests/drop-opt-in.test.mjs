import assert from "node:assert/strict";
import {createServer} from "vite";
import {chromium} from "playwright-core";

const fixture=`
  import React from "react";
  import {createRoot} from "react-dom/client";
  import DropPanel from "/src/DropPanel.tsx";
  window.starts=0;window.stops=0;
  let active=false;
  createRoot(document.querySelector("#root")).render(React.createElement(DropPanel,{
    api:{
      status:async()=>({active,items:[{id:"text-test",direction:"in",kind:"text",status:"done",text:"旧收件记录",name:"文字",peer:"测试",size:9,bytes:9,rate:0}],addresses:[],peers:[],self:{pinHint:"1234"}}),
      start:async()=>{window.starts++;active=true},
      stop:async()=>{window.stops++;active=false}
    }
  }));
`;

const server=await createServer({
  server:{host:"127.0.0.1",port:0},logLevel:"error",
  plugins:[{
    name:"desktop-drop-fixture",
    configureServer(s){s.middlewares.use("/drop-fixture",(_req,res)=>{
      res.setHeader("Content-Type","text/html; charset=utf-8");
      res.end('<!doctype html><html><body><div id="root"></div><script type="module" src="/entry-drop.jsx"></script></body></html>');
    })},
    resolveId(id){if(id==="/entry-drop.jsx")return id},
    load(id){if(id==="/entry-drop.jsx")return fixture}
  }]
});
let browser;
try {
  await server.listen();
  const executablePath=process.env.NETPULSE_TEST_BROWSER||process.env.CHROME_BIN;
  browser=await chromium.launch(executablePath
    ? {executablePath,headless:true,args:["--no-sandbox"]}
    : {channel:"msedge",headless:true});
  const page=await browser.newPage();
  await page.goto(server.resolvedUrls.local[0]+"drop-fixture");
  await page.getByText("旧收件记录").waitFor();
  assert.equal(await page.evaluate(()=>window.starts),0);
  await page.getByRole("button",{name:"开启快传监听（发现附近设备并接收文件）"}).click();
  await page.getByRole("button",{name:"关闭快传监听"}).click();
  await page.getByRole("button",{name:"开启快传监听（发现附近设备并接收文件）"}).waitFor();
  assert.deepEqual(await page.evaluate(()=>[window.starts,window.stops]),[1,1]);
  console.log("PASS 快传仅在点击按钮后开启，停止后仍可查看历史收件");
} finally {
  await browser?.close();
  await server.close();
}
