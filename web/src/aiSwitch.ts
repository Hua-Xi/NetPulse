export type SwitchProposal = {vendor:string; raw:string; connection:string};
export type SwitchLink = {kind:"usb"|"ssh";vendor:string;target:string;connection:string};
export const switchVendors: Record<string,string> = {huawei:"华为",h3c:"华三",cisco:"思科",ruijie:"锐捷"};
export const vendorFamily = (id:string) => id.indexOf("h3c-")===0?"h3c":id;
export function extractSwitchConfig(answer:string) {
  const blocks=answer.match(/```switch-config[ \t]*\r?\n[\s\S]*?\r?\n```/g)||[];
  return blocks.length===1?blocks[0].replace(/^```switch-config\s*|\s*```$/g,"").replace(/\r\n/g,"\n").trim():"";
}
export function configPrompt(vendor:string) {
  const h = vendor==="huawei"||vendor==="h3c";
  return "为"+switchVendors[vendor]+"交换机提供配置草案。只把实发命令放进唯一的 ```switch-config 代码块，每行一条，最多30行。第一行 "+
    (h?"system-view":"configure terminal")+"，最后一行 "+(h?"return":"end")+"。跨视图用 "+(h?"quit":"exit")+
    "。仅限 VLAN、Trunk、PoE、聚合、三层接口、静态路由、OSPF、ACL、NTP 或 Syslog。禁止保存、删除、恢复出厂或重启。没有明确端口或参数时先提问，不要猜测。";
}
