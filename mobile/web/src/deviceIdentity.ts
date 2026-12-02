import type {Device} from "./types";

type Identity = Pick<Device, "ip" | "mac" | "serial" | "ipConflict" | "identityAmbiguous">;

export function normalizedMAC(mac?: string): string {
  const value = (mac || "").trim().toLowerCase();
  let compact = "";
  if (/^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$/.test(value) ||
      /^(?:[0-9a-f]{2}-){5}[0-9a-f]{2}$/.test(value)) {
    compact = value.replace(/[:-]/g, "");
  } else if (/^(?:[0-9a-f]{4}\.){2}[0-9a-f]{4}$/.test(value)) {
    compact = value.replace(/\./g, "");
  }
  if (!compact || compact === "000000000000" || (parseInt(compact.slice(0, 2), 16) & 1)) return "";
  return compact.match(/../g)!.join(":");
}

export function deviceKey(device: Identity): string {
  const mac = normalizedMAC(device.mac);
  return JSON.stringify(mac ? [device.ip, mac] : [device.ip, "", (device.serial || "").trim()]);
}

export function hasIPConflict(device: Identity, peers: readonly Identity[]): boolean {
  if (device.ipConflict) return true;
  const key = deviceKey(device);
  return peers.some(other => other.ip === device.ip && deviceKey(other) !== key);
}

export function ambiguousIdentity(device: Identity, peers: readonly Identity[]): boolean {
  const mac = normalizedMAC(device.mac);
  if (!mac || device.identityAmbiguous) return true;
  return peers.some(other => {
    if (normalizedMAC(other.mac) !== mac) return false;
    if (other.identityAmbiguous) return true;
    if (other.serial && device.serial) return other.serial !== device.serial;
    return other.ip !== device.ip;
  });
}
