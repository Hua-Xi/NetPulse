// SPDX-License-Identifier: GPL-3.0-only
import * as go from "../wailsjs/go/main/App";
import { watchdiag } from "../wailsjs/go/models";
import { ClipboardSetText } from "../wailsjs/runtime/runtime";
import { WatchDiagPanel, type WatchAPI } from "./WatchDiagPanel";

const api: WatchAPI = {
  field:{view:go.SentinelView, stop:go.SentinelStop, start:(i,s,c)=>go.SentinelStart(i,s,watchdiag.SentinelConfig.createFrom(c)), sheet:go.WatchPlatformImport,html:(s,m)=>go.WatchHTML(s,m)},
  adapters: async () => (await go.FieldOptions()).adapters.flatMap(nic =>
    nic.prefixes.map(prefix => ({ index:nic.index,name:nic.name,source:prefix.split("/")[0] }))),
  status: go.WatchDiagStatus,
  discover: input => go.WatchDiagDiscover(watchdiag.Input.createFrom(input)),
  hasSaved: ({ip,vendor}) => go.WatchDiagSaved(ip,vendor),
  start: input => go.WatchDiagStart(watchdiag.Input.createFrom(input)),
  stop: go.WatchDiagStop,
  copy: async text => { if (!await ClipboardSetText(text)) throw Error("无法写入剪贴板"); },
  save: go.WatchDiagExport,
};
export function WatchDiag({ masked, segment, visible=false }: { masked: boolean; segment?: boolean; visible?: boolean }) {
  if (!segment) return <WatchDiagPanel api={api} masked={masked}/>;
  return <details open={visible || undefined}>
    <summary>按位置分组检查丢包</summary>
    <WatchDiagPanel api={api} masked={masked} segment={segment} />
  </details>;
}
