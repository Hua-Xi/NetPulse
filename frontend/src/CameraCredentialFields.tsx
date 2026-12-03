// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { cctvprov } from "../wailsjs/go/models";
import { useDecision } from "./Dialog";

type Scope = "site" | "device";
type Props = {
  devices: cctvprov.Device[];
  user: string;
  password: string;
  setUser: (user: string) => void;
  setPassword: (password: string) => void;
  disabled?: boolean;
};

export function CameraCredentialFields({devices,user,password,setUser,setPassword,disabled}: Props) {
  const [remember,setRemember] = useState(false);
  const [scope,setScope] = useState<Scope>("site");
  const [selected,setSelected] = useState("");
  const [status,setStatus] = useState({site:false,device:false});
  const [message,setMessage] = useState("");
  const [busy,setBusy] = useState(false);
  const decide = useDecision();
  const device = devices.find(row => row.ip === selected) || devices[0];
  const {ip,mac,baseURL} = device || {};
  const [revision,refresh] = useState(0);

  useEffect(() => {
    let active = true;
    setStatus({site:false,device:false});
    api.CameraCredentialStatus(new cctvprov.Device({ip:ip || "",mac,baseURL}))
      .then(value => { if (active && value) setStatus(value); })
      .catch(() => {});
    return () => { active = false; };
  }, [ip,mac,baseURL,revision]);

  async function change(clear = false, targetScope = scope) {
    if (busy || (targetScope === "device" && !device)) return;
    setBusy(true);
    setMessage("");
    const target = device || new cctvprov.Device({ip:""});
    try {
      if (clear) {
        const name = targetScope === "site" ? "本现场默认监控凭据" : "这台设备的独立凭据";
        if (!await decide("清除" + name + "？")) return;
        await api.ClearCameraCredential(target,targetScope);
      } else {
        await api.SaveCameraCredential(target,targetScope,user,password);
      }
      setPassword("");
      setUser("");
      setRemember(false);
      refresh(n => n + 1);
      setMessage(clear ? "已清除本机凭据。" : "已记住到本机加密保险箱。");
    } catch (err) {
      setMessage(String(err));
    } finally {
      setBusy(false);
    }
  }

  return <div className="onsite-fields">
    <label>管理员账号
      <input autoComplete="off" value={user} onChange={e=>setUser(e.target.value)} placeholder="留空使用本机已存凭据" disabled={disabled || busy}/>
    </label>
    <label>原密码
      <input type="password" autoComplete="new-password" value={password} onChange={e=>setPassword(e.target.value)} placeholder="留空由本机保险箱匹配" disabled={disabled || busy}/>
    </label>
    {devices.length > 1 && <label>独立凭据设备
      <select aria-label="独立凭据设备" value={device?.ip || ""} onChange={e=>setSelected(e.target.value)} disabled={disabled || busy}>
        {devices.map(row => <option key={row.ip} value={row.ip}>{row.name ? row.name + " · " : ""}{row.ip}</option>)}
      </select>
    </label>}
    {status.site && <div>本现场默认 · 已记住 <button type="button" disabled={disabled || busy} onClick={()=>void change(true,"site")}>清除默认凭据</button></div>}
    {status.device && <div>此设备 · 已记住 <button type="button" disabled={disabled || busy} onClick={()=>void change(true,"device")}>清除此设备凭据</button></div>}
    <label>
      <input type="checkbox" checked={remember} onChange={e=>setRemember(e.target.checked)} disabled={disabled || busy}/>
      记住到本机加密保险箱
    </label>
    {remember && <>
      <label>保存范围
        <select aria-label="保存范围" value={scope} onChange={e=>setScope(e.target.value as Scope)} disabled={disabled || busy}>
          <option value="site">本现场默认</option>
          <option value="device" disabled={!device}>仅此设备</option>
        </select>
      </label>
      <button type="button" disabled={disabled || busy || !user.trim() || !password || (scope === "device" && !device)} onClick={()=>void change()}>
        {status[scope] ? "更新已记住的凭据" : "加密保存凭据"}
      </button>
    </>}
    {message && <p role="status">{message}</p>}
  </div>;
}

export function CameraNetworkNotice({devices,openNetcard}: {devices:cctvprov.Device[];openNetcard:()=>void}) {
  const ips = devices.map(d=>d.ip).join(",");
  const [off,setOff] = useState<string[]>([]);
  const [revision,recheck] = useState(0);
  useEffect(()=>{
    let active = true;
    setOff([]);
    if (ips) api.CameraOffSubnet(ips.split(","))
      .then(rows=>{if(active)setOff(rows || []);})
      .catch(()=>{});
    return ()=>{active=false;};
  },[ips,revision]);
  return off.length ? <div className="rel-toolbar" role="status">
    <span>目标不在本机直连网段 · {off.join("、")}。有三层路由时可继续连接。</span>
    <button type="button" onClick={openNetcard}>打开工程网卡档案 / 加辅助 IP</button>
    <button type="button" onClick={()=>recheck(n=>n+1)}>重新核对网段</button>
  </div> : null;
}
