// These counts mirror the scanner's address expansion before DNS resolution.
function ipv4(s: string) {
  const parts = s.split(".");
  return parts.length === 4 &&
    parts.every((n) => /^\d{1,3}$/.test(n) && +n <= 255)
    ? parts.reduce((n, v) => n * 256 + Number(v), 0)
    : NaN;
}
function ipv6(s: string) {
  try {
    const canonical = new URL("http://[" + s + "]/").hostname.slice(1, -1);
    const [l, r] = canonical.split("::");
    const left = l ? l.split(":") : [],
      right = r ? r.split(":") : [];
    const words = [
      ...left,
      ...Array(8 - left.length - right.length).fill("0"),
      ...right,
    ];
    return BigInt("0x" + words.map((h) => h.padStart(4, "0")).join(""));
  } catch {
    return undefined;
  }
}
export function hostEstimate(source: string): Set<string> | undefined {
  const result = new Set<string>();
  if (source.length > 64000) return;
  for (const token of source
    .trim()
    .split(/[\s,]+/)
    .filter(Boolean)) {
    if (token.includes(":")) {
      const [ip, prefix, ...extra] = token.split("/"),
        addr = ipv6(ip);
      if (
        extra.length ||
        addr === undefined ||
        (prefix !== undefined && !/^\d+$/.test(prefix))
      )
        return;
      const bits = prefix === undefined ? 128 : Number(prefix);
      if (bits < 116 || bits > 128) return;
      const count = 1n << BigInt(128 - bits),
        start = (addr / count) * count;
      for (let i = 0n; i < count; i++) {
        result.add("v6/" + (start + i));
        if (result.size > 4096) return;
      }
      continue;
    }
    let first = ipv4(token),
      last = first;
    if (token.includes("/")) {
      const [ip, bits, ...extra] = token.split("/");
      first = ipv4(ip);
      if (
        extra.length ||
        !/^\d+$/.test(bits) ||
        Number(bits) > 32 ||
        Number(bits) < 20 ||
        !Number.isFinite(first)
      )
        return;
      const count = 2 ** (32 - Number(bits));
      first = Math.floor(first / count) * count;
      last = first + count - 1;
      if (count >= 4) {
        first++;
        last--;
      }
    } else if (/^\d+\.\d+\.\d+\.\d+-/.test(token)) {
      const [a, b, ...extra] = token.split("-");
      if (extra.length || !b) return;
      first = ipv4(a);
      last = ipv4(b.includes(".") ? b : a.slice(0, a.lastIndexOf(".") + 1) + b);
    } else if (!Number.isFinite(first)) {
      if (
        /^[\d.]+$/.test(token) ||
        !/^([a-z\d](?:[a-z\d-]*[a-z\d])?\.)*[a-z\d](?:[a-z\d-]*[a-z\d])?$/i.test(
          token,
        )
      )
        return;
      result.add(token.toLowerCase());
      if (result.size > 4096) return;
      continue;
    }
    if (
      !Number.isFinite(first) ||
      !Number.isFinite(last) ||
      first > last ||
      last - first >= 4096
    )
      return;
    for (let i = first; i <= last; i++) {
      result.add(String(i));
      if (result.size > 4096) return;
    }
  }
  return result;
}
function portSet(s: string) {
  const ports = new Set<number>();
  if (s.length > 65536) return;
  for (const token of s.split(/[\s,]+/).filter(Boolean)) {
    if (!/^\d+(?:-\d+)?$/.test(token)) return;
    const [low, high = low] = token.split("-").map(Number);
    if (low < 1 || high > 65535 || low > high) return;
    for (let n = low; n <= high; n++) ports.add(n);
  }
  return ports;
}
export function estimateScan(
  targets: string,
  exclude: string,
  ports: string,
  excludePorts: string,
  hostsOnly: boolean,
) {
  const hosts = hostEstimate(targets),
    skip = hostEstimate(exclude);
  if (!hosts || !skip) return "目标范围待校验（每批最多 4096 台）";
  for (const k of skip) hosts.delete(k);
  if (hostsOnly) return "将向 " + hosts.size + " 台主机进行存活发现";
  const tcp = portSet(ports),
    omit = portSet(excludePorts);
  if (!tcp || !omit) return "端口范围待校验";
  for (const n of omit) tcp.delete(n);
  return (
    "将向 " +
    hosts.size +
    " 台主机测 " +
    tcp.size +
    " 个 TCP 端口（约 " +
    (hosts.size * tcp.size).toLocaleString("zh-CN") +
    " 次握手，域名按 1 台估算）"
  );
}
