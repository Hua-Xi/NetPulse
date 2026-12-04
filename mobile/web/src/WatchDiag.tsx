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
