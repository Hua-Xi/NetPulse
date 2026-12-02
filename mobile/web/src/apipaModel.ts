// SPDX-License-Identifier: GPL-3.0-only
import type { Adapter } from "./types";

export const apipaTreeName = "169.254 自动地址排查";
export type LocalOrigin = "unknown" | "manual" | "automatic";
export function linkLocalIPv4(ip = "") {
  const octets=ip.split(".");
  return octets.length===4 && octets[0]==="169" && octets[1]==="254" &&
    octets.every(v=>/^(0|[1-9]\d{0,2})$/.test(v) && Number(v)<=255);
}
export function interfaceScope(a?:Adapter, site="") {
  return JSON.stringify([site,a?.networkId||"",a?.index||0,a?.name||"",a?.ip||"",a?.prefix,a?.transport||""]);
}
export function localAddressStatus(a:Adapter | undefined, checked:LocalOrigin) {
  if(!a || !linkLocalIPv4(a.ip)) return "other";
  if(a.leaseIP===a.ip && a.dhcpServer) return "lease";
  if(checked==="manual") return "manual";
  if(checked==="automatic" && !a.dhcpServer) return "automatic";
  return "unknown";
}
export function dhcpObservation(result: {state?:string;detail?:string;offers?:{server:string}[];alerts?:string[]}) {
  if(result.state!=="complete") return {status:"yellow",evidence:"DHCP 检查未完成 · "+(result.detail||"状态未获取")};
  const offers=result.offers||[];
  if (!offers.length) {
    const note=result.detail || "";
    const detail=note.startsWith("等待时间内没有收到匹配的 Offer") ? note : "等待时间内没有收到匹配的 Offer。"+note;
    return {status:"yellow",evidence:["本次未收到 DHCP Offer",detail,...(result.alerts||[])].join(" / ")};
  }
  const head=(offers.length>1?"多 DHCP · ":"")+"发现 DHCP Offer："+offers.length;
  return {status:offers.length>1?"red":"green",evidence:[head,...offers.map(o=>o.server),...(result.alerts||[]),result.detail].filter(Boolean).join(" / ")};
}
