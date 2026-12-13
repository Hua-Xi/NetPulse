import type { Mode } from "./types";
export type Group = "home" | "ai" | "probes" | "assets" | "maps" | "toolbox";
export const groups: {
  id: Group;
  title: string;
  sub: string;
  icon: string;
  entry: Mode;
}[] = [
  { id: "home", title: "首页总览", sub: "工作台", icon: "home", entry: "home" },
  {
    id: "ai",
    title: "AI 指挥台",
    sub: "对话与排障",
    icon: "spark",
    entry: "ai",
  },
  {
    id: "probes",
    title: "探测与监控",
    sub: "Ping / MTR",
    icon: "pulse",
    entry: "ping",
  },
  {
    id: "assets",
    title: "扫描与资产",
    sub: "设备发现 / Nmap",
    icon: "scan",
    entry: "scanner",
  },
  {
    id: "maps",
    title: "拓扑与基线",
    sub: "链路与变化",
    icon: "network",
    entry: "topology",
  },
  {
    id: "toolbox",
    title: "运维工具箱",
    sub: "现场工具",
    icon: "tools",
    entry: "toolbox",
  },
];
type Route = { menuTitle?:string; title: string; sub: string; icon: string; group: Group };
export const routes: Record<Mode, Route> = {
  printer: {title:"打印机与共享急救", sub:"先选打印机怎么接，再查队列和报错", icon:"printer", group:"home"},
  office: {title:"办公网排障", sub:"查共享权限、网页转圈、锁屏掉线和网络小黄叹号", icon:"network", group:"home"},
  fiber: {title:"光纤与线缆体检",sub:"光功率、OTDR 曲线与铜缆测距",icon:"route",group:"toolbox"},
  lanlink: {
    title: "跨端直传",
    menuTitle: "跨端直传（局域网快传）",
    sub: "和手机/工程宝互传文字、图片、文件及同步现场包",
    icon: "network",
    group: "toolbox",
  },
  remote: {
    title: "手机扫码遥控",
    sub: "在机柜旁查看电脑上的检测结果",
    icon: "monitor",
    group: "toolbox",
  },
  morse: {
    title: "端口闪灯寻线",
    sub: "跟着长短信号找网线",
    icon: "pulse",
    group: "toolbox",
  },
  selfcheck: {
    title: "远端自检报告",
    sub: "导出脚本、查看对方发回的报告",
    icon: "folder",
    group: "toolbox",
  },
  branchTree: {title: "分支排障树", sub: "按现场结果选择下一步，也可以新建或编辑流程", icon: "network", group: "toolbox"},
  recovery: {title: "忘记密码", sub: "选择摄像头或录像机，按品牌找回管理员密码", icon: "shield", group: "toolbox"},
  playbook: {
    title: "排障剧本",
    sub: "按顺序检查并生成验收简报",
    icon: "history",
    group: "toolbox",
  },
  capture: {
    title: "小白抓包",
    sub: "协议翻译与 PCAPNG 导出",
    icon: "radar",
    group: "toolbox",
  },
  switchcli: {
    title: "交换机终端",
    sub: "连交换机、看型号、查离线手册",
    icon: "terminal",
    group: "toolbox",
  },
  fieldserv: {
    title: "临时现场服务",
    sub: "给交换机/摄像头收日志与刷固件专用（Syslog · TFTP · 临时网页下载）",
    icon: "folder",
    group: "toolbox",
  },
  blackbox: {
    title: "故障黑匣子",
    sub: "连续巡检与故障时间轴",
    icon: "history",
    group: "toolbox",
  },
  wifi: { title: "Wi-Fi 信道雷达", sub: "信道占用与走动漫游记录", icon: "radar", group: "toolbox" },
  about: {
    title: "设置与关于",
    sub: "托盘常驻 · 免费开源许可",
    icon: "shield",
    group: "toolbox",
  },
  perf: {
    title: "测速与质量",
    sub: "外网测速与局域网对打",
    icon: "route",
    group: "probes",
  },
  traffic: {
    title: "流量 Top N",
    sub: "网卡、进程与本口可见主机",
    icon: "radar",
    group: "toolbox",
  },
  cctv: {
    title: "摄像头 RTSP 体检",
    sub: "帧率、丢包、批量配置与多宫格看图",
    icon: "radar",
    group: "toolbox",
  },
  radar: {
    title: "二层网络雷达",
    sub: "环路、视频洪泛、STP 与 DHCP",
    icon: "radar",
    group: "toolbox",
  },
  snmp: {
    title: "交换机端口体检",
    sub: "SNMP、光功率与 CPU",
    icon: "grid",
    group: "toolbox",
  },
  cable: {
    title: "声光寻线",
    sub: "断线报警与端口标记",
    icon: "pulse",
    group: "toolbox",
  },
  ipam: {
    title: "IPAM 地址矩阵",
    sub: "现场 /24 地址使用情况",
    icon: "grid",
    group: "assets",
  },
  blame: {
    title: "网络与业务分锅诊断",
    sub: "网关、DNS、路径与业务响应",
    icon: "route",
    group: "toolbox",
  },
  home: {
    title: "首页总览",
    sub: "选眼前遇到的问题，一步步查，确认后再修",
    icon: "home",
    group: "home",
  },
  ai: {
    title: "AI 指挥台",
    sub: "诊断会话、实测证据与排障建议",
    icon: "spark",
    group: "ai",
  },
  ping: {
    title: "单目标深度 Ping",
    sub: "测延迟、抖动与丢包",
    icon: "pulse",
    group: "probes",
  },
  monitor: {
    title: "多目标同屏监控",
    sub: "时间轴对齐与异常告警",
    icon: "monitor",
    group: "probes",
  },
  sweep: {
    title: "网段批量 Ping",
    sub: "IP Sweep",
    icon: "scan",
    group: "probes",
  },
  mtu: {
    title: "最大包长检测",
    sub: "Path MTU",
    icon: "bolt",
    group: "probes",
  },
  size: {
    title: "不同包长梯度测试",
    sub: "Size Sweep",
    icon: "bars",
    group: "probes",
  },
  mtr: { title: "逐跳路由追踪", sub: "MTR", icon: "route", group: "probes" },
  scanner: {
    title: "设备与端口扫描",
    sub: "内置引擎 · 兼容 Nmap",
    icon: "scan",
    group: "assets",
  },
  discovery: {
    title: "工程宝发现",
    sub: "本地链路设备发现",
    icon: "radar",
    group: "assets",
  },
  matrix: {
    title: "多轮出席矩阵",
    sub: "扫描快照对比",
    icon: "grid",
    group: "assets",
  },
  inventory: {
    title: "资产台账",
    sub: "资产归档与定时巡检",
    icon: "folder",
    group: "assets",
  },
  topology: {
    title: "现场网络拓扑",
    sub: "链路证据与照片标点",
    icon: "network",
    group: "maps",
  },
  handover: {title:"现场交付",sub:"进离场基线、整改复测、资产标签与工程交付包",icon:"folder",group:"maps"},
  baseline: {
    title: "健康基线对比",
    sub: "对比网关、路由与资产变化",
    icon: "bars",
    group: "maps",
  },
  toolbox: {
    title: "运维工具箱",
    sub: "按现场任务选择工具",
    icon: "tools",
    group: "toolbox",
  },
  netcard: {
    title: "工程宝网卡管家",
    sub: "IP、链路协商与路由 Metric",
    icon: "network",
    group: "toolbox",
  },
  ports: {
    title: "监听端口查进程",
    sub: "TCP / UDP / PID",
    icon: "terminal",
    group: "toolbox",
  },
  hosts: {
    title: "Hosts 速查",
    sub: "本机域名映射",
    icon: "folder",
    group: "toolbox",
  },
  cidr: {
    title: "CIDR 计算",
    sub: "子网拆分与地址范围",
    icon: "grid",
    group: "toolbox",
  },
  mac: {
    title: "MAC 互转",
    sub: "四种地址格式",
    icon: "swap",
    group: "toolbox",
  },
  wol: {
    title: "WOL 唤醒",
    sub: "向选定设备发送 Magic Packet",
    icon: "bolt",
    group: "toolbox",
  },
  environment: {
    title: "环境体检",
    sub: "网卡、权限与可选组件",
    icon: "shield",
    group: "toolbox",
  },
  history: {
    title: "探测历史",
    sub: "回看本机会话与报告",
    icon: "history",
    group: "toolbox",
  },
};
export const toolGroups: { title: string; items: Mode[] }[] = [
  {
    title: "本机与网卡",
    items: ["netcard", "ports", "hosts", "traffic", "fieldserv", "remote", "lanlink"],
  },
  {
    title: "排障与现场辅助",
    items: ["recovery", "branchTree", "switchcli", "snmp", "cable", "wol", "radar", "morse"],
  },
  {
    title: "计算与测量",
    items: ["cidr", "mac", "blame", "cctv", "fiber"],
  },
  {
    title: "记录与体检",
    items: [
      "capture",
      "environment",
      "history",
      "blackbox",
      "wifi",
      "playbook",
    ],
  },
];
export const searchRoutes = (q: string) =>
  (Object.keys(routes) as Mode[]).filter((k) =>
    ((routes[k].menuTitle || routes[k].title) + routes[k].sub + k)
      .toLowerCase()
      .includes(q.trim().toLowerCase()),
  );
