import { version as packageVersion } from "../package.json";
import { cleanTarget } from "./targets";
import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { usePageExit } from "./Dialog";
import type {
  Mode,
  Environment,
  HistoryRecord,
  Session,
  ProbeConfig,
} from "./types";
import { api, initial, emptyStats, errorText } from "./format";
import { assistant } from "./Assistant";
import { restoreProbe, rememberProbe } from "./preferences";
// SQLite already has a 10 second query deadline. A disconnected desktop
// bridge must also let the operator retry, even if no response arrives.
async function readHistory<T>(query: Promise<T>) {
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

export function useWorkbench() {
  const [mode, updateMode] = useState<Mode>("home");
  const activePage = useRef(mode);
  const pageRevision = useRef(0);
  const historyRevision = useRef(0);
  const exit = usePageExit();
  const setMode = useCallback(async (next: Mode, onEnter?: () => void) => {
    if (next !== activePage.current && exit?.current && !(await exit.current())) return;
    if (activePage.current !== next) pageRevision.current++;
    activePage.current = next;
    updateMode(next);
    onEnter?.();
  }, [exit]);
  const [version, setVersion] = useState(packageVersion);
  const [config, setConfig] = useState<ProbeConfig>(() =>
    restoreProbe(initial),
  );
  useEffect(() => {
    if (config.target.trim()) rememberProbe(config);
  }, [config]);
  const [assistantOpen, setAssistantOpen] = useState(false),
    [aiTrigger, setAITrigger] = useState(0);
  const [wakeMAC, setWakeMAC] = useState("");
  useEffect(() => {
    const select = (e: Event) => {
      const mac = String((e as CustomEvent).detail);
      void setMode("wol", () => setWakeMAC(mac));
    };
    window.addEventListener("netpulse:select-wol", select);
    return () => window.removeEventListener("netpulse:select-wol", select);
  }, [setMode]);
  const [prefill, setPrefill] = useState<{ page: Mode; target: string }>();
  const [tunnel, setTunnel] = useState("");
  const [maxHops, setMaxHops] = useState(30);
  const [advanced, setAdvanced] = useState(false);
  const [session, setSession] = useState<Session>();
  const [selected, setSelected] = useState<Session>();
  const [environment, setEnvironment] = useState<Environment>();
  const [history, setHistory] = useState<HistoryRecord[]>([]);
  const [busy, setBusy] = useState(false);
  const [envBusy, setEnvBusy] = useState(false);
  const [historyBusy, setHistoryBusy] = useState(false);
  const [historyError, setHistoryError] = useState("");
  const [notice, setNotice] = useState<{ text: string; error: boolean }>();
  const [exportFormat, setExportFormat] = useState<"csv" | "json" | "html">(
    "csv",
  );
  const [nicDraft, setNicDraft] = useState<import("./FieldPages").Prefill>();
  const [scanID, setScanID] = useState("");
  const [operationCommand, setOperationCommand] = useState("");
  const [glossary, setGlossary] = useState<
    Record<string, { title: string; description: string }>
  >({});
  const running = session?.state === "running";
  const viewed = selected || session;
  const matching = viewed && viewed.kind === mode ? viewed : undefined;
  const [smoke, setSmoke] = useState(false),
    [robust, setRobust] = useState(true);
  const [playedRound, setPlayedRound] = useState<number>();
  const [changedHops, setChangedHops] = useState<number[]>([]);
  useEffect(() => {
    setPlayedRound(undefined);
    setChangedHops([]);
  }, [matching?.id, mode]);
  const played = matching?.playback?.find((f) => f.round === playedRound);
  const mtrView =
    played && matching
      ? { ...matching, hops: played.hops, round: played.round }
      : matching;
  const firstAddress =
    mode === "mtr"
      ? mtrView?.hops?.[0]?.address
      : matching?.samples?.slice(-1)[0]?.address;
  const lastTTL =
    mode === "ping" ? matching?.samples?.slice(-1)[0]?.ttl : undefined;
  useEffect(() => {
    let live = true;
    setTunnel("");
    if (assistant && matching?.id && firstAddress)
      void assistant
        .AITunnelHint(matching.id, playedRound || 0)
        .then((v) => {
          if (live) setTunnel(v);
        })
        .catch(() => {});
    return () => {
      live = false;
    };
  }, [matching?.id, firstAddress, lastTTL, playedRound]);
  const stats = matching?.stats || emptyStats;
  const setField = <K extends keyof ProbeConfig>(
    key: K,
    value: ProbeConfig[K],
  ) => setConfig((c) => ({ ...c, [key]: value }));
  const notify = useCallback(
    (text: string, error = true) => setNotice({ text, error }),
    [],
  );
  const refreshEnv = useCallback(async () => {
    if (!api) return;
    setEnvBusy(true);
    try {
      setEnvironment(await api.CheckEnvironment());
    } catch (e) {
      notify(errorText(e));
    } finally {
      setEnvBusy(false);
    }
  }, [notify]);
  const refreshHistory = useCallback(async () => {
    if (!api) return;
    const revision = ++historyRevision.current;
    setHistoryBusy(true);
    setHistoryError("");
    setHistory([]);
    try {
      const rows = await readHistory(api.ListHistory());
      if (revision !== historyRevision.current) return;
      if (!Array.isArray(rows) || rows.some(h => !h || !h.id || typeof h.kind !== "string" ||
          typeof h.target !== "string" || typeof h.startedAt !== "string")) {
        throw Error("本地记录格式不完整");
      }
      setHistory(rows);
    } catch (e) {
      if (revision === historyRevision.current)
        setHistoryError(errorText(e) || "无法读取本地记录");
    } finally {
      if (revision === historyRevision.current) setHistoryBusy(false);
    }
  }, []);
  useEffect(() => {
    if (api) {
      api
        .GetVersion()
        .then(setVersion)
        .catch(() => {});
      api
        .GetGlossary?.()
        .then(setGlossary)
        .catch(() => {});
      void refreshEnv();
    }
  }, [refreshEnv]);
  useEffect(() => {
    if (mode === "history" || mode === "home") void refreshHistory();
  }, [mode, refreshHistory]);
  useEffect(() => {
    if (!api || !session || session.state !== "running") return;
    let cancelled = false,
      timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const latest = await api!.GetSession(session.id);
        if (cancelled) return;
        setSession(latest);
        if (latest.state === "running") timer = setTimeout(poll, 750);
      } catch (e) {
        if (!cancelled) {
          notify(`读取探测结果失败：${errorText(e)}`);
          timer = setTimeout(poll, 1800);
        }
      }
    };
    timer = setTimeout(poll, 200);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [session?.id, session?.state, notify]);

  async function start(
    override?: string,
    afterStop = false,
    preset?: Partial<ProbeConfig>,
  ) {
    const current = override
      ? { ...config, target: override, protocol: "icmp" as const, ...preset }
      : { ...config };
    current.target = cleanTarget(
      current.target,
      mode === "mtr" ? "mtr" : current.protocol,
    );
    if (override || current.target !== config.target) setConfig(current);
    if (!api || (running && !afterStop) || busy) return;
    if (!current.target.trim())
      return notify("请填写目标主机、IP 地址或 HTTP URL。");
    if (current.count < 0 || current.count > 100000)
      return notify("探测次数应为 0–100000；0 表示持续探测。");
    if (current.intervalMs < 50 || current.intervalMs > 60000)
      return notify("探测间隔应为 50–60000 毫秒。");
    if (current.timeoutMs < 100 || current.timeoutMs > 5000)
      return notify("超时应为 100–5000 毫秒。");
    if (current.size < 1 || current.size > 65500)
      return notify("数据大小应为 1–65500 字节。");
    if (
      mode === "ping" &&
      current.protocol === "icmp" &&
      (current.ttl < 1 ||
        current.ttl > 255 ||
        current.tos < 0 ||
        current.tos > 255)
    )
      return notify("TTL 应为 1–255，TOS 应为 0–255。");
    if (
      mode === "ping" &&
      ["tcp", "udp", "dns"].includes(current.protocol) &&
      (current.port < 1 || current.port > 65535)
    )
      return notify("目标端口应为 1–65535。");
    if (mode === "mtr" && (maxHops < 1 || maxHops > 64))
      return notify("最大跳数应为 1–64。");
    setBusy(true);
    setNotice(undefined);
    try {
      const c = {
        ...current,
        target: current.target.trim(),
        source: current.source.trim(),
      };
      const id =
        mode === "mtr"
          ? await api.StartMTR({
              target: c.target,
              count: c.count,
              intervalMs: c.intervalMs,
              timeoutMs: c.timeoutMs,
              size: c.size,
              maxHops,
              source: c.source,
            })
          : await api.StartPing(c);
      setSelected(undefined);
      setSession(await api.GetSession(id));
    } catch (e) {
      notify(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  async function stop() {
    if (!api || !session || !running || busy) return;
    setBusy(true);
    try {
      await api.StopSession(session.id);
      setSession(await api.GetSession(session.id));
    } catch (e) {
      notify(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  async function exportSession(s: Session | undefined) {
    if (!api || !s) return;
    try {
      const path = await api.ExportSession(s.id, exportFormat);
      if (path) notify(`${exportFormat.toUpperCase()} 已保存：${path}`, false);
    } catch (e) {
      notify(errorText(e));
    }
  }
  async function loadHistory(id: string) {
    if (!api || historyBusy) return;
    const revision = ++historyRevision.current;
    const page = pageRevision.current;
    const current = () => revision === historyRevision.current && page === pageRevision.current;
    setHistoryBusy(true);
    try {
      const s = await readHistory(api.GetHistory(id));
      if (!current()) return;
      if (s?.id !== id) throw Error("这条记录无法核对，请刷新探测历史。");
      await setMode(
        (["ping", "mtr", "mtu", "size", "sweep"].includes(s.kind)
          ? s.kind
          : "ping") as Mode,
        () => setSelected(s),
      );
    } catch (e) {
      if (current()) notify(errorText(e));
    } finally {
      if (revision === historyRevision.current) setHistoryBusy(false);
    }
  }
  const command = useMemo(() => {
    const quote = (s: string) => "'" + s.replace(/'/g, "''") + "'";
    if (mode === "mtr")
      return `netpulse-cli mtr -target ${quote(config.target)} -count ${config.count} -interval ${config.intervalMs} -timeout ${config.timeoutMs} -max-hops ${maxHops} -size ${config.size}${config.source ? ` -source ${quote(config.source)}` : ""}`;
    if (mode === "matrix") return "在扫描快照中选择 2–8 条记录";
    if (mode === "topology") return "现场网络拓扑 · 本机 SQLite";
    if (mode === "baseline") return "netpulse-cli baseline -compare";
    if (mode === "toolbox") return "netpulse-cli toolbox ports";
    if (mode === "scanner") return operationCommand;
    if (mode === "environment") return "netpulse-cli env";
    if (mode === "netcard") return "netpulse-cli netcard";
    if (mode === "monitor")
      return "netpulse-cli monitor -target 127.0.0.1 -seconds 5";
    if (mode === "history") return "历史记录保存在本机 SQLite 数据库中";
    if (mode === "mtu" || mode === "size" || mode === "sweep")
      return operationCommand;
    const protocolCommand = {
      icmp: "ping",
      tcp: "tcping",
      http: "http",
      udp: "udp",
      dns: "dns",
    }[config.protocol];
    return `netpulse-cli ${protocolCommand} -target ${quote(config.target)} -count ${config.count} -interval ${config.intervalMs} -timeout ${config.timeoutMs}${["tcp", "udp", "dns"].includes(config.protocol) ? ` -port ${config.port}` : ""}${config.protocol === "icmp" ? ` -size ${config.size} -ttl ${config.ttl} -tos ${config.tos}${config.df ? " -df" : ""}${config.reverseDns ? " -reverse-dns" : ""}${config.autoTcpFallback ? ` -auto-tcp -fallback-after ${config.fallbackAfter} -fallback-ports ${quote((config.fallbackPorts || []).join(","))}` : ""}` : ""}${config.protocol === "http" && config.keyword ? ` -keyword ${quote(config.keyword)}` : ""}${config.protocol === "udp" ? ` -payload ${quote(config.udpPayload || "")}` : ""}${config.protocol === "dns" ? ` -dns-name ${quote(config.dnsName || "example.com")} -dns-type ${config.dnsType || "A"}` : ""}${config.source && config.protocol !== "http" ? ` -source ${quote(config.source)}` : ""}`;
  }, [config, mode, maxHops, operationCommand]);

  return {
    played,
    viewed,
    advanced,
    aiTrigger,
    assistantOpen,
    busy,
    changedHops,
    command,
    config,
    envBusy,
    environment,
    exportFormat,
    exportSession,
    glossary,
    history,
    historyBusy,
    historyError,
    loadHistory,
    matching,
    maxHops,
    mode,
    mtrView,
    nicDraft,
    notice,
    notify,
    operationCommand,
    playedRound,
    prefill,
    refreshEnv,
    refreshHistory,
    robust,
    running,
    scanID,
    selected,
    session,
    setAITrigger,
    setAdvanced,
    setAssistantOpen,
    setBusy,
    setChangedHops,
    setConfig,
    setEnvBusy,
    setEnvironment,
    setExportFormat,
    setField,
    setGlossary,
    setHistory,
    setHistoryBusy,
    setMaxHops,
    setMode,
    setNicDraft,
    setNotice,
    setOperationCommand,
    setPlayedRound,
    setPrefill,
    setRobust,
    setScanID,
    setSelected,
    setSession,
    setSmoke,
    setTunnel,
    setVersion,
    setWakeMAC,
    smoke,
    start,
    stats,
    stop,
    tunnel,
    version,
    wakeMAC,
  };
}
export type Workbench = ReturnType<typeof useWorkbench>;
