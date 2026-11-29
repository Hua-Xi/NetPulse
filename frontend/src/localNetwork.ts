import { CheckEnvironment, CurrentWiFi, PhysicalProbeAddress } from "../wailsjs/go/main/App";

export function subnet24(address: string): string {
  const parts = address.split("/")[0].split(".");
  if (parts.length !== 4 || parts.some(p => !/^\d{1,3}$/.test(p) || Number(p)>255)) return "";
  if (parts[0]==="127" || parts[0]==="0") return "";
  return parts.slice(0,3).join(".")+".0/24";
}
export async function currentSubnet24(): Promise<string> {
  try {
    const [link,env]=await Promise.all([CurrentWiFi(),CheckEnvironment()]);
    const adapter=env.interfaces?.find(n=>n.up && n.index===link.index);
    const cidr=adapter?.addresses?.map(subnet24).find(Boolean);
    if(cidr)return cidr;
  } catch { /* A computer with no default route may still have a connected network. */ }
  const selected=await PhysicalProbeAddress(false);
  const cidr=subnet24(selected.source || "");
  if(!cidr)throw new Error("没有找到可用的本机 IPv4 地址，可手动填写网段。");
  return cidr;
}
