// SPDX-License-Identifier: GPL-3.0-only
import * as go from "../wailsjs/go/main/App";
import { ClipboardSetText } from "../wailsjs/runtime/runtime";
import { RouteLoadPanel, type Method, type RouteLoadAPI, type RouteLoadStatus } from "./RouteLoadPanel";

const api: RouteLoadAPI = {
  status: async () => await go.RouteLoadStatus() as RouteLoadStatus,
  start: go.RouteLoadStart,
  stop: go.RouteLoadStop,
  receive: go.RouteLoadReceive,
  stopReceiver: go.RouteLoadStopReceiver,
  saveBaseline: go.RouteLoadSaveBaseline,
  copy: async text => {
    if (!await ClipboardSetText(text)) throw Error("无法写入剪贴板");
  },
};

export function RouteLoad({method, masked, preferred}: {method: Method; masked: boolean; preferred?: string}) {
  return <RouteLoadPanel api={api} method={method} masked={masked} preferred={preferred}/>;
}
