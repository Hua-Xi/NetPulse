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
    const scope = "watchdiag/" + (siteId || "current");
    return {
      adapters:async () => [],
      status:() => request("watchdiag/status"),
      start:q => request("watchdiag/start",q),
      stop:() => request("watchdiag/stop",{}),
      copy:async text => native().copyText(text),
      save:async text => {
        const bridge=native();
        if (!bridge.saveFieldDocument) throw Error("当前设备不支持另存诊断单");
        bridge.saveFieldDocument("watchdiag-txt",btoa(unescape(encodeURIComponent(text))),false);
      },
      onSaved:q => {
        if (!native().writeManagedSecret?.("camera",scope,JSON.stringify({user:q.user,password:q.password}))) throw Error("诊断已启动，保存安全凭据失败");
      },
      useSaved:() => {
        const raw=native().readManagedSecret?.("camera",scope);
        return raw ? JSON.parse(raw) : undefined;
      },
    };
  }, [siteId]);
  const body=<WatchDiagPanel api={api} current={iface} masked={masked} segment={segment}/>;
  return segment ? <details><summary>按位置分组检查丢包</summary>{body}</details> : body;
}
