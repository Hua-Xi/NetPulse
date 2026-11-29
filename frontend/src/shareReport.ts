import { maskAddresses } from "./sharePrivacy";
import type { Session } from "./types";
export type ResultReport = {
  title: string;
  at: string;
  scope: string;
  status: "normal" | "attention" | "neutral";
  conclusion: string;
  evidence: string;
  next: string;
  columns: string[];
  rows: string[][];
  wave: (number | null)[];
};
export type AcceptanceFields = {
  project: string;
  tester: string;
  note: string;
};
export const noFields: AcceptanceFields = { project: "", tester: "", note: "" };
const val = (n?: number) =>
  Number.isFinite(n) ? String(Number(n!.toFixed(2))) : "—";
const ms = (n?: number) => val(n) + " ms";
function base(title: string, at: string, scope: string): ResultReport {
  return {
    title,
    at,
    scope,
    status: "neutral",
    conclusion: "尚无可分享的实测数据",
    evidence: "本页尚未产生样本。",
    next: "完成测量后可再次生成。",
    columns: [],
    rows: [],
    wave: [],
  };
}
const time = (s: string) =>
  Number.isFinite(Date.parse(s))
    ? new Date(s).toLocaleString("zh-CN", { hour12: false })
    : s;
export function probeReport(s: Session, title: string): ResultReport {
  const report = base(title, time(s.startedAt), s.target),
    stats = s.stats;
  switch (s.kind) {
    case "ping": {
      if (!stats?.sent) break;
      const bad =
        stats.lossPercent > 0 ||
        (stats.p95Ms !== undefined && stats.p95Ms > 100);
      Object.assign(report, {
        status: bad ? "attention" : "normal",
        conclusion:
          stats.received === 0
            ? "本次探测没有收到成功响应。"
            : stats.lossPercent > 0
              ? "目标有响应，但部分请求失败。"
              : bad
                ? "目标可达，部分请求耗时偏长。"
                : "目标可达，本次采样没有丢包。",
        evidence: `发送 ${stats.sent} 次，成功 ${stats.received} 次，丢包 ${val(stats.lossPercent)}%；平均 ${stats.received ? ms(stats.avgMs) : "—"}，P95 ${stats.received ? ms(stats.p95Ms) : "—"}。`,
        next: bad
          ? "在相同时段对比默认网关，定位延迟或丢包从哪一段开始。"
          : "可将本次数据与业务卡顿时段对比。",
        columns: ["序号", "协议 / 响应地址", "结果", "耗时"],
        rows: (s.samples || []).map((p) => [
          String(p.seq),
          [p.protocol, p.address || p.target].join(" · "),
          p.error ||
            p.cause ||
            { success: "成功", ok: "成功", timeout: "超时" }[p.status] ||
            p.status,
          p.status === "success" || p.status === "ok" ? ms(p.rttMs) : "—",
        ]),
        wave: (s.samples || []).map((p) =>
          p.status === "success" || p.status === "ok" ? p.rttMs : null,
        ),
      });
      break;
    }
    case "mtr": {
      const hops = s.hops || [];
      if (!hops.length) break;
      const reached = hops.some((h) => h.reached),
        terminal = hops.find((h) => h.reached);
      Object.assign(report, {
        status: reached && terminal?.lossPercent === 0 ? "normal" : "attention",
        conclusion: reached
          ? "目标已回包，已获得逐跳路由记录。"
          : "本轮尚未确认到达目标。",
        evidence: `记录 ${hops.length} 个跃点，目标丢包 ${terminal ? val(terminal.lossPercent) + "%" : "待测"}，路由变更 ${s.routeChanges?.length || 0} 次。`,
        next: "先看终点，再对照中间跃点；中间设备可能限制 ICMP 回包。",
        columns: ["跃点", "地址", "丢包", "平均 / P95"],
        rows: hops.map((h) => [
          String(h.ttl),
          h.address || "*",
          val(h.lossPercent) + "%",
          h.received ? ms(h.avgMs) + " / " + ms(h.p95Ms) : "—",
        ]),
      });
      break;
    }
    case "sweep": {
      const rows = s.sweepResults || [];
      if (!rows.length) break;
      const up = rows.filter((r) => r.online).length;
      Object.assign(report, {
        conclusion: "本次网段探测已收到 " + up + " 台设备的响应。",
        evidence:
          "已测 " +
          rows.length +
          " 个地址，未响应 " +
          (rows.length - up) +
          " 个。",
        next: "未响应地址可结合设备电源、ARP 及历史记录复核。",
        columns: ["地址", "厂商 / MAC", "状态", "延迟"],
        rows: rows.map((r) => [
          r.address,
          [r.vendor, r.mac].filter(Boolean).join(" · "),
          r.online ? "响应" : "未响应",
          r.online ? ms(r.rttMs) : "—",
        ]),
      });
      break;
    }
    case "size": {
      const rows = s.sizeResults || [];
      if (!rows.length) break;
      const bad = rows.filter((r) => r.stats.lossPercent > 0);
      Object.assign(report, {
        status: bad.length ? "attention" : "normal",
        conclusion: bad.length
          ? "观察到部分包长出现丢包。"
          : "已测包长均收到响应。",
        evidence: `共测 ${rows.length} 档包长，${bad.length} 档有丢包。`,
        next: "若只有大包异常，继续检查 MTU 与链路质量。",
        columns: ["包长", "成功 / 发送", "丢包", "平均延迟"],
        rows: rows.map((r) => [
          r.size + " B",
          r.stats.received + " / " + r.stats.sent,
          val(r.stats.lossPercent) + "%",
          r.stats.received ? ms(r.stats.avgMs) : "—",
        ]),
      });
      break;
    }
    case "mtu": {
      const v = s.mtuResult;
      if (!v) break;
      Object.assign(report, {
        status: v.verified ? "normal" : "attention",
        conclusion: v.verified
          ? "已验证链路可通过 " + v.mtu + " B 的不分片包。"
          : "本轮未验证最大不分片包长。",
        evidence:
          v.reason ||
          `已执行 ${v.trials?.length || 0} 次探测，载荷 ${v.payloadSize} B。`,
        next: v.ceilingReached
          ? "探测已达到设置上限，需要时可调高上限复测。"
          : "保留结果，与现场设备的 MTU 配置对照。",
        columns: ["测试包长", "结果", "往返耗时"],
        rows: (v.trials || []).map((t) => [
          t.mtu + " B",
          t.status,
          ms(t.rttMs),
        ]),
      });
      break;
    }
  }
  if (s.state === "running") report.scope += " · 测量中";
  if (s.state === "cancelled") report.scope += " · 已停止";
  if (s.state === "failed") {
    report.status = "attention";
    report.next = s.error || "查看失败原因并重新测量。";
  }
  if (s.truncated) report.scope += " · 明细为最近保留样本";
  return report;
}
export type ScanView = {
  time: string;
  source: string;
  hosts: {
    address: string;
    state: string;
    name?: string;
    mac?: string;
    vendor?: string;
    services?: { port: number; protocol: string; state: string }[];
    groups?: { count: number; protocol: string; state: string }[];
  }[];
};
export function scanReport(v: ScanView) {
  const out = base("设备与端口扫描", time(v.time), v.source || "当前扫描"),
    hosts = v.hosts || [];
  const rows: string[][] = [];
  let open = 0;
  for (const h of hosts) {
    const ports = h.services || [];
    open += ports.filter((p) => p.state === "open").length;
    const dev = [h.address, h.mac, h.vendor].filter(Boolean).join(" · ");
    if (!ports.length && !h.groups?.length) rows.push([dev, h.state, "—", "—"]);
    for (const p of ports)
      rows.push([dev, h.state, p.port + "/" + p.protocol, p.state]);
    for (const group of h.groups || []) {
      if (group.state === "open") open += group.count;
      rows.push([
        dev,
        h.state,
        group.count + " 个 " + group.protocol,
        group.state,
      ]);
    }
  }
  return {
    ...out,
    conclusion: `本次结果记录了 ${hosts.length} 台设备。`,
    evidence: `观测到 ${open} 个开放端口。`,
    next: "将设备和服务与信任台账比对，复核陌生设备或新增端口。",
    columns: ["设备", "主机状态", "端口", "观测结果"],
    rows,
  };
}
export type MonitorShareView = {
  workspace: {
    name: string;
    privacy: boolean;
    targets: { ip: string; name: string }[];
  };
  running: boolean;
  frames: {
    time: number;
    readings: {
      target: number;
      label: string;
      metrics: {
        received: number;
        sent: number;
        loss: number;
        median: number;
        jitter: number;
        p95: number;
      };
    }[];
  }[];
  events: { time: number; message: string }[];
};
export function monitorReport(v: MonitorShareView) {
  const f = v.frames?.at(-1);
  const report = base(
    "多目标同屏监控",
    f ? new Date(f.time * 1000).toLocaleString("zh-CN") : "",
    v.workspace?.name || "当前工作区",
  );
  if (!f) return report;
  const primary = (f.readings || []).filter((r) => r.label === "主探测"),
    bad = primary.filter((r) => r.metrics.loss > 0 || r.metrics.p95 > 100);
  return {
    ...report,
    status: (bad.length
      ? "attention"
      : primary.length
        ? "normal"
        : "neutral") as ResultReport["status"],
    conclusion: bad.length
      ? "最近一轮有 " + bad.length + " 个目标出现丢包或延迟偏高。"
      : primary.length
        ? "最近一轮主探测未见丢包或高延迟。"
        : "最近一轮暂无主探测样本。",
    evidence: `最近一轮获得 ${primary.length} 个主探测读数，窗口内有 ${v.events?.length || 0} 条事件。`,
    next: bad.length
      ? "按所属区域查看异常是否在同一时刻出现。"
      : "在故障发生时打标记，再对照前后两段数据。",
    columns: ["目标 / 探测", "成功 / 发送", "丢包", "中位数 / P95"],
    rows: (f.readings || []).map((r) => {
      const t = v.workspace.targets[r.target];
      return [
        (v.workspace.privacy
          ? "目标 " + (r.target + 1)
          : [t?.name, t?.ip].filter(Boolean).join(" · ")) +
          " / " +
          r.label,
        r.metrics.received + " / " + r.metrics.sent,
        val(r.metrics.loss) + "%",
        r.metrics.received
          ? ms(r.metrics.median) + " / " + ms(r.metrics.p95)
          : "—",
      ];
    }),
  };
}
export function brief(r: ResultReport, masked: boolean) {
  const line = (s: string) => s.replace(/[\r\n\u2028\u2029]+/g, " ").trim();
  const text = [
    (r.status === "normal" ? "🟢" : r.status === "attention" ? "🟠" : "🔵") +
      " " +
      r.title +
      " · " +
      line(r.scope),
    "结论：" + line(r.conclusion),
    "实测：" + line(r.evidence),
    "跟进：" + line(r.next),
    ...(r.at ? ["采样时间：" + line(r.at)] : []),
  ].join("\n");
  return masked ? maskAddresses(text) : text;
}
export function protectReport(r: ResultReport, masked: boolean): ResultReport {
  if (!masked) return r;
  return {
    ...r,
    title: maskAddresses(r.title),
    scope: maskAddresses(r.scope),
    conclusion: maskAddresses(r.conclusion),
    evidence: maskAddresses(r.evidence),
    next: maskAddresses(r.next),
    rows: r.rows.map((row) => row.map(maskAddresses)),
  };
}

export type DiscoveryShare = {
  at: string;
  index: number;
  rounds: number;
  devices: {
    ip: string;
    mac: string;
    model?: string;
    vendor?: string;
    hits?: number;
    protocols?: string[];
  }[];
};
export function discoveryReport(v: DiscoveryShare) {
  const report = base("工程宝发现", time(v.at), "网卡 " + v.index);
  const devices = v.devices || [];
  const partial = devices.filter((d) => (d.hits || 1) < v.rounds).length;
  return {
    ...report,
    status: (partial ? "attention" : "neutral") as ResultReport["status"],
    conclusion: "累计发现 " + devices.length + " 台设备。",
    evidence: v.rounds + " 轮采样中，" + partial + " 台设备只在部分轮次出现。",
    next: "偶发缺席的设备可继续补扫，并与历史快照核对。",
    columns: ["设备 IP / MAC", "厂商 / 型号", "协议", "命中轮次"],
    rows: devices.map((d) => [
      [d.ip, d.mac].filter(Boolean).join(" · "),
      [d.vendor, d.model].filter(Boolean).join(" · "),
      (d.protocols || []).join(" / "),
      (d.hits || 1) + " / " + v.rounds,
    ]),
  };
}
