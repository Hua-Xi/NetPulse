// Exercise the editor through the same controls and HTTP boundary as the handset.
import { useState } from "react";
import { createRoot } from "react-dom/client";
import BranchTree from "../src/BranchTree";
import type { Tree } from "../src/BranchTree";
import "../src/tokens.css";
import "../src/layout.css";

// Chromium 44 has no Array.prototype.findIndex. Exercise the editor without it.
Object.defineProperty(Array.prototype, "findIndex", {value: undefined, configurable: true});

const original: Tree = {
  schema: "netpulse.playbook/2", name: "工地回路", start: "check",
  nodes: [
    { id: "check", type: "probe", title: "检查网关", action: "health", routes: [
      { status: "green", next: "observe" }, { status: "red", next: "end" }, { next: "end" },
    ] },
    { id: "observe", type: "choice", title: "观察链路", choices: [
      { label: "有信号", next: "end" }, { label: "无信号", next: "repair" },
    ] },
    { id: "end", type: "ending", title: "记录结果", steps: ["签字"] },
    { id: "repair", type: "ending", title: "安排维修", steps: ["检查跳线"] },
  ],
};
localStorage.setItem("netpulse.branch-trees", JSON.stringify([original]));
let savedResume="", checkCalls=0;
window.NetPulseNative = {
  exportResume: (raw:string)=>{savedResume=raw;},
  importResume: ()=>{setTimeout(()=>window.dispatchEvent(new CustomEvent("netpulse-resume-file",{detail:savedResume})),0);},
  getConnection: () => JSON.stringify({ port: location.port, token: "fixture" }),
} as typeof window.NetPulseNative;

let submitted: Tree | undefined;
let firstReadTimeout: (() => void) | undefined;
let treeReads = 0;
class TreeRequest {
  path = "";
  responseText = "";
  status = 200;
  onload = () => {};
  ontimeout = () => {};
  timeout = 0;
  open(_: string, path: string) { this.path = path; }
  setRequestHeader() {}
  send(body?: string) {
    let value: unknown;
    switch (this.path) {
      case "/api/trees":
        if(++treeReads === 1){
          assert(this.timeout === 5000, "本机读取剧本应在五秒内超时");
          firstReadTimeout = () => this.ontimeout();
          return;
        }
        value = [];
        break;
      case "/api/trees/import-files":
        value = { trees: [original, {...original,name:"ZIP 中的剧本"}], issues: ["bad.json：无效"] };
        break;
      case "/api/trees/digest": value = "a".repeat(64); break;
      case "/api/trees/follow": value={next:"observe",status:"green",evidence:"fixture reply"}; break;
      case "/api/trees/check": checkCalls++; value = { status: "green", evidence: "本步试跑成功" }; break;
      case "/api/trees/validate":
        submitted = JSON.parse(body!) as Tree;
        value = submitted;
        if (submitted.nodes.some(n => n.routes?.some(r => !r.next) || n.choices?.some(c => !c.next))) {
          this.status = 400;
          value = { error: "目标待选择" };
        }
        break;
      default: throw Error("意外请求 " + this.path);
    }
    this.responseText = JSON.stringify(value);
    Promise.resolve().then(() => this.onload());
  }
}
window.XMLHttpRequest = TreeRequest as unknown as typeof XMLHttpRequest;

