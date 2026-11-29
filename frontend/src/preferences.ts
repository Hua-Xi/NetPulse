import type { ProbeConfig } from "./types";
export type Theme = "dark" | "light";
export function getTheme(): Theme {
  try {
    return localStorage.getItem("netpulse.theme") === "light"
      ? "light"
      : "dark";
  } catch {
    return "dark";
  }
}
export function applyTheme(t: Theme) {
  document.documentElement.dataset.theme = t;
  try {
    localStorage.setItem("netpulse.theme", t);
  } catch {
    /* Storage may be disabled. */
  }
}
const keys = [
  "target",
  "protocol",
  "count",
  "intervalMs",
  "timeoutMs",
  "size",
  "ttl",
  "port",
] as const;
export function rememberProbe(c: ProbeConfig) {
  try {
    const obj = Object.fromEntries(keys.map((k) => [k, c[k]]));
    if (/^https?:/i.test(c.target)) {
      const u = new URL(c.target);
      u.username = "";
      u.password = "";
      u.search = "";
      u.hash = "";
      obj.target = u.href;
    }
    localStorage.setItem(probeKey(), JSON.stringify(obj));
  } catch {}
}
export function restoreProbe(defaults: ProbeConfig): ProbeConfig {
  try {
    const v = JSON.parse(localStorage.getItem(probeKey()) || "{}");
    if (!v || typeof v !== "object") return defaults;
    const out = { ...defaults };
    if (
      typeof v.target === "string" &&
      v.target.length &&
      v.target.length <= 2048
    )
      out.target = v.target;
    if (["icmp", "tcp", "http", "udp", "dns"].includes(v.protocol))
      out.protocol = v.protocol;
    const ranges = {
      count: [0, 100000],
      intervalMs: [50, 60000],
      timeoutMs: [100, 5000],
      size: [1, 65500],
      ttl: [1, 255],
      port: [1, 65535],
    };
    for (const key of Object.keys(ranges) as (keyof typeof ranges)[]) {
      if (
        Number.isInteger(v[key]) &&
        v[key] >= ranges[key][0] &&
        v[key] <= ranges[key][1]
      )
        out[key] = v[key];
    }
    return out;
  } catch {
    return defaults;
  }
}

function probeKey() {
  const id =
    typeof document !== "undefined"
      ? document.documentElement.dataset.siteID
      : "";
  return !id || id === "default" ? "netpulse.probe" : "netpulse.probe." + id;
}
