// SPDX-License-Identifier: GPL-3.0-only
const hints:string[] = [];
export function observeCaptureRoute(network:string) {
  if(hints.indexOf(network)<0) {
    if(hints.length>=24) hints.shift();
    hints.push(network);
  }
  window.dispatchEvent(new CustomEvent("netpulse-l3-routing-hint",{detail:network}));
}
export function captureRoutes() { return hints.slice(); }
