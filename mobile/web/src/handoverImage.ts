// SPDX-License-Identifier: GPL-3.0-only
import type { Observation } from "./scanObservation";
import type { Report } from "./types";
import { deviceKey } from "./deviceIdentity";
import { issueBrief, stageLabel, type FieldIssue, type Finding } from "./followUp";

type Issue = { label: string; reason: string };
const knownReasons = ["未发现", "身份冲突", "额外发现", "媒体未确认"];
const rosterIssues = new WeakMap<Observation, Issue[]>();

export function rememberRosterIssues(observation: Observation, issues: Issue[] | undefined) {
  if (!issues) { rosterIssues.delete(observation); return; }
  if (observation.completed) {
    rosterIssues.set(observation, issues.filter(i => knownReasons.includes(i.reason)));
  }
}

export function canPreview(reports: Report[], scan: Observation | undefined, issues: FieldIssue[], note: string, masked: boolean) {
  return reports.length > 0 || !!scan?.completed || issues.length > 0 || (!masked && !!note.trim());
}

// O(n) over the scan. A non-responsive address is not necessarily a device.
export function scanFindings(scan?: Observation): Finding[] {
  if (!scan?.completed) return [];
  const first = new Map<string,string>(), conflicts = new Set<string>();
  for (const d of scan.devices) {
    const key=deviceKey(d);
    if (d.ipConflict || (first.has(d.ip) && first.get(d.ip)!==key)) conflicts.add(d.ip);
    first.set(d.ip,key);
  }
  const out:Finding[]=[];
  const seen = new Set<string>();
  const add=(ip:string,issue:string,action:string)=>{
    const key=JSON.stringify([ip,issue]);
    if (!seen.has(key)) {out.push({ip,issue,action});seen.add(key);}
  };
  for (const d of scan.devices) {
    if (conflicts.has(d.ip)) add(d.ip,"地址冲突","核对机身标签和 MAC，先分清设备再改地址");
    if (d.identityAmbiguous) add(d.ip,"身份待核对","核实序列号和接线，排除换机或重复上报");
    if (d.state==="flapping") add(d.ip,"疑似休眠或抖动","检查供电和接头，用相同网卡与范围复扫");
  }
  for (const i of rosterIssues.get(scan) || []) add(i.label,i.reason,"核对施工清单与实际点位，复测后更新对账");
  return out;
}
export type HandoverSection = { title: string; lines: string[] };
export function handoverSections(reports: Report[], scan: Observation | undefined,
  note: string, masked: boolean, items: FieldIssue[]=[]): HandoverSection[] {
  const checks = reports.slice(-12).map(r => r.at + "  " + r.title + " · " + r.publicText);
  if (reports.length>12) checks.unshift("当前网卡共留存 "+reports.length+" 条检查，本图列最近 12 条。");
  const anomalies: string[] = [];
  const follow: string[] = [];
  if (scan?.completed) {
    checks.push(new Date(scan.at).toLocaleString() + "  " + (scan.multicast ? "协议发现" : "网段扫描") +
      " · " + scan.devices.length + " 条观测");
    const conflictIPs = new Set(scanFindings(scan).filter(f=>f.issue==="地址冲突").map(f=>f.ip));
    scan.devices.forEach((d, i) => {
      const reasons = [];
      if (conflictIPs.has(d.ip)) reasons.push("地址冲突");
      if (d.identityAmbiguous) reasons.push("身份待核对");
      if (d.state === "flapping") reasons.push("疑似休眠或抖动");
      if (!reasons.length) return;
      const name = masked ? "设备 " + (i + 1) : [d.ip, d.name, d.mac, d.serial].filter(Boolean).join(" · ");
      anomalies.push(name + " · " + reasons.join("、"));
    });
    const rows = rosterIssues.get(scan);
    if (rows) rows.forEach((item, i) =>
      follow.push((masked ? "待处理项 " + (i + 1) : item.label) + " · " + item.reason));
    if (anomalies.length) follow.push("按机身标签和接线核对上述异常设备，并在同一网卡上复扫。");
    if (!follow.length) follow.push(rows ? "这份清单未列出待处理项。" : "本轮未提供施工清单对账结果。");
    if (!anomalies.length) anomalies.push("本轮未记录地址冲突、身份冲突或疑似抖动。");
  } else {
    anomalies.push("当前现场和网卡没有可用于交接的完整扫描。");
    follow.push("待完成现场扫描，再按清单核对设备。");
  }
  const sections = [
    { title: "检查记录", lines: checks.length ? checks : ["本次尚无检查记录。"] },
    { title: "异常设备", lines: anomalies },
    { title: "待跟进事项", lines: follow },
    { title: "现场说明", lines: [note.trim() ? (masked ? "工程师手写说明已隐藏。" : note.trim()) : "未填写。"] },
  ];
  if (items.length) {
    const lines=[issueBrief(items)];
    if (!masked) {
      for (const i of items.slice(0,12)) lines.push([i.place,i.issue,stageLabel(i.stage),i.owner,i.proof].filter(Boolean).join(" · ").slice(0,180));
      if (items.length>12 || items.some(i=>i.place.length+i.issue.length+i.owner.length+i.proof.length>150))
        lines.push("图片摘要最多列 12 条，每条最多 180 字。完整清单请见本机 Excel 台账。");
    } else lines.push("整改点位、人员和说明已隐藏。");
    sections.push({title:"整改与复测（人工记录）",lines});
  }
  return sections;
}

