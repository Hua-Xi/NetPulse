export type Params = {target?:string;port?:number;url?:string;dns?:string;match?:string;expectStatus?:number;size?:number;timeoutSec?:number;note?:string};
export const actionNames: Record<string,string> = {
  health:"分层体检",dhcp_rogue:"检查是不是有两个路由器抢着发 IP",cloud_check:"摄像头云平台",dns_race:"DNS 对照",discover:"协议发现",
  scan:"网段扫活",radar:"流量雷达",snmp:"SNMP",port_check:"TCP 端口",ssl_check:"TLS 证书",ping_check:"ICMP 连通",
  http_check:"网页检查",arp_guard:"网关 ARP",ghost_sample:"同步丢包采样",mtr:"逐跳追踪",snmp_ddm:"光模块 DDM",
  mactrace:"MAC 溯源",cctv_check:"RTSP 检查",nvr_check:"录像机检查",printer_check:"网络打印机",office_check:"办公网络检查",wifi_check:"无线连接"
};
export const labels: Record<keyof Params,string> = {
  target:"目标 IP 或域名",port:"TCP 端口",url:"检查网址",dns:"指定 DNS 或 HTTPS DoH",match:"正文匹配表达式",
  expectStatus:"预期 HTTP 状态码",size:"ICMP 包长（字节）",timeoutSec:"最长等待（秒）",note:"证据备注"
};
export const numeric = ["port","expectStatus","size","timeoutSec"];
const parameters: Record<string,(keyof Params)[]> = {
  health:["target"], dns_race:["target","dns"], scan:["target"], snmp:["target"], port_check:["target","port"], ssl_check:["target"],
  ping_check:["target","size"], http_check:["target","url","expectStatus","match"], ghost_sample:["target"], mtr:["target"],
  snmp_ddm:["target"],mactrace:["target"],cctv_check:["target","url"],nvr_check:["target"],printer_check:["target"],office_check:["target"]
};
export const paramKeys=(action:string)=>(parameters[action]||[]).concat("timeoutSec","note");
export const needsTarget=(action:string)=> !["cloud_check","discover","dns_race","dhcp_rogue","radar","arp_guard","wifi_check"].includes(action);
export const rootActions=["dhcp_rogue","radar","mtr"];
export const snmpActions=["snmp","snmp_ddm"];
export function escapeKeyword(text:string) {return text.replace(/[.*+?^${}()|[\]\\]/g,"\\$&");}
export function readKeyword(text:string) {return text.replace(/\\([.*+?^${}()|[\]\\])/g,"$1");}