const $ = <T extends Element>(selector: string) => document.querySelector<T>(selector);
const $$ = <T extends Element>(selector: string) => Array.from(document.querySelectorAll<T>(selector));
const cards = () => $$<HTMLButtonElement>(".tree-board button");
const graphCard = (title: string) => cards().find(b => b.textContent?.includes(title));
const button = (title: string) => $$<HTMLButtonElement>("button").find(b => b.textContent?.trim() === title);
const tick = () => new Promise(resolve => setTimeout(resolve, 15));
async function until(check: () => unknown, label: string) {
  for (let i = 0; i < 100; i++) { if (check()) return; await tick(); }
  throw Error("未出现：" + label);
}
function assert(condition: unknown, message: string): asserts condition {
  if (!condition) throw Error(message);
}
async function click(control: HTMLButtonElement | undefined, name: string) {
  assert(control && !control.disabled, "按钮不可用：" + name);
  control.click();
  await tick();
}
const clickButton = (title: string) => click(button(title), title);
const clickCard = (title: string) => click(graphCard(title), title);
function field(label: string) {
  const wrap = $$<HTMLLabelElement>("label").find(e =>
    e.querySelector("span")?.textContent === label);
  return wrap?.querySelector<HTMLInputElement | HTMLTextAreaElement>("input,textarea");
}
async function enter(label: string, value: string) {
  const control = field(label);
  assert(control, "未找到输入框：" + label);
  const proto = control instanceof HTMLInputElement ? HTMLInputElement.prototype : HTMLTextAreaElement.prototype;
  Object.getOwnPropertyDescriptor(proto, "value")!.set!.call(control, value);
  control.dispatchEvent(new Event("input", { bubbles: true }));
  await tick();
}
function destinations() {
  return $$<HTMLSelectElement>(".tree-destination select");
}
async function changeTarget(select: HTMLSelectElement, id: string) {
  assert(select && Array.from(select.options).some(o => o.value === id), "缺少目标 " + id);
  select.value = id;
  select.dispatchEvent(new Event("change", { bubbles: true }));
  await tick();
}
const editor = () => $(".tree-editor");
const selected = () => $(".tree-board button[aria-pressed=true]");
const orphan = (title: string) => graphCard(title)?.getAttribute("data-orphan") === "true";
const edgeCount = () => $$(".tree-board path[data-active]").length;

function Workspace() {
  const [editing, setEditing] = useState(false);
  return <div className={editing ? "playbook-workspace-editing" : undefined}>
    <main><div className="workspace-tools"><BranchTree siteId="branch-fixture" onEditingChange={setEditing}
      onAI={() => {}} onComputer={() => {}} /></div></main>
  </div>;
}