export const evidencePage = (mode: Mode): Mode =>
  (
    ({ home: "environment", ai: "history", ports: "toolbox" }) as Partial<
      Record<Mode, Mode>
    >
  )[mode] || mode;

export type SearchDestination = {page:Mode; tab?:string; title:string};
const shortcuts: (SearchDestination & {aliases:string[]})[] = [
 {page:"home",tab:"watchdiag",title:"一键整网监控诊断",aliases:["整网诊断","录像机码流","电视墙卡顿"]},
 {page:"monitor",tab:"segments",title:"分段丢包诊断",aliases:["跨层丢包","定位瓶颈"]},
 {page:"monitor",tab:"ghost",title:"4 点同轴幽灵丢包取证",aliases:["幽灵","4点","四点","4 点"]},
 {page:"perf",tab:"lanbench",title:"内网对打测速",aliases:["局域网测速","iperf","双端带宽测速"]},
 {page:"perf",tab:"routeload",title:"路由负载模拟",aliases:["路由器负载","带载测速","办公场景"]},
 {page:"perf",tab:"broadband",title:"外网 HTTP 测速",aliases:["外网测速","宽带"]},
 {page:"perf",tab:"gateway-speed",title:"单机测速 + 网关带载",aliases:["单机测","网关带载","Bufferbloat"]},
 {page:"perf",tab:"sessionbench",title:"NAT / 宽带会话容量诊断",aliases:["nat","cgnat","会话容量","剩余会话","会话压测"]},
 {page:"handover",title:"现场交付",aliases:["xlsx","excel","验收单","整改","复测","交接","交付包","签收"]},
 {page:"recovery",title:"忘记密码",aliases:["忘记密码","摄像头忘记密码","找回密码","找回设备密码","密码找回","密码重置","重置密码","新机激活","重置二维码","海康二维码","海康xml","sadp"]},
 {page:"branchTree",title:"分支排障树",aliases:["排障树","排障流程图","排障树编辑器","剧本树"]},
 {page:"cctv",tab:"batch",title:"监控批量配置",aliases:["摄像头批量","批量配置"]},
 {page:"cctv",tab:"wall",title:"摄像头 · 多宫格看图",aliases:["监控","摄像头","多宫格","摄像头没画面","打不开监控画面","看图","监控黑屏"]},
 {page:"cctv",tab:"nvr",title:"录像机 · NVR 体检",aliases:["nvr","录像机"]},
 {page:"office",title:"办公网排障",aliases:["玄学"]},
 {page:"ipam",title:"IPAM 地址矩阵",aliases:["254"]},
];
export function commandHits(query:string):SearchDestination[]{
 const key=query.trim().toLowerCase();
 const hits=key?shortcuts.filter(s=>s.aliases.some(a=>a===key)||s.title.toLowerCase().includes(key)):[];
 return [...hits,...searchRoutes(query).filter(page=>!hits.some(h=>h.page===page&&!h.tab)).map(page=>({page,title:routes[page].menuTitle || routes[page].title}))];
}
