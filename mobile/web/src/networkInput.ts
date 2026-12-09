// SPDX-License-Identifier: GPL-3.0-only

export function normalizeNetworkInput(value: string): string {
  return value.replace(/[\uFF01-\uFF5E\u3000\u3002]/g, ch => {
    const code = ch.charCodeAt(0);
    if (code === 0x3000) return " ";
    if (code === 0x3002) return ".";
    return String.fromCharCode(code - 0xFEE0);
  });
}

export function normalizeCIDRInput(value: string): string {
  return normalizeNetworkInput(value).trim().replace(/\s*\/\s*/g, "/");
}

export function parseSplitPrefix(value: string): number | undefined {
  const prefix = normalizeNetworkInput(value).trim();
  if (!prefix) return undefined;
  if (!/^\d+$/.test(prefix)) throw Error("细分前缀长度请输入整数。");
  const bits = Number(prefix);
  if (bits > 128) throw Error("细分前缀长度不能超过 128。");
  return bits;
}

export const networkTextInput = {
  autoCapitalize: "off",
  autoCorrect: "off",
  spellCheck: false,
};
