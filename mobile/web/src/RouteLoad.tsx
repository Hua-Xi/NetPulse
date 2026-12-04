// SPDX-License-Identifier: GPL-3.0-only
import { native, request } from "./api";
import { RouteLoadPanel, type Method, type RouteLoadAPI, type RouteLoadStatus } from "./RouteLoadPanel";

export const routeLoadStatus = () => request<RouteLoadStatus>("routeload/status");

const routeLoad: RouteLoadAPI = {
  status: routeLoadStatus,
  receive: ip => request("routeload/receive-start", { ip }),
  stopReceiver: () => request("routeload/receive-stop", {}),
  start: config => request("routeload/start", config),
  stop: () => request("routeload/stop", {}),
  saveBaseline: () => request("routeload/save-baseline", {}),
  copy: async text => native().copyText(text),
};

export function RouteLoad({method, masked, preferred}: {method: Method; masked: boolean; preferred?: string}) {
  return <RouteLoadPanel api={routeLoad} method={method} masked={masked} preferred={preferred}/>;
}
