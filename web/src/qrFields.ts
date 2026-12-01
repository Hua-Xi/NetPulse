export function readQrFields(text: string): [string,string][] {
  if (text.indexOf("WIFI:") === 0) {
    const fields: Record<string,string> = {};
    for (const entry of text.slice(5).match(/(?:\\.|[^;\\])+/g) || []) {
      const split = entry.indexOf(":");
      if (split > 0) fields[entry.slice(0,split)] = entry.slice(split+1).replace(/\\(.)/g,"$1");
    }
    if (fields.S) return [["Wi-Fi 名称",fields.S],["Wi-Fi 密码",fields.P || ""]];
  }
  const keys = text.match(/(?:^|[?&\s])(?:(?:device)?serial(?:no|number)?|sn|序列号)\s*[:=：]\s*([\w.-]{4,128})/i);
  const code = text.match(/(?:^|[?&\s])(?:verifycode|verificationcode|vercode|checkcode|vc|验证码)\s*[:=：]\s*([a-z0-9]{6})(?![a-z0-9])/i);
  if(keys||code) {
    const fields: [string,string][] = [];
    if (keys) fields.push(["设备序列号",keys[1]]);
    if (code) fields.push(["设备验证码",code[1]]);
    return fields;
  }
  const lines = text.trim().split(/\r?\n/);
  if (lines.length===2 && /^[\w.-]{8,128}$/.test(lines[0]) && /^[a-z0-9]{6}$/i.test(lines[1]))
    return [["设备序列号",lines[0]],["设备验证码",lines[1]]];
  return [["原始内容",text]];
}