type Line = { text: string; style: "section" | "body" };
export function wrapHandover(text: string, width: number, measure: (s: string) => number) {
  const lines: string[] = [];
  for (const paragraph of text.split(/\r\n|[\n\r]/)) {
    let line = "";
    for (const ch of Array.from(paragraph)) {
      if (line && measure(line + ch) > width) { lines.push(line); line = ""; }
      line += ch;
    }
    lines.push(line);
  }
  return lines;
}

export function drawHandover(site: string, sections: HandoverSection[], masked: boolean) {
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d");
  if (!ctx) throw Error("当前工程宝无法绘制图片。");
  const colWidth = 672, margin = 28, lineHeight = 32, top = 124;
  const lines: Line[] = [];
  ctx.font = "22px sans-serif";
  for (const section of sections) {
    lines.push({text:section.title, style:"section"});
    for (const s of section.lines) {
      for (const line of wrapHandover(s, colWidth - 2 * margin, t => ctx.measureText(t).width)) {
        lines.push({text:line, style:"body"});
      }
    }
    lines.push({text:"",style:"body"});
  }
  // Old WebViews have finite canvas surfaces. Flow a long roster into additional columns.
  const perColumn = Math.floor((7900 - top - margin) / lineHeight);
  const cols = Math.max(1, Math.ceil(lines.length / perColumn));
  const rows = Math.ceil(lines.length / cols);
  if (cols > 3) throw Error("本次记录超过单张现场验收汇总图可读范围，请缩小本轮扫描范围。");
  canvas.width = cols * colWidth;
  canvas.height = top + rows * lineHeight + margin;
  ctx.fillStyle = "#fff"; ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.fillStyle = "#113b40"; ctx.fillRect(0, 0, canvas.width, 98);
  ctx.fillStyle = "#fff"; ctx.font = "bold 30px sans-serif";
  ctx.fillText("NetPulse 现场验收汇总图", margin, 41);
  ctx.font = "19px sans-serif";
  ctx.fillText((masked ? "现场已打码" : site) + "  ·  " + new Date().toLocaleString(), margin, 77, canvas.width - 2*margin);
  lines.forEach((line, i) => {
    const x = Math.floor(i / rows) * colWidth + margin;
    const y = top + (i % rows) * lineHeight;
    ctx.font = line.style === "section" ? "bold 24px sans-serif" : "22px sans-serif";
    ctx.fillStyle = line.style === "section" ? "#206563" : "#162b31";
    ctx.fillText(line.text, x, y + 12);
  });
  const url = canvas.toDataURL("image/png");
  canvas.width = 0; canvas.height = 0;
  if (!url.startsWith("data:image/png;base64,") || url.length > 16 * 1024 * 1024)
    throw Error("当前工程宝未能生成完整 PNG，请缩小本轮范围再试。");
  return url;
}
