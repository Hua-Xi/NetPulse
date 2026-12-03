// SPDX-License-Identifier: GPL-3.0-only
import { useState } from "react";
import type { main } from "../wailsjs/go/models";

type Candidate = main.RecoveryCandidate;
type Receipt = { device: Candidate; code: string; line: number };
type Props = {
  candidates: Candidate[];
  onApply: (device: Candidate, code: string, commonPassword?: string) => void;
};

export function validHikCode(code: string) {
  if (/^[0-9A-Za-z]{8}$/.test(code)) return true;
  if (code.length < 32 || code.length > 2048 || /[^A-Za-z0-9+/=]/.test(code)) return false;
  try { return btoa(atob(code)).replace(/=+$/, "") === code.replace(/=+$/, ""); }
  catch { return false; }
}

export function normalizeRecoveryIP(value: string) {
  const ip = value.trim();
  const parts = ip.split(".");
  return parts.length === 4 && parts.every(part => /^\d{1,3}$/.test(part) && Number(part) <= 255)
    ? parts.map(Number).join(".") : ip;
}

export function normalizeRecoveryMAC(value?: string) {
  const mac = (value || "").trim().toLowerCase().replace(/[-:.]/g, "");
  return /^[a-f0-9]{12}$/.test(mac) && mac !== "000000000000" ? mac : "";
}

export function recoveryRowKey(d: Candidate) {
  const ip = normalizeRecoveryIP(d.ip);
  const mac = normalizeRecoveryMAC(d.mac);
  if (d.protocol === "SADP" && ip && mac) return ["SADP", ip, mac].join("|");
  return [d.protocol, d.index, ip, mac || d.serial].join("|");
}

export function dedupeRecoveryCandidates(candidates: Candidate[], nic: number) {
  const rows = new Map<string, Candidate>();
  for (const device of candidates) {
    const key = recoveryRowKey(device);
    const old = rows.get(key);
    if (!old || (nic > 0 && device.index === nic && old.index !== nic)) rows.set(key, device);
  }
  return [...rows.values()];
}

export function hasRecoveryIPConflict(device: Candidate, candidates: Candidate[]) {
  const ip = normalizeRecoveryIP(device.ip);
  const mac = normalizeRecoveryMAC(device.mac);
  return !!(ip && mac) && candidates.some(other => {
    const otherMAC = normalizeRecoveryMAC(other.mac);
    return !!otherMAC && otherMAC !== mac && normalizeRecoveryIP(other.ip) === ip;
  });
}

export function validHikResetPassword(password: string) {
  const size = new TextEncoder().encode(password).length;
  return size >= 8 && size <= 16 && !/[\x00-\x1f\x7f-\x9f\ud800-\udfff]/u.test(password);
}

export function matchHikReceipts(text: string, candidates: Candidate[]) {
  const identifiers = new Map<string, Candidate[]>();
  for (const device of dedupeRecoveryCandidates(candidates, 0)) {
    if (device.protocol !== "SADP") continue;
    for (const id of new Set([device.serial, normalizeRecoveryIP(device.ip)])) {
      if (!id) continue;
      const rows = identifiers.get(id);
      if (rows) rows.push(device);
      else identifiers.set(id, [device]);
    }
  }
  const matches: Receipt[] = [];
  const errors: string[] = [];
  const firstLine = new Map<Candidate, number>();
  text.split(/\r\n|[\r\n]/).forEach((raw, i) => {
    const line = i + 1;
    const fields = raw.trim();
    if (!fields) return;
    const parts = /^(\S+)\s+(\S+)$/.exec(fields);
    const rows = parts && (identifiers.get(parts[1]) || identifiers.get(normalizeRecoveryIP(parts[1])));
    let issue = "";
    if (!parts || !validHikCode(parts[2])) issue = "应填写完整序列号或 IP，空格后填 8 位官方安全码或单行长口令。";
    else if (!rows?.length) issue = "当前设备列表没有匹配的海康设备。";
    else if (rows.length > 1) issue = "匹配到多台设备，设备标识有歧义。请核对网卡并使用唯一完整序列号。";
    else {
      const device = rows[0];
      const previous = firstLine.get(device);
      if (!device.serial || !device.mac || !device.ip) issue = "设备缺少序列号、IP 或 MAC，请重新发现。";
      else if (previous !== undefined) issue = "与第 " + previous + " 行指向同一台设备，请只保留一行。";
      else {
        firstLine.set(device, line);
        matches.push({ line, device, code: parts[2] });
      }
    }
    if (issue) errors.push("第 " + line + " 行：" + issue);
  });
  if (!errors.length && !matches.length) errors.push("请先粘贴设备标识和安全码。");
  return { matches: errors.length ? [] : matches, errors };
}

