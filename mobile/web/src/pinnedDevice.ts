// SPDX-License-Identifier: GPL-3.0-only
import type {Adapter,Device} from "./types";

export type DevicePin = {context:string; adapter:string; networkId?:string; device:Device; stale:boolean};

export function pinContext(site:string, a?:Adapter) {
  return JSON.stringify([site,a?.name,a?.ip,a?.prefix,a?.gateway,a?.networkId,a?.transport]);
}
export function activePin(pin:DevicePin|undefined, context:string) {
  return pin && !pin.stale && pin.context===context ? pin.device : undefined;
}
