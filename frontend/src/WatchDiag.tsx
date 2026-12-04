// SPDX-License-Identifier: GPL-3.0-only
import * as go from "../wailsjs/go/main/App";
import { watchdiag } from "../wailsjs/go/models";
import { ClipboardSetText } from "../wailsjs/runtime/runtime";
import { WatchDiagPanel, type WatchAPI } from "./WatchDiagPanel";

const api: WatchAPI = {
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
  return <details open={visible || undefined}>
    <summary>{segment ? "按位置分组检查丢包" : "一键整网监控诊断"}</summary>
    <WatchDiagPanel api={api} masked={masked} segment={segment} />
  </details>;
}
