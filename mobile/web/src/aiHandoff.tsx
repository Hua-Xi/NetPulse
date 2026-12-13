// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useState } from "react";

export const AI_HANDOFF_EVENT = "netpulse-diagnostic-ai";
const RECENT_EVENT = "netpulse-ai-recent-results";

type HandoffInput = {
  moduleName: string;
  summaryText: string;
  suggestedQuestion?: string;
  privateValues?: readonly string[];
};

export type HandoffDraft = {
  moduleName: string;
  plain: string;
  masked: string;
  privateValues: readonly string[];
};

let recent: HandoffDraft[] = [];

// Result producers pass measured fields, not raw commands, request bodies or secret state.
export function scrubAIText(text: string, masked = false, privateValues: readonly string[] = []) {
  let result = text
    .replace(/-----BEGIN [^-\r\n]*(?:PRIVATE KEY|SECRET)[^-\r\n]*-----[\s\S]*?(?:-----END [^-\r\n]*-----|$)/gi, "[私钥已隐藏]")
    .replace(/\b(?:https?|rtsps?|ftp|ssh):\/\/[^\s<>，。；]+/gi, "[链接已隐藏]")
    .replace(/^.*(?:密码|安全码|验证码|校验码|配对码|团体名|口令|凭证|凭据|令牌|私钥|密钥|授权头|password|passwd|passphrase|\bpwd\b|\btoken\b|secret|\bPIN\b|api[ _-]?key|access[ _-]?key|authorization|private[ _-]?key|cookie|community|credential)[^\r\n]*$/gim, "[凭证行已隐藏]")
    .replace(/\b(?:Basic|Bearer)\s+[\w./+=~-]+|\b(?:sk|ghp|github_pat)[-_][\w-]{8,}|\beyJ[\w-]+\.[\w-]+\.[\w-]+/gi, "[凭证已隐藏]");
  if (masked) {
    privateValues.filter(v => !!v.trim()).slice().sort((a, b) => b.length - a.length)
      .forEach(value => { result = result.split(value).join("[已打码]"); });
    result = result
      .replace(/(?:SSID|Wi-?Fi\s*名称|无线网络名|序列号|设备序列号|Serial(?:\s*(?:No\.?|Number))?|\bSN\b|主机名|hostname|host\s*name|computer\s*name)\s*[:：=]\s*[^\r\n|，；]*/gi, "[设备标识已打码]")
      .split(/((?:MAC|BSSID|IP(?:v[46])?|gateway|网关|物理地址|地址)\s*:)(?=[\da-f:])/gi)
      .map((part,i) => i % 2 ? part : part
      .replace(/(?:\d{1,3}\.){3}\d{1,3}/g, "[IP 已打码]")
      // Include compact MACs and labels such as MAC_001122334455 on legacy WebViews.
      .replace(/(^|[^a-z\d])(?:[a-f\d]{12}|(?:[a-f\d]{4}[-.]){2}[a-f\d]{4}|(?:[a-f\d]{2}[:-]){5}[a-f\d]{2})(?![a-f\d])/gi, "$1[MAC 已打码]")
      .replace(/(?:[a-f\d]{0,4}:){2,}[a-f\d:.]*(?:%[\w.-]+)?/gi, value => {
        try { new URL("http://[" + value.split("%")[0] + "]/"); return "[IP 已打码]"; }
        catch { return value; }
      })).join("")
      .replace(/\b(?:[a-z0-9_-]+\.)+(?:local|lan|internal|home|intranet|[a-z]{2,20})\.?\b/gi, "[主机名已打码]");
  }
  return result.trim();
}

export function prepareHandoff(input: HandoffInput): HandoffDraft {
  const question = input.suggestedQuestion || "请按优先级给出只读复核步骤，区分实测结果和待核对事项。";
  const make = (masked: boolean) => [
    scrubAIText(question, masked, input.privateValues).slice(0, 168),
    "【" + scrubAIText(input.moduleName, masked, input.privateValues).slice(0, 40) + "】",
    scrubAIText(input.summaryText, masked, input.privateValues).slice(0, 2100),
  ].join("\n\n");
  return { moduleName: input.moduleName, plain: make(false), masked: make(true), privateValues: input.privateValues || [] };
}

export function clearRecentHandoffs() {
  recent = [];
  if (typeof window !== "undefined") window.dispatchEvent(new Event(RECENT_EVENT));
}

export function rememberHandoff(input: HandoffInput) {
  if (!input.summaryText.trim()) return;
  const entry = prepareHandoff(input);
  const same = recent.filter(item => item.moduleName === entry.moduleName)[0];
  if (same?.plain === entry.plain && same.masked === entry.masked) return entry;
  recent = [entry, ...recent.filter(item => item.moduleName !== entry.moduleName)].slice(0, 3);
  if (typeof window !== "undefined") window.dispatchEvent(new Event(RECENT_EVENT));
  return entry;
}

export function askHandoff(input: HandoffInput) {
  const entry = rememberHandoff(input);
  if (entry) window.dispatchEvent(new CustomEvent(AI_HANDOFF_EVENT, { detail: entry }));
}

export function AskAIButton({moduleName, summaryText, suggestedQuestion, privateValues, disabled = false}: HandoffInput & {disabled?: boolean}) {
  const privateKey = JSON.stringify(privateValues || []);
  useEffect(() => {
    if (!disabled) rememberHandoff({moduleName, summaryText, suggestedQuestion, privateValues: JSON.parse(privateKey)});
  }, [moduleName, summaryText, suggestedQuestion, privateKey, disabled]);
  if (!summaryText.trim() && !disabled) return null;
  return <button type="button" disabled={disabled} onClick={() => askHandoff({moduleName, summaryText, suggestedQuestion, privateValues})}>交给 AI 分析</button>;
}

export function AIRecentButton({onPick}: {onPick: (entry: HandoffDraft) => void}) {
  const [items, setItems] = useState(() => recent);
  useEffect(() => {
    const update = () => setItems(recent);
    window.addEventListener(RECENT_EVENT, update);
    update();
    return () => window.removeEventListener(RECENT_EVENT, update);
  }, []);
  return <>{items.slice(0, 1).map(entry =>
    <button type="button" key={entry.moduleName} onClick={() => onPick(entry)}>带入刚才的「{entry.moduleName}」结果</button>
  )}</>;
}

// Classify locally. Never include reset response text, serials or device credentials.
export function recoveryOutcomeSummary(statuses: readonly string[]): string {
  const counts = {accepted:0, rejected:0, pending:0, materials:0, skipped:0, other:0};
  for (const status of statuses) {
    if (!status || /正在|处理中|提交中|核对并|读取申请/.test(status)) continue;
    if (/拒绝|拒收|未接受|rejected/i.test(status)) counts.rejected++;
    else if (/超时|待核对|未确认|未收到|timeout|unconfirmed/i.test(status)) counts.pending++;
    else if (/已取得二维码|二维码已取得/.test(status)) counts.materials++;
    else if (/跳过/.test(status)) counts.skipped++;
    else if (/已受理|^受理|success/i.test(status)) counts.accepted++;
    else counts.other++;
  }
  return [
    [counts.accepted,"设备已受理"], [counts.rejected,"设备明确拒绝"], [counts.pending,"结果待核对"],
    [counts.materials,"已取得官方材料"], [counts.skipped,"跳过"], [counts.other,"其他未完成"],
  ].filter(([count])=>count).map(([count,label])=>label+" "+count+" 台").join(" · ");
}
