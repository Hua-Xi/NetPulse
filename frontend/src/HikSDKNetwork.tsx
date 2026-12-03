import {useEffect, useRef, useState} from "react";
import {useDecision} from "./Dialog";
import * as api from "../wailsjs/go/main/App";

export default function HikSDKNetwork({nic, device}: {
  nic: number;
  device: {ip: string; mac: string; serial: string};
}) {
  const decide = useDecision();
  const [available, setAvailable] = useState<boolean>();
  const [next, setNext] = useState(""), [mask, setMask] = useState("255.255.255.0");
  const [gateway, setGateway] = useState(""), [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false), [note, setNote] = useState("");
  const active = useRef(true), running = useRef(false);
  useEffect(() => {
    active.current = true;
    void api.CameraSADPReceiptSDKAvailable().then(value => {
      if (active.current) setAvailable(value);
    }).catch(() => { if (active.current) setAvailable(false); });
    return () => {
      active.current = false;
      if (running.current) void api.StopFieldAudit("camera-sadp-network").catch(() => {});
    };
  }, []);
  async function apply() {
    if (running.current || !available) return;
    running.current = true;
    setBusy(true);
    setNote("");
    try {
      const address = next.trim(), subnet = mask.trim(), router = gateway.trim();
      if (!await decide(`通过本机海康官方 SDK 给 ${device.ip} · ${device.mac} · ${device.serial} 设置固定 IP ${address}，掩码 ${subnet}，网关 ${router || "不设置"}？设备地址改变后请重新发现。`) || !active.current) return;
      setPassword("");
      const result = await api.CameraSADPNetworkSDK(nic, device.mac, device.ip, device.serial, password,
        address, subnet, router, true);
      if (active.current) setNote(result);
    } catch (error) {
      if (active.current) setNote(String(error));
    } finally {
      running.current = false;
      if (active.current) setBusy(false);
    }
  }
  return <details>
    <summary>跨 IP 网段改地址（海康官方 SDK）</summary>
    <p>电脑与设备须在同一个二层网络。新旧 IP 可属于不同网段。同网段改 IP 或 DHCP 可用监控施工台的海康 ISAPI。</p>
    {available === false && <p>未检测到官方 SDK。可将自备的 Win64 Sadp.dll 和配套依赖放到 Windows 程序目录下的 NetPulse\HikvisionSADP。</p>}
    {available && <fieldset disabled={busy}>
      <label>固定 IPv4<input value={next} onChange={e => setNext(e.target.value)}/></label>
      <label>子网掩码<input value={mask} onChange={e => setMask(e.target.value)}/></label>
      <label>网关（选填）<input value={gateway} onChange={e => setGateway(e.target.value)}/></label>
      <label>设备管理员原密码<input type="password" autoComplete="off" value={password} onChange={e => setPassword(e.target.value)}/></label>
      <button type="button" disabled={!next.trim() || !mask.trim() || !password || !nic} onClick={() => void apply()}>预览并确认改地址</button>
    </fieldset>}
    {note && <p role="status">{note}</p>}
  </details>;
}
