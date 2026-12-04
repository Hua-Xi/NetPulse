// SPDX-License-Identifier: GPL-3.0-only
export function askDiagnosticAI(kind: string, evidence: string) {
  const clean = evidence.replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g, "设备地址").slice(0, 4800);
  const prompt = "请根据这份" + kind + "结果，按优先级给出只读复核步骤。区分实测、配置上限和未上报项目，并说明证据能定位到哪一段。不要推断设备已经改过配置。\n\n" + clean;
  window.dispatchEvent(new CustomEvent("netpulse-diagnostic-ai", { detail: prompt }));
}
