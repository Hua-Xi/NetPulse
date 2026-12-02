// SPDX-License-Identifier: GPL-3.0-only
import type { Adapter } from "./types";
import { localAddressStatus, type LocalOrigin } from "./apipaModel";

type Props = {adapter?:Adapter; masked:boolean; origin:LocalOrigin; onTree:()=>void};
const ipLabel=(value:string|undefined,masked:boolean)=>value?(masked?"已打码":value):"未获取";

export function APIPAHome({adapter,masked,origin,onTree,onEvidence}: Props & {onEvidence:()=>void}) {
  const state=localAddressStatus(adapter,origin);
  if(state!=="automatic" && state!=="unknown")return null;
  return <section className="card" aria-label="169.254 地址提示"><h2>169.254 地址提示</h2>
    <p>{ipLabel(adapter?.name,masked)} · 当前地址为 {ipLabel(adapter?.ip,masked)}。
      {state==="automatic" ? "未收到路由器 DHCP 分配，系统自动生成了临时地址（现场已核对）。" : "这是链路本地地址。请查看接口证据，核对是否收到路由器的 DHCP 分配。地址来源待核对。"}</p>
    <div className="buttons"><button onClick={onTree}>进入 169.254 排障树</button>
      <button onClick={onEvidence}>查看当前网卡与接口证据</button></div>
  </section>;
}

export function InterfaceEvidence({adapter,masked,origin,onTree,onOrigin}:Props & {onOrigin:(v:LocalOrigin)=>void}) {
  const state=localAddressStatus(adapter,origin);
  return <details id="apipa-interface-evidence"><summary>当前网卡与接口证据</summary>
    <p>接口 {ipLabel(adapter?.name,masked)} · 编号 {adapter?.index || "未获取"} · 连接类型 {adapter?.transport || "未获取"}</p>
    <p>IP / 前缀 {ipLabel(adapter?.ip,masked)}{!masked&&adapter?"/"+adapter.prefix:""} · 网关 {ipLabel(adapter?.gateway,masked)}</p>
    <p>系统报告的 DHCP 服务器 {ipLabel(adapter?.dhcpServer,masked)} · 当前地址的 DHCP 租约 {ipLabel(adapter?.leaseIP,masked)}</p>
    {state!=="other" && <>
      <p>{state==="lease"?"Android 的活动 Wi-Fi 租约与当前地址相符。":
        state==="manual"?"现场已标明该地址为手工配置。":state==="automatic"?"现场已核对为系统自动生成的临时地址。":
        "Android 未提供此地址的配置来源，可到系统网络设置核对。"}</p>
      {state!=="lease" && <label>现场核对的地址来源 <select aria-label="现场核对的地址来源" value={origin} onChange={e=>onOrigin(e.target.value as LocalOrigin)}>
        <option value="unknown">尚未核对</option><option value="manual">本人设置或已核实为手工静态地址</option>
        {!adapter?.dhcpServer && <option value="automatic">已核实为系统自动生成的临时地址</option>}
      </select></label>}
      <div className="buttons"><button onClick={onTree}>进入 169.254 排障树</button></div>
    </>}
  </details>;
}
