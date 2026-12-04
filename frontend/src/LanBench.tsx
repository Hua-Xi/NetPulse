// SPDX-License-Identifier: GPL-3.0-only
import * as go from "../wailsjs/go/main/App";
import { ClipboardSetText } from "../wailsjs/runtime/runtime";
import { LanBenchPanel, type BenchAPI } from "./LanBenchPanel";

const api: BenchAPI = {
  status: go.LanBenchStatus, peers: go.DropStatus, receive: go.LanBenchReceive,
  stopReceiver: go.LanBenchStopReceiver, start: go.LanBenchStart, stop: go.LanBenchStop,
  copy: async text => { if (!await ClipboardSetText(text)) throw Error("无法写入剪贴板"); },
};

export function LanBench() { return <LanBenchPanel api={api} />; }
