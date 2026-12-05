/// <reference types="vite/client" />
import { OpenSourceMessage } from "./OpenSourceNotice";
import { AskAIButton } from "./aiHandoff";
import { useState, useEffect } from "react";
import {LogHelper,type LogTranslations} from "./SwitchChecks";
import license from "../../LICENSE?raw";
import qrReaderLicense from "../licenses/gozxing.txt?raw";
import qrWriterLicense from "../licenses/qrcode-generator.txt?raw";
import * as api from "../wailsjs/go/main/App";
import { presentedText } from "./sharePrivacy";
type State = Awaited<ReturnType<typeof api.FieldServiceState>>;
const defaults = { syslog: 514, tftp: 69, http: 8080, ntp:123, arp:0 };
export function FieldServices() {
  const [kind, choose] = useState<keyof typeof defaults>("syslog"),
    [port, p] = useState(514),
    [host, h] = useState("127.0.0.1"),
    [ips, setIPs] = useState<string[]>([]),
    [root, setRoot] = useState(""),
    [code,setCode]=useState(""),
    [singleClient,setSingleClient]=useState(false),
    [portConflict,setPortConflict]=useState(false),
    [nic,setNic]=useState(0),
    [adapters,setAdapters]=useState<{index:number;name:string}[]>([]),
    [dns,setDNS]=useState(false),
    [level, l] = useState(""),
    [key, k] = useState(""),
    [state, set] = useState<State>(),
    [busy, b] = useState(false),
    [msg, m] = useState(""),
    [translations,setTranslations] = useState<LogTranslations>();
  useEffect(() => {
    void api
      .FieldOptions()
      .then((o) => {
        const list=o.adapters || [];setAdapters(list);setNic(list[0]?.index||0);
        setIPs([
          ...new Set(
            (o.adapters || [])
              .flatMap((a) => (a.prefixes || []).map((x) => x.split("/")[0]))
              .filter((x) => x.includes(".") && x !== "127.0.0.1"),
          ),
        ]);
      })
      .catch((e) => m(String(e)));
  }, []);
  useEffect(() => {
    let alive = true;
    async function refresh() {
      try {
        const r = await api.FieldServiceState(kind);
        if (alive) set(r);
      } catch (e) {
        if (alive) m(String(e));
      }
    }
    void refresh();
    const id = setInterval(refresh, 1000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, [kind]);
  const active = !!state?.address,
    rows = (state?.logs || []).filter(
      (e) =>
        (!level || e.level === level) &&
        (e.peer + " " + e.text).toLowerCase().includes(key.toLowerCase()),
    );
  async function change(start: boolean) {
    b(true);
    m("");setPortConflict(false);
    try {
      if (start)
        set(
          await api.StartFieldService({
            kind,
            listen: host + ":" + port,
            root, singleClient:kind==="http" && singleClient, code:kind==="http"?code:"", interface:nic, compareDNS:dns,
          }),
        );
      else {
        await api.StopFieldService(kind);
        set(await api.FieldServiceState(kind));
      }
    } catch (e) {
      const conflict=kind==="ntp" && port===123 && /forbidden|address already in use|only one usage|10013|10048|占用或缺少权限/i.test(String(e));
      setPortConflict(conflict);
      m(conflict ? "123 端口已被 Windows 系统时间服务占用或缺少权限，可右键以管理员身份运行，或改用 1123 端口测试" : String(e));
    } finally {
      b(false);
    }
  }
  return (
    <section className="panel rel">
      <div className="rel-tabs">
        {(Object.keys(defaults) as (keyof typeof defaults)[]).map((x) => (
          <button
            key={x}
            disabled={busy}
            aria-pressed={x === kind}
            onClick={() => {
              choose(x);setPortConflict(false);setTranslations(undefined);
              p(defaults[x]);
              set(undefined);
              l("");
              m("");
            }}
          >
            {x==="arp"?"网关 ARP 哨兵":x==="ntp"?"NTP 校时":x.toUpperCase()}
          </button>
        ))}
      </div>
      <p className="overview-bar">
        {active ? "运行中 · " + state!.address : "已关闭"} ·{" "}
        {kind === "ntp" ? "最近 500 条校时记录" : kind==="arp"?"持续查看网关地址变化，可导出日志":kind === "syslog"
          ? "最多保留最近 500 条日志"
          : "已完成下载 " + (state?.downloads || 0) + " 次"}
      </p>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void change(!active);
        }}
      >
        <fieldset className="onsite-fields" disabled={busy || active}>
          {kind==="arp"?<>
            <label>盯哪张网卡<select value={nic} onChange={e=>setNic(+e.target.value)}>{adapters.map(a=><option key={a.index} value={a.index}>{a.name}</option>)}</select></label>
            <label><input type="checkbox" checked={dns} onChange={e=>setDNS(e.target.checked)}/>网关 MAC 变化时对比本机 DNS、公共 DNS 和 DoH</label>
          </>:<>
          <label>
            监听范围
            <select value={host} onChange={(e) => h(e.target.value)}>
              <option value="127.0.0.1">仅本机 · 127.0.0.1</option>
              {ips.map((ip) => (
                <option key={ip}>{ip}</option>
              ))}
            </select>
          </label>
          <label>
            端口
            <input
              type="number"
              min={1}
              max={65535}
              required
              value={port}
              onChange={(e) => {p(+e.target.value); setPortConflict(false);m("")}}
            />
          </label>
          </>}
          {kind==="ntp"&&<p>把摄像头的校时服务器填成所选网卡 IP。先确认这台电脑的时间准确。</p>}
          {kind==="http"&&<label>短路径<input placeholder="留空随机生成四位短码" maxLength={17} pattern="/?[a-zA-Z0-9_\-]{1,16}" value={code} onChange={e=>setCode(e.target.value)}/></label>}
          {kind==="http" && <label><input type="checkbox" checked={singleClient} onChange={e=>setSingleClient(e.target.checked)}/>仅首次访问有效（单次锁权）</label>}
          {(kind === "tftp" || kind==="http") && (
            <>
              <button
                type="button"
                onClick={() =>
                  void api
                    .PickShareRoot()
                    .then((v) => {
                      if (v) setRoot(v);
                    })
                    .catch((e) => m(String(e)))
                }
              >
                选择只读目录
              </button>{" "}
              <span>{root || "尚未选目录"}</span>
              <p>
                {kind === "tftp"
                  ? "该接口可达的客户端都可以下载目录内的文件。"
                  : singleClient ? "仅首位打开链接的浏览器可以下载，停服后失效。" : "停服前，多台设备可以重复打开链接下载。"}
              </p>
            </>
          )}
        </fieldset>
        <button className={active ? "" : "primary"} disabled={busy || (!active && (((kind === "tftp"||kind==="http") && !root) || (kind==="arp"&&!nic)))}>
          {active ? "停止服务" : "启动 " + (kind==="arp"?"网关哨兵":kind.toUpperCase())}
        </button>
        {portConflict && <div role="status" className="ntp-bind-hint">{msg} <button type="button" onClick={()=>{p(1123);m("");setPortConflict(false)}}>改用 1123 端口</button></div>}
      </form>
      {state?.url && (
        <button
          onClick={() =>
            void navigator.clipboard
              .writeText(state.url)
              .then(() => m("已复制访问链接"))
              .catch((e) => m(String(e)))
          }
        >
          复制访问链接
        </button>
      )}
      <div className="rel-toolbar field-log-filters">
        <label>
          级别
          <select value={level} onChange={(e) => l(e.target.value)}>
            {["", "Error", "Warn", "Info"].map((v) => (
              <option key={v} value={v}>
                {v || "全部"}
              </option>
            ))}
          </select>
        </label>
        <label>
          搜索日志
          <input value={key} onChange={(e) => k(e.target.value)} />
        </label>
        <button
          disabled={!rows.length}
          onClick={() =>
            void api
              .ExportServiceLog(kind, level, key)
              .then((v) => m(v ? "已保存 " + v : ""))
              .catch((e) => m(String(e)))
          }
        >
          导出筛选日志
        </button>
      </div>
      {kind==="syslog"&&<>
        <LogHelper lines={rows.map(r=>r.text)} onTranslations={setTranslations}/>
        {!!rows.length && <AskAIButton moduleName="Syslog 告警" summaryText={[
          "当前筛选 "+rows.length+" 条",
          ...["emergency","alert","critical","error","warn","warning","notice","info","debug"].map(severity=>{
            const count=rows.filter(row=>row.level.toLowerCase()===severity).length;
            return count ? severity+" "+count+" 条" : "";
          }),
        ].filter(Boolean).join("\n")}/>}
      </>}
      {rows.length ? (
        <div className="audit-scroll">
          <table className="field-log-table">
            <thead>
              <tr>
                <th>时间</th>
                <th>级别</th>
                <th>来源</th>
                <th>日志内容</th>
                {translations && <th>中文翻译</th>}
              </tr>
            </thead>
            <tbody>
              {rows
                .slice()
                .reverse()
                .map((e) => (
                  <tr key={e.sequence}>
                    <td>{e.time}</td>
                    <td
                      style={{
                        color:
                          e.level === "Error"
                            ? "var(--danger)"
                            : e.level === "Warn"
                              ? "var(--warning)"
                              : "var(--accent)",
                      }}
                    >
                      {e.level}
                    </td>
                    <td>{e.peer}</td>
                    <td>{e.text}</td>
                    {translations && <td>{[translations.get(e.text)?.title, translations.get(e.text)?.action].filter(Boolean).join(" · ") || "—"}</td>}
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p>暂无匹配日志</p>
      )}
      {!portConflict && <p role="status">{msg}</p>}
    </section>
  );
}
type Status = Awaited<ReturnType<typeof api.BlackboxStatus>>;
type Events = Awaited<ReturnType<typeof api.BlackboxEvents>>;
const modes: Record<string, string> = {
  running: "记录中",
  paused: "已暂停",
  stopped: "已停止",
  stale: "上次记录已中断",
};
export function Blackbox() {
  const [status, S] = useState<Status>(),
    [events, E] = useState<Events>([]),
    [night,setNight]=useState<Awaited<ReturnType<typeof api.BlackboxNight>>>(),
    [targets, T] = useState(""),
    [seconds, I] = useState(10),
    [days, D] = useState(7),
    [threshold, L] = useState(120),
    [hours, H] = useState(24),
    [msg, M] = useState(""),
    [busy, B] = useState(false);
  useEffect(() => {
    let live = true;
    void api
      .BlackboxStatus()
      .then((v) => {
        if (live && v?.config?.targets?.length) {
          T(v.config.targets.join("\n"));
          I(v.config.interval);
          D(v.config.days);
          L(v.config.threshold);
        }
      })
      .catch((e) => M(String(e)));
    return () => {
      live = false;
    };
  }, []);
  useEffect(() => {
    let live = true;
    async function poll() {
      try {
        const [s, e] = await Promise.all([
          api.BlackboxStatus(),
          api.BlackboxEvents(hours),
        ]);
        if (live) {
          S(s);
          E(e || []);
        }
      } catch (e) {
        if (live) M(String(e));
      }
    }
    void poll();
    const id = setInterval(poll, 5000);
    return () => {
      live = false;
      clearInterval(id);
    };
  }, [hours]);
  const active = status?.mode === "running";
  useEffect(()=>{let live=true,t=0;setNight(undefined);async function read(){try{const r=await api.BlackboxNight(hours);if(live)setNight(r)}catch(e){if(live)M(String(e))}finally{if(live)t=window.setTimeout(read,60000)}}void read();return()=>{live=false;clearTimeout(t)}},[hours]);
  async function toggle() {
    B(true);
    try {
      if (active) await api.StopBlackbox();
      else
        await api.StartBlackbox({
          targets: targets.trim().split(/[\s,，;；]+/),
          interval: seconds,
          days,
          threshold,
        });
      S(await api.BlackboxStatus());
      M("");
    } catch (e) {
      M(String(e));
    } finally {
      B(false);
    }
  }
  return (
    <section className="panel rel">
      <p className="overview-bar">
        {modes[status?.mode || "stopped"]} ·{" "}
        {status?.updated
          ? "最近采样或状态更新 " +
            new Date(status.updated * 1000).toLocaleString()
          : "等待首次采样"}
      </p>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void toggle();
        }}
      >
        <fieldset className="onsite-fields blackbox-fields" disabled={active || busy}>
          <label>
            关键目标（1–8 个 IP）
            <textarea
              required
              value={targets}
              onChange={(e) => T(e.target.value)}
              placeholder="每行一个网关、核心交换机或录像机 IP"
            />
          </label>
          <label>
            间隔（秒）
            <input
              required
              type="number"
              min={5}
              max={30}
              value={seconds}
              onChange={(e) => I(+e.target.value)}
            />
          </label>
          <label>
            保留天数
            <input
              required
              type="number"
              min={1}
              max={30}
              value={days}
              onChange={(e) => D(+e.target.value)}
            />
          </label>
          <label>
            高延迟阈值（ms）
            <input
              required
              type="number"
              min={1}
              max={5000}
              value={threshold}
              onChange={(e) => L(+e.target.value)}
            />
          </label>
        </fieldset>
        <button className="primary" disabled={busy}>
          {active ? "停止记录" : "开始记录"}
        </button>
      </form>
      {night?.day&&night?.night&&<section className="night-strip"><h3>白天与夜间红外时段</h3><p>白天 06–18 时 · 断线 {night.day.offline} 次，丢包 {night.day.loss} 次</p><p>夜间 18–06 时 · 断线 {night.night.offline} 次，丢包 {night.night.loss} 次</p><p>夜间占全部断线的 {night.nightPercent}%</p>{night.warning&&<b className="audit-alert">{night.warning}</b>}</section>}
      <div className="rel-toolbar">
        <label>
          时间范围
          <select value={hours} onChange={(e) => H(+e.target.value)}>
            <option value={24}>24 小时</option>
            <option value={168}>7 天</option>
          </select>
        </label>
        <button
          onClick={() =>
            void api
              .ExportBlackbox(hours)
              .then((v) => M(v ? "已保存 " + v : ""))
              .catch((e) => M(String(e)))
          }
        >
          导出完整故障时间轴
        </button>
        <button
          onClick={() =>
            void navigator.clipboard
              .writeText(
                presentedText(
                  [
                    "● 故障黑匣子 · 最近 " + hours + " 小时",
                    events.length
                      ? "最近一次 " + events[0].target + " · " + events[0].kind
                      : "未记录到故障段",
                    events.length
                      ? "最后异常 " +
                        new Date(events[0].end * 1000).toLocaleString()
                      : "记录状态 " + modes[status?.mode || "stopped"],
                  ].join("\n"),
                ),
              )
              .then(() => M("简报已复制"))
              .catch((e) => M(String(e)))
          }
        >
          复制微信群聊简报
        </button>
      </div>
      {events.length ? (
        <div className="audit-scroll">
          <p>最近 {events.length} 段异常 · 最多显示 250 段</p>
          <table>
            <thead>
              <tr>
                {[
                  "开始 / 最后观测",
                  "目标",
                  "故障",
                  "轮次",
                  "峰值 ms",
                  "最高丢包率",
                  "故障开始时的现场快照",
                ].map((t) => (
                  <th key={t}>{t}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {events.map((v, i) => (
                <tr key={i}>
                  <td>
                    {new Date(v.start * 1000).toLocaleString()} —{" "}
                    {new Date(v.end * 1000).toLocaleTimeString()}
                  </td>
                  <td>{v.target}</td>
                  <td>{v.kind}</td>
                  <td>{v.rounds}</td>
                  <td>{v.peakMs}</td>
                  <td>{v.lossPercent}%</td><td>{v.snapshot ? "网关 "+v.snapshot.gateway+" · 外网 "+v.snapshot.internet+" · 默认路由 "+(v.snapshot.routes??"未测到")+" · "+new Date(v.snapshot.at*1000).toLocaleTimeString() : "未留存"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p>此时段没有故障记录</p>
      )}
      <p role="status">{status?.error || msg}</p>
    </section>
  );
}
export function About({version}: {version: string}) {
  const [on, set] = useState(false),
    [busy, B] = useState(false),
    [msg, M] = useState("");
  useEffect(() => {
    void api
      .TrayEnabled()
      .then(set)
      .catch((e) => M(String(e)));
  }, []);
  return (
    <section className="panel rel">
      <h3>桌面设置</h3>
      <label>
        <input
          type="checkbox"
          checked={on}
          disabled={busy}
          onChange={async (e) => {
            const v = e.target.checked;
            B(true);
            try {
              await api.SetTrayEnabled(v);
              set(v);
              M("");
            } catch (e) {
              M(String(e));
            } finally {
              B(false);
            }
          }}
        />
        关闭主窗口时最小化到系统托盘
      </label>
      <p>
        启用后，关闭窗口仍会继续记录。右键托盘图标可以暂停、恢复黑匣子或彻底退出。
      </p>
      <p role="status">{msg}</p>
      <h3>关于 NetPulse 网脉 · V{version}</h3>
      <OpenSourceMessage />
      <p>
        本软件按 GNU 通用公共许可证第 3
        版（GPL-3.0）发布。你可以依照许可证使用、研究、修改和再分发本软件。软件按现状提供。
      </p>
      <details>
        <summary>查看完整开源许可证</summary>
        <pre style={{ whiteSpace: "pre-wrap" }}>{license}</pre>
      </details>
      <details>
        <summary>二维码读取和生成组件许可证</summary>
        <pre style={{ whiteSpace: "pre-wrap" }}>{qrReaderLicense}</pre>
        <pre style={{ whiteSpace: "pre-wrap" }}>{qrWriterLicense}</pre>
      </details>
      <p>DWG 读取使用 LibreDWG 和 @mlightcad/libredwg-web，转换在本机完成。</p>
    </section>
  );
}
