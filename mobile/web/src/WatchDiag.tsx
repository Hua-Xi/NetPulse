// SPDX-License-Identifier: GPL-3.0-only
import { useMemo } from "react";
import { native, request } from "./api";
import type { Adapter } from "./types";
import { WatchDiagPanel, type WatchAPI } from "./WatchDiagPanel";

export function WatchDiag({ masked, segment, adapter, siteId }: {
  masked:boolean; segment?:boolean; adapter?:Adapter; siteId?:string;
}) {
  const iface = useMemo(() => adapter ? { index:adapter.index || 0, name:adapter.name, source:adapter.ip } : undefined, [adapter]);
  const api = useMemo<WatchAPI>(() => {
    const scope = "watchdiag-nvr/" + JSON.stringify([siteId || "current"]);
    const deviceScope = ({ip,vendor}: {ip:string;vendor:string}) => scope + "/" + vendor + "/" + ip;
    function readSaved(device: {ip:string;vendor:string}) {
      const raw = native().readManagedSecret?.("camera",deviceScope(device));
      if (!raw) return undefined;
      try {
        const value: {user?:unknown;password?:unknown} = JSON.parse(raw);
        if (typeof value?.user === "string" && value.user && typeof value?.password === "string" && value.password) {
          return {user:value.user,password:value.password};
        }
      } catch {
        // An unreadable entry must be entered again for this device.
      }
      return undefined;
    }
    return {
      field:{
        view:source=>request("watchfield/sentinel-view",{source}), start:(adapter,source,sentinel)=>request("watchfield/sentinel-start",{adapter,source,sentinel}),stop:()=>request("watchfield/sentinel-stop",{}),
        sheet:async source=>{
          const bridge=native();if(!bridge.pickPlatformSheet)throw Error("系统文件选择器不可用");
          const file=await new Promise<string>((resolve,reject)=>{
            const cleanup=()=>{window.removeEventListener("netpulse-platform-picker",finish);window.removeEventListener("netpulse-platform-data",data)};
            const data=(e:Event)=>{cleanup();resolve(String((e as CustomEvent).detail))};
            const finish=(e:Event)=>{cleanup();const raw=(e as CustomEvent).detail;let v;try{v=typeof raw==="string"?JSON.parse(raw):raw}catch{reject(Error(String(raw)));return}if(v.cancelled)resolve("");else reject(Error(v.error||"无法读取清单"))};
            window.addEventListener("netpulse-platform-picker",finish);window.addEventListener("netpulse-platform-data",data);bridge.pickPlatformSheet!();
          });if(!file)return;return request("watchfield/platform",{source,file});
        },
        html:async(source,masked,share)=>{const bridge=native();if(!bridge.saveFieldDocument)throw Error("系统另存不可用");const html=await request<string>("watchfield/html",{source,masked});bridge.saveFieldDocument("watchfield-html",btoa(unescape(encodeURIComponent(html))),share)},canShare:true,
      },
      adapters:async () => [],
      status:() => request("watchdiag/status"),
      discover:async q => {
        const scan = await request<Awaited<ReturnType<WatchAPI["discover"]>>>("watchdiag/discover",q);
        return {...scan,recorders:(scan.recorders || []).map(row => ({...row,saved:!!readSaved(row)}))};
      },
      hasSaved:async device => !!readSaved(device),
      start:async q => {
        const recorders = q.recorders.map(row => {
          if (row.password) return row;
          const saved = readSaved(row);
          if (!saved) throw Error("请重新填写 " + row.ip + " 的凭据");
          return {...row,...saved};
        });
        await request("watchdiag/start",{...q,recorders,remember:false});
        if (!q.remember) return;
        const failed: string[] = [];
        for (const row of q.recorders) {
          if (row.password && !native().writeManagedSecret?.("camera",deviceScope(row),JSON.stringify({user:row.user,password:row.password}))) failed.push(row.ip);
        }
        if (failed.length) return {notice:"体检已开始，以下凭据未能加密保存：" + failed.join("、")};
      },
      stop:() => request("watchdiag/stop",{}),
      copy:async text => native().copyText(text),
      save:async text => {
        const bridge=native();
        if (!bridge.saveFieldDocument) throw Error("当前设备不支持另存诊断单");
        bridge.saveFieldDocument("watchdiag-txt",btoa(unescape(encodeURIComponent(text))),false);
      },
    };
  }, [siteId]);
  const body=<WatchDiagPanel key={siteId || "current"} api={api} current={iface} masked={masked} segment={segment}/>;
  return segment ? <details><summary>按位置分组检查丢包</summary>{body}</details> : body;
}
