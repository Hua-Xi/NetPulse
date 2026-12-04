// SPDX-License-Identifier: GPL-3.0-only
import "./device-identity.css";
export type Identity = {
  kind?: string; model?: string; mac?: string; vendor?: string; serial?: string;
};
export function identityFields(d: Identity) {
  return [
    ["类型", d.kind || "", "未识别"],
    ["型号", d.model || "", "未上报"],
    ["MAC", d.mac ? [d.mac,d.vendor].filter(Boolean).join(" · ") : "", "未获取"],
    ["序列号", d.serial || "", "未上报"],
  ];
}
export function identitySummary(ip: string, d: Identity) {
  return ["IP：" + ip, ...identityFields(d).map(([label,value,empty]) => label + "：" + (value || empty))].join("\n");
}
export function DeviceIdentity({device}: {device: Identity}) {
  return <span className="device-identity">{identityFields(device).map(([label,value,empty]) =>
    <span key={label}><b>{label}</b> <span className={value ? undefined : "identity-missing"}>{value || empty}</span></span>
  )}</span>;
}
