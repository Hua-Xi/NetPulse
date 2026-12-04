export type Mode =
  | "printer"
  | "office"
  | "fiber"
  | "lanlink"
  | "remote"
  | "morse"
  | "selfcheck"
  | "playbook"
  | "branchTree"
  | "recovery"
  | "capture"
  | "switchcli"
  | "ping"
  | "mtr"
  | "environment"
  | "history"
  | "sweep"
  | "mtu"
  | "size"
  | "monitor"
  | "netcard"
  | "fieldserv"
  | "blackbox"
  | "handover"
  | "wifi"
  | "about"
  | "perf"
  | "traffic"
  | "cctv"
  | "radar"
  | "snmp"
  | "cable"
  | "blame"
  | "ipam"
  | "home"
  | "ai"
  | "discovery"
  | "inventory"
  | "ports"
  | "hosts"
  | "cidr"
  | "mac"
  | "wol"
  | "scanner"
  | "matrix"
  | "topology"
  | "toolbox"
  | "baseline";
export interface ProbeConfig {
  target: string;
  protocol: "icmp" | "tcp" | "http" | "udp" | "dns";
  port: number;
  count: number;
  intervalMs: number;
  timeoutMs: number;
  size: number;
  ttl: number;
  tos: number;
  df: boolean;
  source: string;
  reverseDns?: boolean;
  autoTcpFallback?: boolean;
  fallbackPorts?: number[];
  fallbackAfter?: number;
  udpPayload?: string;
  keyword?: string;
  dnsName?: string;
  dnsType?: string;
}
export interface Sample {
  seq: number;
  target: string;
  address: string;
  protocol: string;
  status: string;
  rttMs: number;
  time: string;
  error?: string;
  ttl?: number;
  responded?: boolean;
  dnsMs?: number;
  tcpMs?: number;
  tlsMs?: number;
  ttfbMs?: number;
  totalMs?: number;
  httpStatus?: number;
  certIssuer?: string;
  certDays?: number;
  keywordMatched?: boolean | null;
  hostname?: string;
  answers?: string[];
  fallback?: boolean;
  fallbackPort?: number;
  cause?: string;
  advice?: string;
}
export interface Stats {
  sent: number;
  received: number;
  lossPercent: number;
  minMs: number;
  maxMs: number;
  avgMs: number;
  jitterMs: number;
  p95Ms?: number;
}
export interface Hop {
  ttl: number;
  address: string;
  sent: number;
  received: number;
  lossPercent: number;
  lastMs: number;
  avgMs: number;
  bestMs: number;
  worstMs: number;
  status: string;
  p95Ms?: number;
  reached?: boolean;
}
export interface Session {
  config?: string;
  playback?: import("./Playback").MTRFrame[];
  mos?: number;
  grade?: string;
  id: string;
  kind: string;
  target: string;
  state: "running" | "completed" | "cancelled" | "failed";
  samples: Sample[];
  stats: Stats;
  hops: Hop[];
  error?: string;
  startedAt: string;
  storageWarning?: string;
  truncated?: boolean;
  mtuResult?: {
    mtu: number;
    payloadSize: number;
    verified: boolean;
    ceilingReached: boolean;
    reason: string;
    trials: { mtu: number; status: string; rttMs: number }[];
  };
  sizeResults?: { size: number; stats: Stats }[];
  sweepResults?: {
    address: string;
    online: boolean;
    status: string;
    rttMs: number;
    mac: string;
    vendor: string;
    error?: string;
  }[];
  routeChanges?: {
    round: number;
    ttl: number;
    from: string;
    to: string;
    time: string;
  }[];
  loopDetected?: boolean;
  round?: number;
}
export interface HistoryRecord {
  id: string;
  kind: string;
  target: string;
  state: string;
  startedAt: string;
  finishedAt?: string;
}
export interface PreferredNetwork {
  name: string;
  index: number;
  source: string;
  gateway: string;
  speed: number;
}
export interface Environment {
  preferredLink?: PreferredNetwork;
  os: string;
  arch: string;
  admin: boolean;
  hostname: string;
  goVersion: string;
  checkedAt: string;
  interfaces: {
    name: string;
    index: number;
    addresses: string[];
    mac: string;
    mtu: number;
    up: boolean;
    gateways?: string[];
    linkSpeedMbps?: number;
    receiveSpeedMbps?: number;
  }[];
  checks: { name: string; status: "ok" | "warn" | "info"; detail: string }[];
  capabilities: {
    icmp: boolean;
    ping: boolean;
    tcp: boolean;
    http: boolean;
    mtr: boolean;
  };
  dataDir: string;
}
export interface DesktopAPI {
  GetVersion(): Promise<string>;
  CheckEnvironment(): Promise<Environment>;
  StartPing(config: ProbeConfig): Promise<string>;
  StartMTR(config: {
    target: string;
    count: number;
    intervalMs: number;
    timeoutMs: number;
    size: number;
    maxHops: number;
    source: string;
  }): Promise<string>;
  StopSession(id: string): Promise<void>;
  GetSession(id: string): Promise<Session>;
  ListHistory(): Promise<HistoryRecord[]>;
  GetHistory(id: string): Promise<Session>;
  ExportSession(id: string, format: "csv" | "json" | "html"): Promise<string>;
  GetGlossary(): Promise<
    Record<string, { title: string; description: string }>
  >;
  StartMTU(config: {
    target: string;
    minMTU: number;
    maxMTU: number;
    timeoutMs: number;
    source: string;
  }): Promise<string>;
  StartSizeSweep(config: {
    target: string;
    startSize: number;
    endSize: number;
    step: number;
    count: number;
    timeoutMs: number;
    intervalMs: number;
    source: string;
  }): Promise<string>;
  StartSweep(config: {
    targets: string;
    concurrency: number;
    timeoutMs: number;
  }): Promise<string>;
}
declare global {
  interface Window {
    go?: { main?: { App?: DesktopAPI } };
  }
}
