import { useState } from "react";

export type CameraDetails = {
  ip: string;
  mac?: string;
  vendor?: string;
  model?: string;
  kind?: string;
  mask?: string;
  activation?: string;
  httpPort?: string;
  sdkPort?: string;
  defaultGateway?: string;
  dhcp?: string;
  serial?: string;
  conflictingSerials?:string[];
  firmware?: string;
  bootTime?: string;
  resetAbility?: string;
  interface?: number;
  protocols?: string[];
  urls?: string[];
};
export function activation(value?: string) {
  if (/^(true|1|activated|已激活)$/i.test(value || "")) return "已激活";
  if (/^(false|0|inactive|未激活)$/i.test(value || "")) return "未激活";
  return value || "未获取";
}
const yesNo = (s?: string) =>
  s === "true" || s === "1" ? "是" : s === "false" || s === "0" ? "否" : s;
export function cameraColumns(d: CameraDetails) {
  return [
    ["型号", d.model],
    ["设备类型", d.kind],
    ["IP", d.ip],
    ["HTTP 端口", d.httpPort],
    ["SDK 端口", d.sdkPort],
    ["子网掩码", d.mask],
    ["默认网关", d.defaultGateway],
    ["DHCP", yesNo(d.dhcp)],
    ["MAC", d.mac],
    ["序列号", d.conflictingSerials?.length ? "身份待核对："+d.conflictingSerials.join(" / ") : d.serial],
    ["固件", d.firmware],
    ["开机时间", d.bootTime],
    ["激活状态", activation(d.activation)],
    ["找回能力", yesNo(d.resetAbility)],
  ];
}
export function useCameraFilter(rows: CameraDetails[]) {
  const [vendor, setVendor] = useState(""),
    [state, setState] = useState("");
  const matches = (d: CameraDetails) =>
    (!vendor || d.vendor === vendor) &&
    (!state || activation(d.activation) === state);
  const controls = (
    <div className="rel-toolbar">
      <label>
        厂商{" "}
        <select value={vendor} onChange={(e) => setVendor(e.target.value)}>
          <option value="">全部厂商</option>
          {[...new Set(rows.map((d) => d.vendor).filter(Boolean))]
            .sort()
            .map((v) => (
              <option key={v}>{v}</option>
            ))}
        </select>
      </label>
      <label>
        激活状态{" "}
        <select value={state} onChange={(e) => setState(e.target.value)}>
          <option value="">全部状态</option>
          {[...new Set(rows.map((d) => activation(d.activation)))]
            .sort()
            .map((v) => (
              <option key={v}>{v}</option>
            ))}
        </select>
      </label>
    </div>
  );
  return { matches, controls, vendor, state };
}
export function CameraTable({ devices }: { devices: CameraDetails[] }) {
  if (!devices.length) return null;
  return (
    <div className="table-scroll device-columns">
      <table className="camera-metadata">
        <thead>
          <tr>
            {cameraColumns(devices[0]).map(([k]) => (
              <th key={k}>{k}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {devices.map((d, i) => (
            <tr key={i}>
              {cameraColumns(d).map(([k, v]) => (
                <td
                  key={k}
                  className={k === "序列号" ? "camera-serial" : undefined}
                >
                  {v || "未获取"}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
