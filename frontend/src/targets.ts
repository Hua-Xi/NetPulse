import rules from "../../data/ip_labels.json";

function punctuation(text: string) {
  return text
    .replace(/[！-～]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0))
    .replace(/[。｡]/g, ".")
    .replace(/[\u200b-\u200d\ufeff]/g, "")
    .replace(/\u3000/g, " ");
}
export function cleanTarget(value: string, protocol: string) {
  const s = punctuation(value)
    .trim()
    .replace(/\s*([.:/])\s*/g, "$1");
  if (!s) return "";
  if (!["icmp", "tcp", "mtr"].includes(protocol)) return s;
  if (/^https?:\/\//i.test(s) || /^[^\s/?#]+[/?#]/.test(s)) {
    try {
      return new URL(
        /^https?:\/\//i.test(s) ? s : "http://" + s,
      ).hostname.replace(/^\[|\]$/g, "");
    } catch {
      return s;
    }
  }
  return s.replace(/^\[([a-f0-9:%._-]+)\]$/i, "$1");
}
export function cleanTargetList(value: string) {
  return punctuation(value)
    .replace(/\s*([-/.])\s*/g, "$1")
    .split(/[\s,;、]+/)
    .filter(Boolean)
    .map((s) => (/^[A-Fa-f\d.:]+\/\d+$/.test(s) ? s : cleanTarget(s, "icmp")))
    .join("\n");
}
type Address = { value: bigint; bits: number };
function address(v: string): Address | undefined {
  const s = v.replace(/^\[|\]$/g, "").split("%")[0];
  if (s.includes(":")) {
    try {
      const normalized = new URL("http://[" + s + "]/").hostname.slice(1, -1),
        [l, r] = normalized.split("::"),
        left = l ? l.split(":") : [],
        right = r ? r.split(":") : [],
        words = [
          ...left,
          ...Array(8 - left.length - right.length).fill("0"),
          ...right,
        ];
      return {
        value: BigInt("0x" + words.map((w) => w.padStart(4, "0")).join("")),
        bits: 128,
      };
    } catch {
      return;
    }
  }
  const parts = s.split(".");
  if (parts.length !== 4 || parts.some((n) => !/^\d{1,3}$/.test(n) || +n > 255))
    return;
  return { value: parts.reduce((n, p) => (n << 8n) + BigInt(p), 0n), bits: 32 };
}
const prefixes = rules.flatMap((rule) =>
  rule.ranges.map((cidr) => {
    const [ip, n] = cidr.split("/");
    const a = address(ip)!;
    return {
      label: rule.label,
      tone: rule.tone,
      cidr,
      network: a.value,
      bits: a.bits,
      shift: BigInt(a.bits - Number(n)),
    };
  }),
);
export function ipLabel(target: string) {
  const a = address(cleanTarget(target, "icmp"));
  if (!a) return;
  return prefixes.find(
    (p) => p.bits === a.bits && p.network >> p.shift === a.value >> p.shift,
  );
}
export const proxyIP = (v: string) => ipLabel(v)?.cidr === "198.18.0.0/15";