export function HikReceiptList({ candidates, onApply }: Props) {
  // A fresh discovery can replace an address or serial on the same interface.
  // Remount before rendering a receipt against a different set of identities.
  const devices = candidates.filter(d => d.protocol === "SADP");
  const identity = JSON.stringify(devices.map(d =>
    JSON.stringify([d.index, d.ip, d.mac, d.serial]),
  ).sort());
  return <ReceiptEntry key={identity} candidates={devices} onApply={onApply}/>;
}

function ReceiptEntry({ candidates, onApply }: Props) {
  const [text, setText] = useState("");
  const [errors, setErrors] = useState<string[]>([]);
  const [matches, setMatches] = useState<Receipt[]>([]);
  const [useCommon, setUseCommon] = useState(false);
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const validPassword = validHikResetPassword(password);
  const ready = !useCommon || (validPassword && password === repeat);
  function clearPassword() {
    setUseCommon(false);
    setPassword("");
    setRepeat("");
  }
  function clear() {
    clearPassword();
    setText("");
    setErrors([]);
    setMatches([]);
  }
  return <details onToggle={e => {
    if (e.currentTarget === e.target && !e.currentTarget.open) clear();
  }}>
    <summary>按序列号或 IP 批量匹配安全码</summary>
    <label>每行填写完整序列号或 IP、一个空格和该设备的 8 位官方安全码或单行长口令
      <textarea autoComplete="off" spellCheck={false} rows={3} value={text}
        onChange={e => {clearPassword(); setText(e.target.value); setErrors([]); setMatches([]);}}/>
    </label>
    <button type="button" disabled={!text.trim()} onClick={() => {
      const result = matchHikReceipts(text, candidates);
      setErrors(result.errors);
      setMatches(result.matches);
      if (!result.errors.length) setText("");
    }}>匹配当前设备</button>
    {errors.length > 0 && <ul role="alert">{errors.map(message => <li key={message}>{message}</li>)}</ul>}
    {matches.length > 0 && <>
      <p>已匹配 {matches.length} 台。选择一台填入重置表单，核对后提交。</p>
      <label><input type="checkbox" checked={useCommon} onChange={e => {
        if (e.target.checked) setUseCommon(true);
        else clearPassword();
      }}/> 为清单中的设备使用同一新密码</label>
      {useCommon && <div className="rel-toolbar">
        <label>共用新密码（8–16 位字母/数字/符号）<input type="password" autoComplete="new-password"
          value={password} onChange={e => setPassword(e.target.value)}/></label>
        <label>确认共用新密码<input type="password" autoComplete="new-password"
          value={repeat} onChange={e => setRepeat(e.target.value)}/></label>
        {password && !validPassword && <p>密码须为 8–16 个 UTF-8 字节且不含控制字符。</p>}
        {repeat && password !== repeat && <p>两次输入的共用密码不一致。</p>}
      </div>}
      <ul>{matches.map(({device, code, line}) =>
        <li key={line}>{device.ip} · {device.serial}{" "}
          <button type="button" disabled={!ready} onClick={() => {
            onApply(device, code, useCommon ? password : undefined);
            if (matches.length === 1) clearPassword();
            setMatches(rows => rows.filter(r => r.line !== line));
          }}>填入此设备</button>
        </li>,
      )}</ul>
    </>}
    {(text || matches.length > 0) && <button type="button" onClick={clear}>清空安全码清单</button>}
  </details>;
}
