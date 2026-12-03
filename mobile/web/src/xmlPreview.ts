const XMLLimit = 128 * 1024;
export function bytesFrom64(b64: string) {
  if (!b64 || b64.length > Math.ceil(XMLLimit / 3) * 4) throw Error("XML 为空或超过 128 KiB。");
  const raw = atob(b64), data = new Uint8Array(raw.length);
  if (raw.length > XMLLimit) throw Error("XML 超过 128 KiB。");
  for (let i = 0; i < raw.length; i++) data[i] = raw.charCodeAt(i);
  return data;
}

import {request} from "./api";
import type {Device} from "./types";
import {normalizedMAC} from "./deviceIdentity";

export type XMLIdentity = {serial: string[]; mac: string[]};

export type RecoveryXML = {format: "hikvision-400"; challenge: string; serial: string} | {format: "xml"; root: string} | {format: "hikvision-receipt"};

export async function readRecoveryXML(data: string, expectedSerial?: string) {
  const bytes = bytesFrom64(data);
  const path = "link/recovery/check-xml" + (expectedSerial ? "?serial=" + encodeURIComponent(expectedSerial) : "");
  const reply = await request<RecoveryXML>(path, bytes.buffer);
  const fields: XMLIdentity = reply.format === "hikvision-400" ?
    {serial: [reply.serial.toUpperCase()], mac: []} : reply.format === "xml" ? identityFromXML(bytes) : {serial: [], mac: []};
  return {xml: reply, size: bytes.byteLength, fields};
}

// The Go XML validator has already checked the byte order, UTF-8 and surrogate pairs.
export function xmlText(bytes: Uint8Array) {
  const little = bytes[0] === 0xff && bytes[1] === 0xfe;
  if (little || (bytes[0] === 0xfe && bytes[1] === 0xff)) {
    let text = "";
    for (let i = 2; i < bytes.length; i += 2)
      text += String.fromCharCode(little ? bytes[i] | bytes[i + 1] << 8 : bytes[i] << 8 | bytes[i + 1]);
    return text;
  }
  let escaped = "";
  for (let i = bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf ? 3 : 0; i < bytes.length; i++)
    escaped += "%" + ("0" + bytes[i].toString(16)).slice(-2);
  return decodeURIComponent(escaped);
}

export function identityFromXML(bytes: Uint8Array): XMLIdentity {
  const xml = new DOMParser().parseFromString(xmlText(bytes), "application/xml");
  const fields: XMLIdentity = {serial: [], mac: []};
  function add(rawName: string, rawValue: string) {
    const name = rawName.toLowerCase().replace(/[-_]/g, "");
    const value = rawValue.trim().toUpperCase();
    if (!value || value.length > 160) return;
    let group: string[];
    let id = value;
    if (["devicesn", "deviceserial", "deviceserialnumber", "serial", "serialnumber", "serialno", "sn"].indexOf(name) >= 0) group = fields.serial;
    else if (["mac", "macaddress", "devicemac", "devicemacaddress"].indexOf(name) >= 0) {
      group = fields.mac;
      const mac = /^[0-9A-F]{12}$/.test(value) ? value.match(/../g)!.join(":") : value;
      id = normalizedMAC(mac) || value;
    } else return;
    if (group.indexOf(id) < 0 && group.length < 4) group.push(id);
  }
  const nodes = xml.getElementsByTagName("*");
  for (let i = 0; i < nodes.length; i++) {
    const e = nodes[i];
    if (!e.firstElementChild) add(e.localName, e.textContent || "");
    for (let a = 0; a < e.attributes.length; a++) add(e.attributes[a].localName, e.attributes[a].value);
  }
  return fields;
}

export function xmlCandidates(fields: XMLIdentity, devices: Device[]) {
  if ((!fields.serial.length && !fields.mac.length) || fields.serial.length > 1 || fields.mac.length > 1) return [];
  return devices.filter(d =>
    (!fields.serial.length || (d.serial || "").trim().toUpperCase() === fields.serial[0]) &&
    (!fields.mac.length || normalizedMAC(d.mac) === fields.mac[0]));
}
