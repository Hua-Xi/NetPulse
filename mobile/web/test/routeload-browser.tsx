// SPDX-License-Identifier: GPL-3.0-only
import { useState } from "react";
import { createRoot } from "react-dom/client";
import { AI_HANDOFF_EVENT, type HandoffDraft } from "../src/aiHandoff";
import type { RouteLoadAPI, RouteLoadConfig, RouteLoadStatus } from "../src/RouteLoadPanel";
import { SpeedTabs } from "../src/SpeedTabs";

const host = document.getElementById("root")!;
const root = createRoot(host);
const calls: string[] = [];
const runs: RouteLoadConfig[] = [];
const status: RouteLoadStatus = {addresses: ["192.168.2.1", "192.168.2.2"], client: {running: false}};
let copied = "";
let handoff: HandoffDraft | undefined;
window.addEventListener(AI_HANDOFF_EVENT, e => { handoff = (e as CustomEvent<HandoffDraft>).detail; });

const api: RouteLoadAPI = {
  status: async () => ({...status}),
  start: async config => {
    calls.push("start");
    runs.push(config);
    status.client = config.method === "paired" ?
      {running: true, result: {method: "paired", current: 5, warnings: ["当前接口通过 Wi-Fi 接入。"]}} :
      {running: true, result: {method: "single"}};
  },
  stop: async () => {
    calls.push("stop");
    status.client = status.client.result?.method === "paired" ?
      {running: false, result: {method: "paired", limitMbps: runs[runs.length - 1].limitMbps, scenario: "office", mode: "extreme", stable: 5, atLeast: true,
        reason: "盯防 192.168.2.55，校验码 0102", rows: [{devices: 5, rttMs: 18, lossPct: 0, feel: "流畅"}]}} :
      {running: false, result: {method: "single", limitMbps: runs[runs.length - 1].limitMbps, downloadedBytes: 1024, downloadMbps: 4, gatewayAvailable: true, gatewayP90Ms: 10, gatewayBaselineMs: 9}};
  },
  receive: async source => {
    calls.push("receive");
    status.listener = {address: source + ":37932", pin: "0102", busy: false, ports: [37932, 37933, 37934, 37935]};
  },
  stopReceiver: async () => {calls.push("stop-receiver");delete status.listener;},
  copy: async value => {copied = value;},
  saveBaseline: async value => {status.baseline = value;},
};

(window as any).NetPulseNative = {
  getConnection: () => JSON.stringify({port: Number(location.port), token: "fixture"}),
  copyText: (text: string) => api.copy(text),
};
window.XMLHttpRequest = class {
  url = "";
  status = 200;
  responseText = "";
  onload?: () => void;
  open(_method: string, url: string) { this.url = url; }
  setRequestHeader() {}
  async send(body: string | null) {
    const input = body ? JSON.parse(body) : {};
    let response: unknown = true;
    switch (this.url) {
      case "/api/interfaces": response = {interfaces: []}; break;
      case "/api/measure/status": response = {speed: {running:false}, lan: {running:false}}; break;
      case "/api/routeload/status": response = await api.status(); break;
      case "/api/routeload/start": await api.start(input); break;
      case "/api/routeload/stop": await api.stop(); break;
      case "/api/routeload/receive-start": await api.receive(input.ip); break;
      case "/api/routeload/receive-stop": await api.stopReceiver(); break;
      case "/api/routeload/save-baseline": await api.saveBaseline!(status.client.result!); break;
      default: throw new Error("意外请求 " + this.url);
    }
    this.responseText = JSON.stringify(response);
    this.onload?.();
  }
} as any;

function Fixture() {
  const [tab, change] = useState(2);
  return <SpeedTabs tab={tab} change={change} masked preferred="192.168.2.2"/>;
}

const button = (text: string) => Array.from(host.querySelectorAll("button")).find(item => item.textContent?.trim() === text);
const input = (caption: RegExp) => Array.from(host.querySelectorAll("label")).find(label => caption.test(label.textContent || ""))?.querySelector("input");
function check(condition: unknown, message: string): asserts condition {
  if (!condition) throw new Error(message);
}
async function until(condition: () => unknown) {
  for (let i = 0; i < 100; i++) {
    if (condition()) return;
    await new Promise(resolve => setTimeout(resolve, 20));
  }
  throw new Error("界面尚未就绪 " + host.textContent);
}
function fill(field: HTMLInputElement, value: string) {
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(field, value);
  field.dispatchEvent(new Event("input", {bubbles: true}));
}
async function click(text: string) {
  await until(() => button(text) && !button(text)?.disabled);
  button(text)!.click();
}