async function exercise() {
  createRoot(document.getElementById("root")!).render(<Workspace/>);
  await until(() => firstReadTimeout && document.body.textContent!.includes("正在从本机核心读取"), "读取中提示");
  firstReadTimeout!();
  await until(() => button("重新读取剧本"), "读取超时后的原页重试");
  assert(document.body.textContent!.includes("本机核心读取超时"), "超时提示应指向本机核心");
  await clickButton("重新读取剧本");
  await until(() => button("开始查这一步") && !button("开始查这一步")!.disabled, "运行视图");
  const manage = document.querySelector<HTMLDetailsElement>("details.tree-manage")!;
  assert(!manage.open && manage.contains(button("编辑")!), "管理操作默认收起");
  manage.querySelector("summary")!.click();
  assert(manage.open && manage.contains(button("编辑")!), "管理菜单可展开");

  await enter("现场证据", "运行中留下的记录");
  await clickButton("编辑");
  assert(editor() && $(".tree-editor h2")?.textContent === "编辑排障树", "缺少编辑页标题");
  for (const text of ["新建", "导出剧本", "分享剧本", "导入剧本", "开始查这一步"])
    assert(!button(text), "编辑页混入运行区按钮：" + text);
  for (const text of ["手工粘贴剧本 JSON", "已走路径", "观测状态", "现场证据"])
    assert(!document.body.textContent!.includes(text), "编辑页混入运行区内容：" + text);
  assert(!$<HTMLDetailsElement>(".tree-editor-meta")?.open, "编辑已有剧本应折叠元信息");
  assert(cards().length === 4 && graphCard("检查网关")?.textContent?.includes("起点"), "流程图缺少原有节点或起点");
  assert(cards().every(b => !b.disabled), "编辑态应允许选中任意节点");

  await clickCard("观察链路");
  assert(selected() === graphCard("观察链路") && field("节点标题")?.value === "观察链路", "点击流程图没有切换属性");
  assert($$(".tree-board path[data-active=true]").length === 2, "没有高亮选中节点的两条去向");
  await enter("节点标题", "观察端口");
  assert(graphCard("观察端口") && !graphCard("观察链路"), "修改标题没有同步");
  await changeTarget(destinations()[0], "check"); // check -> observe -> check
  assert(cards().length === 4 && $('path[data-from="observe"][data-to="check"]'), "编辑成环导致流程图或连线损坏");
  await changeTarget(destinations()[0], "end");

  await clickButton("+ 添加节点");
  const added = selected();
  assert(cards().length === 5 && added?.getAttribute("data-kind") === "probe", "新增检查未即时选中");
  const freshTitle = field("节点标题")!.value;
  assert(orphan(freshTitle) && added?.textContent?.includes("未连线"), "未连通的新增节点缺少标识");
  const linkedX = cards().filter(b => b !== added).map(b => parseFloat(b.style.left));
  assert(parseFloat((added as HTMLElement).style.left) > Math.max(...linkedX), "孤立节点没有布置在最右列");
  assert($$<HTMLSelectElement>(".tree-editor select").some(s => s.value === "health"), "新增节点没有默认 health 积木");
  await enter("目标 IP 或域名", "192.0.2.1");
  await clickButton("只试跑这一步");
  await until(() => editor()?.textContent?.includes("本步试跑成功"), "当前卡片试跑结果");
  await clickCard("观察端口");
  assert(!editor()?.textContent?.includes("本步试跑成功"), "试跑结果串到其他卡片");
  await clickCard(freshTitle);
  await clickButton("AI 会诊");
  assert(selected()?.getAttribute("data-kind") === "ai_handoff", "类型更换未反映在图上");
  await clickButton("删除当前节点");

  await clickCard("记录结果");
  await clickButton("删除当前节点");
  assert(!graphCard("记录结果") && cards().length === 3 && edgeCount() === 2, "删除节点后仍有悬空连线");
  await clickButton("保存剧本");
  await until(() => !!submitted, "校验请求");
  const root = submitted!.nodes.find(n => n.id === "check")!;
  const observation = submitted!.nodes.find(n => n.id === "observe")!;
  assert(submitted!.schema === "netpulse.playbook/2", "保存丢失协议版本");
  assert(root.routes?.length === 3 && root.routes[1].status === "red" && root.routes[1].next === "" && root.routes[2].next === "",
    "删除没有清空 probe 条件和兜底的悬空引用");
  assert(observation.choices?.[0].label === "有信号" && observation.choices[0].next === "", "删除没有清空 choice 的悬空引用");
  await clickCard("观察端口");
  const before = cards().length;
  await clickButton("+ 新建下游节点并连上");
  const downstream = field("节点标题")!.value;
  assert(cards().length === before + 1 && !orphan(downstream), "新建下游没有连到原分支");
  await clickCard("观察端口");
  assert(destinations()[0].value !== "" && destinations()[1].value === "repair", "新下游连接到错误选项");
  await clickButton("取消");
  assert(editor() && button("继续编辑") && button("放弃修改"), "已有修改时取消应询问是否放弃");
  await clickButton("继续编辑");
  assert(field("节点标题")?.value === "观察端口" && !button("放弃修改"), "继续编辑丢失了草稿");
  function back() {
    const event = new Event("netpulse-leave-playbook", {cancelable:true});
    assert(!window.dispatchEvent(event), "编辑器未接管系统返回");
    return tick();
  }
  await back();
  assert(button("放弃修改"), "系统返回绕过了未保存的修改");
  await back();
  assert(editor() && !button("放弃修改"), "确认窗口中返回应继续编辑");
  await back();
  await clickButton("放弃修改");
  assert(!editor() && field("现场证据")?.value === "运行中留下的记录", "取消编辑破坏运行区状态");
  assert(JSON.stringify(JSON.parse(localStorage.getItem("netpulse.branch-trees")!)[0]) === JSON.stringify(original),
    "取消编辑改写了原剧本");
  await clickButton("编辑");
  await clickCard("观察链路");
  await enter("节点标题", "临时标题");
  await enter("节点标题", "观察链路");
  await back();
  assert(!editor() && !button("放弃修改"), "仅选卡或撤回所有内容修改时不应询问");
  await clickButton("新建");
  assert($<HTMLDetailsElement>(".tree-editor-meta")?.open, "新建时应展开名称和起点");
  const map = $<HTMLElement>('.tree-map[data-mode="edit"]')!;
  const properties = $<HTMLElement>(".tree-properties")!;
  const mapBounds = map.getBoundingClientRect(), formBounds = properties.getBoundingClientRect();
  assert(mapBounds.height >= (window.innerHeight >= 560 ? 220 : 64) && formBounds.height >= 60,
    "名称与起点展开时流程图或属性区没有可操作空间：" + [mapBounds.height,formBounds.height]);
  assert(formBounds.top >= mapBounds.bottom && formBounds.bottom <= window.innerHeight + 1, "编辑区超出视口");
  properties.scrollTop = properties.scrollHeight;
  assert(properties.scrollTop > 0 && map.getBoundingClientRect().top === mapBounds.top && window.pageYOffset === 0,
    "滚动当前卡片会带走顶部流程图");
  properties.scrollTop = 0;
  await enter("剧本名称", "独立保存检查");
  await clickButton("添加匹配分支");
  await enter("结果包含", "异常[端口]");
  await changeTarget(destinations()[0], "result");
  assert($$(".tree-board path title").some(title => title.textContent?.includes("异常[端口]")), "流程图未同步匹配条件");
  await click($<HTMLButtonElement>(".tree-rule-head button")!, "删除匹配条件");
  assert(destinations().length === 1, "删除条件时丢失兜底或多留一条条件");
  await clickButton("+ 新建下游节点并连上");
  const inserted = selected()?.getAttribute("data-node-id");
  assert(inserted && $('path[data-from="check"][data-to="' + inserted + '"]'), "没有连接兜底去向");
  await changeTarget(destinations()[0], "result");
  await clickButton("保存剧本");
  await until(() => !editor() && button("开始查这一步"), "保存返回运行视图");
  const saved = JSON.parse(localStorage.getItem("netpulse.branch-trees")!) as Tree[];
  const playbook = saved.find(item => item.name === "独立保存检查");
  assert(playbook?.schema === "netpulse.playbook/2" && playbook.start === "check" && playbook.nodes.length === 3,
    "保存没有保留新建剧本的节点和起点");
  assert(playbook.nodes.find(n => n.id === inserted)?.routes?.[0].next === "result", "保存漏掉新分支");
  window.dispatchEvent(new CustomEvent("netpulse-playbook-files",{detail:"[]"}));
  await until(()=>document.body.textContent!.includes("已导入 1 个剧本"),"批量导入结果");
  assert(document.body.textContent!.includes("已有同名剧本") && document.body.textContent!.includes("bad.json"),"缺少逐项结果");
  const imported:Tree[]=JSON.parse(localStorage.getItem("netpulse.branch-trees")!);
  assert(imported.filter(t=>t.name===original.name).length===1 && imported.some(t=>t.name==="ZIP 中的剧本"),"批量导入未保存或覆盖同名剧本");

  // A receiver may currently be on a different page of this playbook.
  await enter("检查目标","192.0.2.1");
  await clickButton("开始查这一步");
  await until(()=>button("有信号"),"观察节点");
  await enter("下一步观察项","接班时检查链路灯");
  await clickButton("导出续查卡 JSON");
  await until(()=>savedResume,"已导出续查卡");
  const record=JSON.parse(savedResume);
  assert(record.current==="observe" && record.path.length===1 && record.path[0].at,"导出缺少停驻节点或测量时间");
  const checksBeforeImport=checkCalls;
  await clickButton("有信号");
  await clickButton("导入续查卡");
  await until(()=>button("恢复记录"),"导入确认");
  await clickButton("恢复记录");
  assert(button("有信号") && field("下一步观察项")?.value==="接班时检查链路灯","续查卡没有恢复节点或下一步观察项");
  assert(checkCalls===checksBeforeImport,"导入续查卡触发探针");
  await clickButton("导出续查卡 JSON");
  await until(()=>JSON.parse(savedResume).path[0].at===record.path[0].at,"原测量时间");

}

exercise().then(
  () => { document.body.dataset.result = "PLAYBOOK_PASS"; },
  error => { document.body.dataset.result = String(error.stack || error); }
);
