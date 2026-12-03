// SPDX-License-Identifier: GPL-3.0-only
export function passwordHint(password: string) {
  const groups = [/[a-z]/, /[A-Z]/, /[0-9]/, /[^A-Za-z0-9\s]/].filter(pattern => pattern.test(password)).length;
  return "使用 8–16 字节，建议混合大小写字母、数字和符号中的至少三类。" +
    (password ? "当前已用 " + groups + " 类。" : "");
}
