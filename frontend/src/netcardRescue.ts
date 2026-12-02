// SPDX-License-Identifier: GPL-3.0-only
export type RescueAddress = { ip: string; prefix: number };
export type RescueAction =
  | "release"
  | "renew"
  | "flushDNS"
  | "clearARP"
  | "netbios"
  | "disable"
  | "enable"
  | "winsock"
  | "tcpip"
  | "aliasAdd"
  | "aliasRemove"
  | "aliasClear"
  | "routeAdd"
  | "routeRemove"
  | "hostsAdd"
  | "hostsRemove"
  | "hostsToggle"
  | "hostsRestore"
  | "private"
  | "public"
  | "firewallAdd"
  | "firewallRemove"
  | "powerOff";

export type RescueRequest = {
  action: RescueAction;
  index: number;
  id: string;
  addresses?: RescueAddress[];
  destination?: string;
  nextHop?: string;
  preset?: string;
  revision?: string;
  line?: number;
  ip?: string;
  names?: string;
  enabled?: boolean;
};
export type RescueState = {
  category: string;
  aliases: RescueAddress[];
  routes: { index: number; destination: string; nextHop: string }[];
  firewall: string[];
};
export type HostsState = {
  revision: string;
  entries: { line: number; ip: string; names: string; enabled: boolean }[];
  canRestore: boolean;
};
export type EngineeringProfile = {
  key: string; name: string; dhcp: boolean; addresses: (RescueAddress & { skip: boolean })[] | null;
};
export type RescueAPI = {
  NetcardRefreshAPIPADHCP(index: number, id: string, confirmed: boolean): Promise<string>;
  NetcardEngineeringProfiles(): Promise<EngineeringProfile[]>;
  NetcardSaveEngineeringProfile(profile: EngineeringProfile, confirmed: boolean): Promise<void>;
  NetcardApplyEngineeringProfile(index: number, id: string, profile: EngineeringProfile, confirmed: boolean): Promise<string>;
  NetcardRescueState(index: number, id: string): Promise<RescueState>;
  NetcardHosts(): Promise<HostsState>;
  NetcardRescue(request: RescueRequest, confirmed: boolean): Promise<void>;
};

function ipv4(text: string): number {
  const octets = text.split(".");
  if (
    octets.length !== 4 ||
    octets.some((v) => !/^(0|[1-9]\d{0,2})$/.test(v) || Number(v) > 255)
  )
    throw new Error("IPv4 地址格式错误，请填写四个 0 到 255 之间的数字。");
  return octets.reduce((value, v) => value * 256 + Number(v), 0);
}

export function rescueAddresses(text: string): RescueAddress[] {
  const tokens = text
    .trim()
    .split(/[\s,，、]+/)
    .filter(Boolean);
  if (tokens.length < 1 || tokens.length > 16)
    throw new Error("每次可添加 1 至 16 个辅助 IPv4 地址。");
  const seen = new Set<string>();
  return tokens.map((token) => {
    const parts = token.split("/");
    if (parts.length !== 2 || !/^(?:[1-9]|[12]\d|3[0-2])$/.test(parts[1]))
      throw new Error(
        "每个辅助地址须包含 IPv4 和前缀，例如 192.168.1.250/24。",
      );
    const [ip, prefix] = parts;
    ipv4(ip);
    if (seen.has(ip)) throw new Error("同一 IPv4 地址只能添加一次。");
    seen.add(ip);
    return { ip, prefix: Number(prefix) };
  });
}

export function rescueRoute(network: string, mask: string, gateway: string) {
  const target = network.trim(),
    nextHop = gateway.trim();
  const address = ipv4(target);
  const bits = mask.trim().replace(/^\//, "");
  let prefix: number;
  if (bits.includes(".")) {
    const binary = ipv4(bits).toString(2).padStart(32, "0");
    if (!/^1*0*$/.test(binary))
      throw new Error("子网掩码的二进制 1 必须连续。");
    prefix = binary.replace(/0/g, "").length;
  } else {
    if (!/^(?:0|[1-9]|[12]\d|3[0-2])$/.test(bits))
      throw new Error("掩码须为 IPv4 子网掩码或 1 至 32 的前缀长度。");
    prefix = Number(bits);
  }
  if (prefix === 0) throw new Error("此处不能修改默认路由（0.0.0.0/0）。");
  if (address % 2 ** (32 - prefix) !== 0)
    throw new Error("目标须为网段起始地址，主机位应为零。");
  ipv4(nextHop);
  return { destination: target + "/" + prefix, nextHop };
}
