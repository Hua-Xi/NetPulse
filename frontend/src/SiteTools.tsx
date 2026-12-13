import { AskAIButton } from "./aiHandoff";
import { normalizeCIDRInput, normalizeNetworkInput, networkTextInput } from "./networkInput";
import {currentSubnet24} from "./localNetwork";
import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { Dialog, useDecision, usePageExit } from "./Dialog";
import { presentedText } from "./sharePrivacy";
import { Icon } from "./Icon";
import { errorText, readLocal } from "./format";
import "./sites.css";
type Site = Awaited<ReturnType<typeof api.Projects>>[number];
export function SiteSelector({
  notify,
}: {
  notify: (s: string, b?: boolean) => void;
}) {
  const [sites, set] = useState<Site[]>([]),
    [active, select] = useState(() => document.documentElement.dataset.siteID || "default"),
    [catalogError, setCatalogError] = useState(""),
    [edit, show] = useState(""),
    [name, n] = useState(""),
    [note, m] = useState(""),
    [importError, setImportError] = useState(""),
    [busy, lock] = useState(false);
  const ask = useDecision();
  const exit = usePageExit();
  const siteRead = useRef(0);
  async function load() {
    const generation = ++siteRead.current;
    try {
      const [rows, id] = await readLocal(Promise.all([api.Projects(), api.CurrentProject()]));
      if (generation !== siteRead.current) return;
      if (!Array.isArray(rows) || !id || typeof id !== "string" ||
          !rows.every(row => row && typeof row.id === "string" && typeof row.name === "string")) {
        throw Error("现场列表不完整");
      }
      set(rows);
      select(id);
      if (!rows.some(row => row.id === id)) throw Error("列表中找不到当前现场，请检查现场数据目录。");
      setCatalogError("");
    } catch (e) {
      if (generation !== siteRead.current) return;
      setCatalogError(errorText(e));
      throw e;
    }
  }
  useEffect(() => {
    if (window.go?.main?.App) void load().catch(() => { /* Visible in the selector and management dialog. */ });
    return () => { siteRead.current++; };
  }, [notify]);
  async function run(f: () => Promise<void>, onError: (message: string) => void = notify) {
    lock(true);
    setImportError("");
    try {
      await f();
    } catch (e) {
      onError(errorText(e));
    } finally {
      lock(false);
    }
  }
  async function switchTo(id: string) {
    if (!(await ask("切换现场会关闭当前会话并重新打开窗口。确定切换？"))) return;
    if (exit?.current && !(await exit.current())) return;
    await api.SwitchProject(id);
  }
  async function finishChange(success: string) {
    show("");
    try {
      await load();
      notify(success, false);
    } catch (e) {
      notify(success + "，但重新读取现场列表失败。可再次打开现场管理刷新。" + String(e));
    }
  }
  function start(k: string) {
    const s = sites.find((v) => v.id === active);
    setImportError("");
    show(k);
    n(k === "重命名" ? s?.name || "" : "");
    m(k === "重命名" ? s?.siteNote || "" : "");
  }
  return (
    <div className="site-switch">
      <select
        aria-label="当前现场"
        title={catalogError || undefined}
        disabled={busy || !sites.length}
        value={active}
        onChange={(e) => void run(() => switchTo(e.target.value))}
      >
        {!sites.some(site => site.id === active) && (
          <option value={active}>{catalogError ? "现场名称待核实" : "正在读取现场…"}</option>
        )}
        {sites.map(v => (
          <option key={v.id} value={v.id}>{v.name}{catalogError && v.id === active ? "（待核实）" : ""}</option>
        ))}
      </select>
      <button
        title="现场管理"
        aria-label="现场管理"
        disabled={busy}
        onClick={() => {
          start("现场管理");
          void load().catch(e => notify("读取现场列表失败。" + String(e)));
        }}
      >
        <Icon name="folder" size={14} />
      </button>
      {edit && (
        <Dialog title={edit} close={() => show("")}>
          {edit === "现场管理" ? (
            <div className="site-actions">
              {catalogError && <p role="alert">现场列表未能确认。{catalogError}</p>}
              <button onClick={() => start("新建现场")}>新建</button>
              <button disabled={!!catalogError || !sites.some(s => s.id === active)} onClick={() => start("重命名")}>重命名</button>
              <button
                disabled={busy}
                onClick={() =>
                  void run(async () => {
                    const p = await api.ExportProject();
                    if (p) notify("已保存现场交接包：" + p, false);
                  })
                }
              >
                导出交接包
              </button>
              <button
                disabled={busy}
                onClick={() =>
                  void run(async () => {
                    const id = await api.ImportProject();
                    if (id) {
                      await finishChange("已导入为新现场");
                    }
                  }, setImportError)
                }
              >
                导入为新现场
              </button>
            </div>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void run(async () => {
                  if (edit === "重命名") await api.RenameProject(name, note);
                  else await api.CreateProject(name, note);
                  await finishChange(edit === "重命名" ? "现场已重命名" : "新现场已创建");
                });
              }}
            >
              <label>
                现场名称
                <input
                  required
                  maxLength={80}
                  value={name}
                  onChange={(e) => n(e.target.value)}
                />
              </label>
              <label>
                现场备注
                <textarea
                  maxLength={512}
                  value={note}
                  onChange={(e) => m(e.target.value)}
                />
              </label>
              <button disabled={busy}>保存</button>
            </form>
          )}
          {edit === "现场管理" && importError && (
            <p role="alert">导入现场失败。{importError}</p>
          )}
        </Dialog>
      )}
    </div>
  );
}
const labels: Record<string, string> = {
  local: "本机",
  neighbor: "邻居缓存待核实",
  gateway: "网关",
  online: "在线已识别",
  historical: "历史占用",
  conflict: "IP 冲突",
  reserved: "手动预留",
  free: "待查占用",
};
type Matrix = Awaited<ReturnType<typeof api.ReadIPAM>>;
export function IPAMPage({
  wire,
  ping,
  notify,
}: {
  wire: (ip: string) => void;
  ping: (ip: string) => void;
  notify: (s: string, b?: boolean) => void;
}) {
  const [cidr, set] = useState(""),
    [data, got] = useState<Matrix>(),
    [ip, choose] = useState(""),
    [note, edit] = useState(""),
    [reserved, hold] = useState(false),
    [busy, lock] = useState(false);
  const generation=useRef(0);
  const [networkHint,hint]=useState("");
  useEffect(()=>{
    const token=++generation.current;
    lock(true);
    (async()=>{
      try{
        const local=await currentSubnet24();
        if(token!==generation.current)return;
        set(local);
        const result=await api.ReadIPAM(local);
        if(token===generation.current)got(result);
      }catch(e){if(token===generation.current)hint(errorText(e))}
      finally{if(token===generation.current)lock(false)}
    })();
    return ()=>{generation.current++};
  },[]);
  const cell = data?.cells.find((c) => c.ip === ip);
  async function load(save = false) {
    if (busy) return;
    const token=++generation.current;hint("");lock(true);
    let saved = false;
    try {
      if (save && cell) {
        await api.SaveIPAM({ ip: cell.ip, note, reserved });
        saved = true;
      }
      const m = await api.ReadIPAM(save ? data!.cidr : normalizeCIDRInput(cidr));
      if(token!==generation.current)return;
      set(m.cidr);got(m);
      choose("");
    } catch (e) {
      if(token===generation.current){
        if (save && !saved) {
          notify("地址记录未保存。" + errorText(e));
        } else {
          got(undefined);
          choose("");
          hint(saved ? "地址记录已保存，但刷新失败。请点「查看地址矩阵」重读记录。" : errorText(e));
        }
      }
    } finally {
      if(token===generation.current)lock(false);
    }
  }
  return (
    <section className="panel rel">
      <form
        className="site-actions"
        onSubmit={(e) => {
          e.preventDefault();
          void load();
        }}
      >
        <label>
          IPv4 /24 网段
          <input {...networkTextInput} value={cidr} placeholder="输入 IPv4 /24 网段" onChange={(e) => {
            generation.current++;lock(false);hint("");got(undefined);choose("");
            set(normalizeNetworkInput(e.target.value));
          }} />
        </label>
        <button className="primary" disabled={busy}>
          查看地址矩阵
        </button>
      </form>
      {networkHint && <p role="status">{networkHint}</p>}
      {data && (
        <>
          <div className={"overview-bar " + (data.warning ? "warn" : "info")}>
            {data.cidr} · 有占用或预留记录 {data.used} · 待查占用 {data.free} · 记录占比{" "}
            {data.percent}% {data.warning && "网段地址池即将耗尽"}
          </div>
          <p className="muted">矩阵汇总本机与现场记录。未记录的地址也可能在使用，分配前请查占用。</p>
          <AskAIButton moduleName="IPAM 地址矩阵" summaryText={"有占用或预留记录 "+data.used+" 个 · 待查占用 "+data.free+" 个，不能直接判定空闲 · 记录占比 "+data.percent+"%"+(data.warning?" · 地址池接近耗尽":"")}/>
          <div className="ipam-legend">
            {Object.entries(labels).map(([k, v]) => (
              <span key={k} data-state={k}>
                {v}
              </span>
            ))}
          </div>
          <div className="ipam-grid">
            {data.cells.map((c) => (
              <button
                key={c.ip}
                data-state={c.status}
                aria-label={c.ip + " " + labels[c.status]}
                title={labels[c.status] + " · " + c.ip}
                onClick={() => {
                  choose(c.ip);
                  edit(c.note);
                  hold(c.reserved);
                }}
              >
                <span className="last-byte">{c.ip.split(".")[3]}</span>
              </button>
            ))}
          </div>
        </>
      )}
      {cell && (
        <Dialog
          title={cell.ip + " · " + labels[cell.status]}
          close={() => { if (!busy) choose(""); }}
        >
          <p>
            {cell.name} {cell.mac}
          </p>
          <p>
            {cell.evidence} {cell.seen}
          </p>
          {cell.ledger?.map((item, i) => <p key={i}>{[item.mac, item.serial, item.model, item.spot].filter(Boolean).join(" · ")}</p>)}
              <label>
            备注
            <input
              value={note}
              maxLength={128}
              disabled={busy}
              onChange={(e) => edit(e.target.value)}
            />
          </label>
          <label>
            <input
              type="checkbox"
              checked={reserved}
              disabled={busy}
              onChange={(e) => hold(e.target.checked)}
            />
            手动预留
          </label>
          <footer>
            <button
              onClick={() =>
                void navigator.clipboard
                  .writeText(presentedText(ip))
                  .then(() => notify("已复制地址", false))
                  .catch((e) => notify(String(e)))
              }
            >
              复制 IP
            </button>
            <button disabled={busy} onClick={() => ping(ip)}>测延迟</button>
            <button disabled={busy} onClick={() => wire(ip)}>声光寻线</button>
            <button disabled={busy} onClick={() => void load(true)}>
              保存
            </button>
          </footer>
        </Dialog>
      )}
    </section>
  );
}
type Diagnosis = Awaited<ReturnType<typeof api.RunBlame>>;
type Echo = { sent: number; received: number; spreadMs: number };
function echoState(v: Echo) {
  return !v.sent
    ? "未测"
    : !v.received
      ? "异常"
      : v.received < v.sent || v.spreadMs > 20
        ? "抖动"
        : "正常";
}
function Layer({ state, title }: { state: string; title: string }) {
  return (
    <dt>
      <span className="layer-status" data-level={state}>
        {state}
      </span>
      {title}
    </dt>
  );
}
export function BlamePage({
  notify,
}: {
  notify: (s: string, b?: boolean) => void;
}) {
  const [target, set] = useState(""),
    [r, got] = useState<Diagnosis>(),
    [error, setError] = useState(""),
    [busy, lock] = useState(false);
  async function run() {
    lock(true);
    got(undefined);
    setError("");
    try {
      got(await api.RunBlame(target));
    } catch (e) {
      setError(errorText(e));
    } finally {
      lock(false);
    }
  }
  const ratio = (e: Diagnosis["local"]) =>
    e.sent
      ? e.received + "/" + e.sent + " 包，均值 " + e.meanMs.toFixed(2) + " ms"
      : "未测得";
  return (
    <section className="panel rel">
      <form
        className="site-actions"
        onSubmit={(e) => {
          e.preventDefault();
          void run();
        }}
      >
        <label>
          目标 IP、域名、URL 或 host:port
          <input
            required
            value={target}
            disabled={busy}
            onChange={(e) => { set(e.target.value); got(undefined); setError(""); }}
            placeholder="https://业务域名"
          />
        </label>
        <button className="primary" disabled={busy || !target.trim()}>
          开始分层诊断
        </button>
        {busy && (
          <button type="button" onClick={() => void api.StopBlame().catch((e) => setError(errorText(e)))}>
            停止
          </button>
        )}
      </form>
      {error && <p role="alert">{error}</p>}
      {r && (
        <>
          <div className="overview-bar">{r.conclusion}</div>
          <dl className="blame-steps">
            <Layer title="本机链路" state={echoState(r.local)} />
            <dd>
              {r.interface} · 网关 {r.gateway || "未知"} · {ratio(r.local)}
            </dd>
            <Layer
              title="解析与路径"
              state={!r.ips?.length ? "异常" : echoState(r.remote)}
            />
            <dd>
              {r.ips?.join(" / ")} · DNS {r.dnsMs.toFixed(2)} ms · 目标{" "}
              {ratio(r.remote)}
              <details>
                <summary>逐跳观测</summary>
                {r.hops?.map((h) => (
                  <div key={h.ttl}>
                    {h.ttl} · {h.address} · 丢包 {h.lossPercent}%
                  </div>
                ))}
              </details>
            </dd>
            <Layer title="TCP / TLS" state={r.connected ? "正常" : "异常"} />
            <dd>
              {r.connected ? "已建立连接" : "未连通"} · TCP {r.tcpMs.toFixed(2)}{" "}
              ms · TLS {r.tlsMs ? r.tlsMs.toFixed(2) + " ms" : "未测得"}
            </dd>
            <Layer
              title="业务响应"
              state={
                !r.http
                  ? r.error
                    ? "异常"
                    : "未测"
                  : r.http >= 400
                    ? "异常"
                    : r.ttfbMs > 1000
                      ? "偏慢"
                      : "正常"
              }
            />
            <dd>
              {r.http
                ? "HTTP " + r.http + " · 首字节 " + r.ttfbMs.toFixed(2) + " ms"
                : r.error || "仅核验端口"}
            </dd>
          </dl>
          <button
            onClick={() =>
              void navigator.clipboard
                .writeText(
                  presentedText(
                    [
                      "● " + r.target,
                      r.conclusion,
                      "网关 " + ratio(r.local) + " · 目标 " + ratio(r.remote),
                      "TCP " +
                        r.tcpMs.toFixed(2) +
                        " ms" +
                        (r.http
                          ? " · HTTP " +
                            r.http +
                            " · TTFB " +
                            r.ttfbMs.toFixed(2) +
                            " ms"
                          : ""),
                    ].join("\n"),
                  ),
                )
                .then(() => notify("已复制群聊简报", false))
                .catch((e) => notify(String(e)))
            }
          >
            复制微信群聊简报
          </button>
        </>
      )}
    </section>
  );
}
