// SPDX-License-Identifier: GPL-3.0-only
import { native, request } from "./api";
import { LanBenchPanel, type BenchAPI } from "./LanBenchPanel";
import SpeedMeasure from "./SpeedMeasure";
import { RouteLoadPanel, type RouteLoadAPI } from "./RouteLoadPanel";

const api: BenchAPI = {
  status: () => request("lanbench/status"),
  peers: () => request("drop/status", {}),
  receive: ip => request("lanbench/receive-start", {ip}),
  stopReceiver: () => request("lanbench/receive-stop", {}),
  start: config => request("lanbench/start", config),
  stop: () => request("lanbench/stop", {}),
  copy: async text => native().copyText(text),
};

const routeLoad: RouteLoadAPI = {
  status: () => request("routeload/status"),
  receive: ip => request("routeload/receive-start", { ip }),
  stopReceiver: () => request("routeload/receive-stop", {}),
  start: config => request("routeload/start", config),
  stop: () => request("routeload/stop", {}),
  saveBaseline: () => request("routeload/save-baseline", {}),
  copy: async text => native().copyText(text),
};

export function SpeedTabs({ masked, preferred, tab, change }: {
  masked: boolean; preferred?: string; tab: number; change(value: number): void;
}) {
  return <>
    <div className="tabs lanbench-tabs" aria-label="测速方式">
      <button aria-pressed={tab === 0} onClick={() => change(0)}>内网对打测速（推荐）</button>
      <button aria-pressed={tab === 1} onClick={() => change(1)}>外网 HTTP 测速</button>
      <button aria-pressed={tab === 2} onClick={() => change(2)}>路由负载</button>
    </div>
    {tab === 0 ? masked ? <p>关闭外发打码后可开启内网测速。</p> : <LanBenchPanel api={api} preferred={preferred} /> :
      tab===2 ? <RouteLoadPanel api={routeLoad} preferred={preferred} masked={masked}/> : <SpeedMeasure masked={masked} />}
  </>;
}
