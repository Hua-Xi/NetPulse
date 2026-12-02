import type { Adapter, Device } from "./types";

export type SADPFile = {name:string; data:string};
export type SADPReply = {
  qrText: string;
  questionsKnown: boolean;
  enabledQuestions?: number[] | null;
  questionError?: string;
  xml400?: SADPFile;
};

export function sadpMAC(device:Device) {
  const mac=(device.mac||"").replace(/:/g,"-").toLowerCase();
  return /^[0-9a-f][02468ace](?:-[0-9a-f]{2}){5}$/.test(mac) && mac!=="00-00-00-00-00-00" ? mac : "";
}
export function sadpBody(adapter:Adapter,device:Device) {
  return {adapter:adapter.name,source:adapter.ip,mac:sadpMAC(device)};
}
export function inactiveSADP(device:Device) {
  return (device.activated||"").trim().toLowerCase()==="false";
}
export function validSADPCode(code:string) {
  return /^[0-9A-Za-z]{8}$/.test(code);
}
export function validSADPPassword(password:string) {
  if (!password || password.indexOf("\0")>=0) return false;
  try {
    // Encode as UTF-8 without relying on TextEncoder in Android 6 WebView.
    const length=encodeURIComponent(password).replace(/%[0-9a-f]{2}/gi,"x").length;
    return length>=8 && length<=16;
  } catch {
    return false;
  }
}
export function matchSADPCodes(text:string, devices:Device[]) {
  const codes:Record<string,string>=Object.create(null);
  text.split(/\r?\n/).forEach((line,i)=>{
    if(!line.trim()) return;
    const fields=line.trim().split(/\s+/);
    if(fields.length!==2 || !validSADPCode(fields[1])) throw Error("第 "+(i+1)+" 行应为「序列号或 IP 空格 8 位安全码」。");
    const identifier=fields[0].toUpperCase();
    const targets=devices.filter(d=>d.ip===identifier || (!!d.serial &&
      (d.serial.toUpperCase()===identifier || d.serial.toUpperCase().slice(-9)===identifier)));
    if(targets.length!==1) throw Error("第 "+(i+1)+" 行未唯一匹配一台已勾选设备。");
    if (targets[0].ip===identifier && targets[0].ipConflict) throw Error("第 "+(i+1)+" 行 IP 有冲突，请改填机身完整序列号。");
    const mac=sadpMAC(targets[0]);
    if(Object.prototype.hasOwnProperty.call(codes,mac)) throw Error("第 "+(i+1)+" 行重复指定同一台设备。");
    codes[mac]=fields[1];
  });
  return codes;
}