async function verify() {
  root.render(<Fixture/>);
  await until(() => host.querySelectorAll("option").length >= 8);
  check(!button("双端测（推荐）") && !button("单机测") && !button("单机测速 + 网关带载"), "路由负载保留了旧切换");
  check(host.querySelector("summary")?.textContent === "作为接收端开启", "未找到配对接收端入口");
  check(calls.length === 0, "打开页面自动启动了流量或接收端");
  const mode = Array.from(host.querySelectorAll("select")).find(select => select.value === "low");
  check(mode, "力度没有默认选择低压");
  check(input(/^限速 Mbps/)?.value === "0", "双端默认限速错误");
  fill(input(/^限速 Mbps/)!, "20");
  mode.value = "extreme";
  mode.dispatchEvent(new Event("change", {bubbles: true}));
  fill(input(/^接收端 IP/)!, "１９２．１６８．３．９：３７９３２");
  fill(input(/^四位校验码/)!, "0102");
  await until(() => !!input(/^狂暴模式可能/));
  check(button("开始测试")?.disabled, "狂暴模式未勾选就能开始");
  input(/^狂暴模式可能/)!.click();
  await click("开始测试");
  await until(() => host.textContent?.includes("正在测试 5 台"));
  check(runs.length === 1 && runs[0].target === "192.168.3.9:37932" && runs[0].source === "192.168.2.2" &&
    runs[0].mode === "extreme" && runs[0].scenario === "office" && runs[0].limitMbps === 20 && runs[0].confirmed, "双端测试配置错误");
  await click("立即停止");
  await until(() => host.textContent?.includes("≥ 5 台"));
  check(host.textContent?.includes("本轮未测到路由器上限") && host.querySelectorAll("th").length === 4,
    "实测下限或阶梯表显示不符");
  await click("存为改前对比");
  await until(() => host.textContent?.includes("改前 ≥ 5 台"));
  await click("一键复制发群");
  await until(() => copied.includes("流畅"));
  check(copied.includes("已设限速 20 Mbps") && !copied.includes("192.168.2.55") && !copied.includes("0102"), "打码复制暴露地址或校验码");
  await click("交给 AI 分析");
  check(handoff?.masked.includes("≥ 5 台") && !handoff?.plain.includes("0102"), "AI 未返回脱敏摘要");

  await click("外网 HTTP 测速");
  await until(() => button("外网上下行测速")?.getAttribute("aria-pressed") === "true");
  check(!input(/^自有测速文件网址/), "外网测速未默认显示原有上下行页面");
  await click("单机测速 + 网关带载");
  await until(() => input(/^限速 Mbps/)?.value === "50");
  check(!input(/^接收端 IP/) && !host.textContent?.includes("≥ 5 台"), "单机入口显示了配对表单或结果");
  check(host.textContent?.includes("50 MB"), "单机入口缺少测速文件大小提示");
  fill(input(/^限速 Mbps/)!, "0");
  fill(input(/^自有测速文件网址/)!, "https://authorized.example/speed.bin");
  await until(() => !!input(/^我确认该测速地址/));
  check(button("开始测试")?.disabled, "单机测未确认自有地址");
  input(/^我确认该测速地址/)!.click();
  await click("开始测试");
  await until(() => host.textContent?.includes("正在限量下载"));
  await click("路由负载");
  await until(() => host.textContent?.includes("另一个测速入口有任务正在运行"));
  check(!button("立即停止"), "当前页面错误接管了另一个测速入口的任务");
  await click("外网 HTTP 测速");
  await click("单机测速 + 网关带载");
  await until(() => host.querySelector('[data-task-controls="routeload"]'));
  check(runs[1]?.method === "single" && runs[1].mode === "low" && runs[1].pin === "" && runs[1].limitMbps === 0, "单机沿用了双端压测参数");
  await click("立即停止");
  await until(() => host.textContent?.includes("网关 P90 延迟"));
  check(host.textContent?.includes("4.0 Mbps") && host.textContent?.includes("下载上限 500 Mbps") && !host.querySelector("table") && !host.textContent?.includes("≥ 5 台"),
    "单机测试显示了台数结果");
  await click("交给 AI 分析");
  check(handoff?.moduleName === "单机测速 + 网关带载" && handoff?.masked.includes("4.0 Mbps"), "单机结果未进入 AI 交接");
  status.client = {running:false, error:"测速地址无法建立连接", result:{method:"single", downloadedBytes:0, ended:new Date().toISOString()}};
  await until(() => host.textContent?.includes("测速地址无法建立连接"));
  check(!host.querySelector('[aria-label="单机测速结果"]'), "单机测失败后显示了空结果卡");
  fill(input(/^自有测速文件网址/)!, "https://authorized.example/speed.bin");
  const confirm=input(/^我确认该测速地址/)!;
  if(!confirm.checked) confirm.click();
  await click("开始测试");
  await until(() => host.textContent?.includes("建议等 15 秒"));
  check(!host.textContent?.includes("测速地址无法建立连接"), "旧错误遮住了冷却提示");
  check(runs.length===2,"首次冷却提示时意外发起了测试");
  await click("开始测试");
  await until(() => host.textContent?.includes("正在限量下载"));
  await click("立即停止");

  await click("路由负载");
  await until(() => !!input(/^接收端 IP/));
  check(!host.textContent?.includes("4.0 Mbps") && !input(/^自有测速文件网址/), "路由负载显示了单机结果");
  root.unmount();
}
verify().then(() => {document.body.dataset.result = "ROUTE_LOAD_PASS";},
  error => {document.body.dataset.result = String(error);});
