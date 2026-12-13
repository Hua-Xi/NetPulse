export type Project = { id: string; name: string; siteNote: string; createdAt?: string };
export type Adapter = {
  index?: number;
  dhcpServer?: string;
  leaseIP?: string;
  name: string;
  ip: string;
  prefix: number;
  gateway: string;
  transport?: string;
  networkId?: string;
  dns?: string[];
};
export type Network = { interfaces: Adapter[]; dns: string[]; mobilePaused?: boolean };
export type Probe = {
  unavailable?: boolean;
  online: boolean;
  method: string;
  ms: number;
  detail: string;
};
export type Stage = {
  name: string; ok: boolean; ms: number; detail: string;
  status?: "passed" | "failed" | "not_run" | "skipped" | "unavailable";
  summary?: string;
};
export type Device = {
  model?: string;
  linkPort?: string;
  linkIPv6?: string;
  kind?: string;
  macFromNeighbor?:boolean;
  ipConflict?: boolean;
  identityAmbiguous?: boolean;
  managementUrl?: string;
  serial?: string;
  firmware?: string;
  mask?: string;
  defaultGateway?: string;
  dhcp?: string;
  bootTime?: string;
  activated?: string;
  resetAbility?: string;
  httpPort?: string;
  sdkPort?: string;
  ip: string;
  mac: string;
  vendor: string;
  name: string;
  state: string;
  method: string;
};
export type Discovery = { devices: Device[]; warnings: string[] };
export type Cell = {
  ip: string;
  note: string;
  reserved: boolean;
  occupied: boolean;
  role?: "local" | "gateway";
};
export type Matrix = { cells: Cell[]; used: number; warning: boolean };
export type AP = {
  ssid: string;
  bssid: string;
  rssi: number;
  frequency: number;
};
export type Wifi = {
  permission: boolean;
  enabled: boolean;
  locationEnabled: boolean;
  status: string;
  current: AP | null;
  results: AP[];
  timestamp: number;
};
export type Manual = {
  id: string;
  vendor: string;
  title: string;
  commands: string[];
  notes: string;
};
export type Translation = {
  line: string;
  title: string;
  action: string;
  vendor: string;
};
export type Spec = { id: string; name: string };
export type Power = {
  grade: string;
  conclusion: string;
  marginDB: number;
  lossDB?: number;
  expectedDB?: number;
  deviationDB?: number;
  note: string;
};
export type Trace = {
  version: string;
  lengthM: number;
  lengthKnown: boolean;
  wavelengthNM: number;
  totalLossDB?: number;
  points: { m: number; db: number }[];
  warnings: string[];
  events: { number: number; m: number; kind: string; lossDB: number }[];
};
export type Estimate = {
  videoMbps: number;
  gbMargin: number;
  tenGbMargin: number;
  storageTB: number;
  retentionDays: number;
  poeW: number;
  poePercent: number;
  poeWarning: boolean;
};
export type Report = {
  title: string;
  text: string;
  publicText: string;
  at: string;
};
export interface Native {
  pickRecoveryXml?(): void;
  sharedRecoveryXml?(token: string): string;
  dismissSharedXml?(token: string, id: string): string;
  exportHikvision400?(challenge: string, serial: string, share: boolean): void;
  shareRecoveryXml?(base64: string, name: string): void;
  saveRecoveryFile?(kind: string, base64: string, name: string): void;
  scanPairQr?(): void;
  pickQrImage?(): void;
  saveHandoverImage?(png: string): void;
  saveCameraImage?(jpeg: string): void;
  saveQrImage?(png: string): void;
  openCameraHelp?(vendor: string): void;
  pickLinkDocument?(): void;
  pickRectifications?(): void;
  getLegacyPlaybooks?(): string;
  ackLegacyPlaybooks?(): boolean;
  getLegacyPlaybookStatus?(): string;
  importResume?(): void;
  exportResume?(json: string): void;
  importPlaybook?(): void;
  exportPlaybook?(json: string): void;
  sharePlaybook?(json: string): void;
  openDropURL?(url: string): void;
  pickDropFile?(): void;
  dropAction?(id: string, name: string, action: "install" | "save" | "recovery"): void;
  refreshBackgroundTasks?(): void;
  setDropDiscovery?(active: boolean): void;
  pickPlatformSheet?(): void;
  pickShareFile?(): void;
  readManagedSecret?(kind: string, scope: string): string;
  writeManagedSecret?(kind: string, scope: string, value: string): boolean;
  saveFieldDocument?(kind: string, base64: string, share: boolean): void;
  setRunningJobs?(jobs: string): void;
  exportCurrentSite?(): void;
  getPreference?(key: string): string;
  setPreference?(key: string, value: string): void;
  enableDiscovery?(): void;
  getNetwork?(): string;
  workbenchReady?(): void;
  getConnection(): string;
  getWifi(): string;
  requestWifiPermission(): void;
  scanWifi(): void;
  openWifiSettings?(): void;
  openLocationSettings(): void;
  copyText(text: string): void;
  exportSite(json: string): void;
  importSite(): void;
  openSor(): void;
  speak(text: string): void;
  stopSpeech(): void;
}
declare global {
  interface Window {
    NetPulseNative?: Native;
  }
}
