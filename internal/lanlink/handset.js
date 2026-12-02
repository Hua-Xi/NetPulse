"use strict";
const el = id => document.getElementById(id);
const names = {site: "现场.netpulse.json", playbook: "排障.netpulse-playbook.json", dxf: "平面图.dxf"};
let token = "";
const note = value => { el("message").textContent = value; };
async function exchange(path, method, body, pairing, extraHeaders, integrity) {
  const headers = pairing ? {"X-NetPulse-PIN": el("pin").value} : {"X-NetPulse-Link": token};
  Object.assign(headers, extraHeaders);
  const res = await fetch("/handset/api/" + path, {method, body, headers, integrity, cache:"no-store", redirect:"error", credentials:"omit"});
  if (!res.ok) throw new Error((await res.text()).trim() || "连接已失效");
  return res;
}
async function run(action) {
  const buttons = document.querySelectorAll("button");
  buttons.forEach(b => { b.disabled = true; });
  try { await action(); } catch (err) { note(err.message || "无法连接电脑"); }
  finally { buttons.forEach(b => { b.disabled = false; }); }
}
el("connect").onclick = () => run(async () => {
  if (!/^\d{6}$/.test(el("pin").value)) throw new Error("请输入六位数字");
  token = await (await exchange("pair", "POST", undefined, true)).text();
  const caps = await (await exchange("capabilities", "GET")).json();
  el("recovery").hidden = !caps.recovery;
  el("pin").value = ""; el("pair").hidden = true;
  el("docs").hidden = false; el("probes").hidden = !caps.probe;
  note("已配对。电脑关闭直连或配对到期后连接会结束。");
});
el("kind").onchange = () => {
  el("file").value = "";
  el("file").accept = el("kind").value === "dxf" ? ".dxf" : ".json";
};
el("pull").onclick = () => run(async () => {
  const kind = el("kind").value;
  const url = URL.createObjectURL(await (await exchange(kind, "GET")).blob());
  const a = document.createElement("a");
  a.href = url; a.download = names[kind]; document.body.append(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
  note("已提交到手机下载列表。");
});
el("push").onclick = () => run(async () => {
  const file = el("file").files[0];
  if (!file || file.size > 16 * 1024 * 1024) throw new Error("请选择 16 MiB 以内的文件");
  await exchange(el("kind").value, "PUT", file);
  note("电脑已收到文件。");
});
function line(parent, tag, text) {
  const item = document.createElement(tag);
  item.textContent = text;
  parent.append(item);
  return item;
}
function renderReport({report, observation}) {
  note(observation.evidence);
  el("result").textContent = JSON.stringify(report, null, 2);
  const panel = el("relations");
  panel.replaceChildren();
  const rows = [];
  for (const host of report.offers || []) {
    rows.push(["DHCP 服务", host.server, [host.gateway && "通告网关 " + host.gateway, host.address && "提供地址 " + host.address].filter(Boolean).join(" · ")]);
  }
  for (const bridge of report.bridges || []) {
    rows.push(["STP 网桥", bridge.mac, [bridge.root && "通告根桥 " + bridge.root, bridge.event].filter(Boolean).join(" · ")]);
  }
  for (const source of report.top || []) rows.push(["可见源 MAC", source.mac, `${source.frames} 帧 ${source.vendor || ""}`]);
  if (!rows.length) { panel.textContent = "本次未观测到设备关系。"; return; }
  const table = document.createElement("table");
  const head = table.createTHead().insertRow();
  for (const name of ["来源", "设备", "观测到的关系"]) line(head, "th", name);
  const body = table.createTBody();
  for (const row of rows) {
    const tr = body.insertRow();
    for (const cell of row) line(tr, "td", cell || "—");
  }
  panel.append(table);
}
let tree, treeTag;
async function probe(action, node) {
  note("正在观测电脑所选网卡……");
  const payload = {action, seconds: Math.max(1, Math.min(10, node?.params?.timeoutSec || 4)), node: node?.id};
  const response = await exchange("probe", "POST", JSON.stringify(payload), false, node ? {"If-Match": treeTag} : {});
  const result = await response.json();
  renderReport(result);
  return result.observation;
}
document.querySelectorAll("[data-probe]").forEach(button => {
  button.onclick = () => run(() => probe(button.dataset.probe));
});
function openCard(id) {
  const card = tree.nodes.find(n => n.id === id);
  if (!card) throw new Error("排障树中找不到下一张检查卡");
  const panel = el("current-card");
  panel.replaceChildren();
  line(panel, "h3", card.title);
  if (card.instructions) line(panel, "p", card.instructions);
  if (card.type === "ending") {
    for (const step of card.steps || []) line(panel, "p", step);
  } else if (card.type === "choice") {
    for (const choice of card.choices) line(panel, "button", choice.label).onclick = () => openCard(choice.next);
  } else if (["radar", "dhcp_rogue"].includes(card.action)) {
    line(panel, "button", "用电脑网卡执行本步").onclick = () => run(async () => {
      const observed = await probe(card.action, card);
      line(el("tree-history"), "li", `${card.title} · ${observed.evidence}`);
      openCard(observed.next);
    });
  } else {
    line(panel, "p", "请在 NetPulse 排障树中继续此检查。此扫码页可直接委托 DHCP 与二层雷达。");
  }
}
el("start-tree").onclick = () => run(async () => {
  const res = await exchange("playbook", "GET");
  tree = await res.json();
  treeTag = res.headers.get("ETag");
  el("tree-name").textContent = tree.name;
  el("tree-history").replaceChildren();
  openCard(tree.start);
});
const pin = location.hash.slice(1);
if (/^\d{6}$/.test(pin)) {
  el("pin").value = pin;
  history.replaceState(null, "", location.pathname);
  el("connect").click();
}

el("recovery-list").onclick = () => run(async () => {
  const list = el("recovery-documents");
  list.replaceChildren();
  const {documents} = await (await exchange("recovery", "GET")).json();
  for (const f of documents) {
    if (f.kind !== "xml" && f.kind !== "qr") continue;
    if (!/^[0-9a-f]{64}$/.test(f.sha256) || !/^"[0-9a-f]{64}"$/.test(f.etag)) {
      throw Error("材料身份不完整，请刷新电脑端共享。");
    }
    const brands={hikvision:"海康威视",dahua:"大华",tplink:"普联",vigi:"TP-LINK VIGI",mercury:"水星",uniview:"宇视",xiongmai:"雄迈"};
    const sources={"operator-selected":"操作员选取文件","device-response":"设备接口返回","vendor-export":"厂商工具导出"};
    line(list,"p",(f.vendorLabel || brands[f.vendor] || "未标识厂商")+" · "+(sources[f.source] || "未标识来源"));
    line(list,"p","关联设备 IP "+(f.ip || "未提供")+"，序列号 "+(f.serial || "未提供")+"。请核对机身与申请的设备。");
    const button = document.createElement("button");
    button.textContent = f.kind === "xml" ? "保存原厂 XML" : "保存找回二维码";
    button.onclick = () => run(async () => {
      if (!("integrity" in Request.prototype)) throw Error("当前浏览器不能校验文件摘要，请使用工程宝客户端。");
      const expected = btoa(f.sha256.match(/../g).map(v=>String.fromCharCode(parseInt(v,16))).join(""));
      const res = await exchange("recovery/" + f.kind, "GET", undefined, false, {"If-Match":f.etag}, "sha256-"+expected);
      if(res.headers.get("ETag")!==f.etag || res.headers.get("Content-Type")!==f.mediaType) throw Error("材料身份已变化，请刷新清单。");
      const blob = await res.blob();
      if(blob.size!==f.size) throw Error("材料大小已变化，请刷新清单。");
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = f.name;
      document.body.append(a); a.click(); a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1500);
      note("已提交到手机下载列表。");
    });
    list.append(button);
  }
  if (!list.childElementCount) list.textContent = "电脑尚未向本机共享找回材料。";
});
