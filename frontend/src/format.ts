import type { DesktopAPI, ProbeConfig, Sample, Stats } from "./types";
export const api: DesktopAPI | undefined = window.go?.main?.App;
export const initial: ProbeConfig = {
  target: "127.0.0.1",
  protocol: "icmp",
  port: 443,
  count: 20,
  intervalMs: 1000,
  timeoutMs: 1000,
  size: 32,
  ttl: 64,
  tos: 0,
  df: false,
  source: "",
  reverseDns: false,
  autoTcpFallback: false,
  fallbackPorts: [443, 80],
  fallbackAfter: 3,
  udpPayload: "NetPulse",
  dnsName: "example.com",
  dnsType: "A",
  keyword: "",
};
export const emptyStats: Stats = {
  sent: 0,
  received: 0,
  lossPercent: 0,
  minMs: 0,
  maxMs: 0,
  avgMs: 0,
  jitterMs: 0,
};
export const stateNames: Record<string, string> = {
  running: "探测中",
  completed: "已完成",
  cancelled: "已停止",
  failed: "未完成",
};
export const statusNames: Record<string, string> = {
  success: "响应正常",
  ok: "响应正常",
  timeout: "响应超时",
  unreachable: "目标不可达",
  ttl_expired: "TTL 已耗尽",
  ttl_exceeded: "TTL 已耗尽",
  error: "探测失败",
  cancelled: "已取消",
};
export const number = (n: number | undefined, digits = 3) =>
  Number.isFinite(n) ? n!.toFixed(digits) : "—";
export const time = (s?: string) =>
  s && !Number.isNaN(Date.parse(s))
    ? new Date(s).toLocaleTimeString("zh-CN", { hour12: false })
    : "—";
export const date = (s?: string) =>
  s && !Number.isNaN(Date.parse(s))
    ? new Date(s).toLocaleString("zh-CN", { hour12: false })
    : "—";
// SQLite already has a 10 second query deadline. A disconnected desktop
// bridge must also let the operator retry, even if no response arrives.
export async function readLocal<T>(query: Promise<T>) {
  let timer = 0;
  try {
    return await Promise.race([
      query,
      new Promise<never>((_, reject) => {
        timer = window.setTimeout(() => reject(Error("读取本地记录超时")), 12000);
      }),
    ]);
  } finally {
    clearTimeout(timer);
  }
}

export const errorText = (e: unknown) => {
  const text = e instanceof Error ? e.message : String(e || "操作未完成，请稍后重试。");
  return text === "SQLite 不可用" ? "本机数据库暂时不可用，请检查数据目录和磁盘空间。" : text;
};
export const successful = (s: Sample) =>
  s.status === "success" || s.status === "ok";
