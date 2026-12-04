import { AskAIButton } from "./aiHandoff";
import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { speedtest } from "../wailsjs/go/models";
import { FieldBox, TaskButtons, useFieldTask } from "./field080";
import { presentedText } from "./sharePrivacy";
import { RouteLoad } from "./RouteLoad";

// Single-quote URLs in the PowerShell command preview, including embedded apostrophes.
function psArgument(value: string) {return "'"+value.replaceAll("'","''")+"'";}
export function BroadbandPanel({ command, gateway, change, masked, preferred }: {
  command: (s: string) => void;
  gateway: boolean;
  change: (gateway: boolean) => void;
  masked: boolean;
  preferred?: string;
}) {
  useEffect(() => { if (gateway) command(""); }, [gateway, command]);
  return <>
    <div className="rel-tabs" role="group" aria-label="外网 HTTP 测速方式">
      <button type="button" aria-pressed={!gateway} onClick={() => change(false)}>外网上下行测速</button>
      <button type="button" aria-pressed={gateway} onClick={() => change(true)}>单机测速 + 网关带载</button>
    </div>
{gateway ? <RouteLoad method="single" masked={masked} preferred={preferred}/> : <InternetSpeed command={command}/>}
  </>;
}

function InternetSpeed({ command }: { command: (s: string) => void }) {
  const [source, S] = useState("cloudflare"),
    [down, D] = useState(""),
    [up, U] = useState(""),
    [seconds, T] = useState(5),
    [streams, N] = useState(2),
    [exit, E] = useState(false), [queriedExit, rememberExit]=useState(false);
  useEffect(() => {
    command(
      "netpulse-cli speedtest -source " +
        source +
        " -seconds " +
        seconds +
        " -streams " +
        streams +
        (source === "custom"
          ? " -download " +
            psArgument(down) +
            (up ? " -upload " + psArgument(up) : "")
          : "") +
        (exit ? " -public-ip" : ""),
    );
  }, [command, source, seconds, streams, down, up, exit]);
  const job =
      useFieldTask<Awaited<ReturnType<typeof api.Broadband>>>("broadband"),
    r = job.result;
  return (
    <div className="field080">
      <p>
        实际传输数据来测带宽。每个方向单独计时，上传需要对方接口支持接收测试数据。
      </p>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          rememberExit(exit);
          void job.run(() =>
            api.Broadband(
              new speedtest.Config({
                source,
                downloadUrl: down,
                uploadUrl: up,
                seconds,
                streams,
                publicIp: exit,
              }),
            ),
          );
        }}
      >
        <fieldset disabled={job.busy} className="controls080">
          <label>
            测速源
            <select value={source} onChange={(e) => S(e.target.value)}>
              <option value="cloudflare">Cloudflare · 下载和上传</option>
              <option value="ovh">OVHcloud · 仅下载</option>
              <option value="custom">自定义 HTTP(S) 地址</option>
            </select>
          </label>
          {source === "custom" && (
            <>
              <label>
                下载地址
                <input
                  required
                  type="url"
                  value={down}
                  onChange={(e) => D(e.target.value)}
                />
              </label>
              <label>
                上传地址（可选）
                <input
                  type="url"
                  value={up}
                  onChange={(e) => U(e.target.value)}
                />
              </label>
            </>
          )}
          <label>
            每个方向秒数
            <input
              type="number"
              min="1"
              max="15"
              value={seconds}
              onChange={(e) => T(+e.target.value)}
            />
          </label>
          <label>
            并发路数
            <input
              type="number"
              min="1"
              max="4"
              value={streams}
              onChange={(e) => N(+e.target.value)}
            />
          </label>
          <label>
            <input
              type="checkbox"
              checked={exit}
              onChange={(e) => E(e.target.checked)}
            />
            同时查公网 IPv4 / IPv6 出口
          </label>
        </fieldset>
        <TaskButtons title="开始带宽测速" {...job} job="broadband" />
      </form>
      {r && (
        <>
          <div className="readouts">
            {[
              ["下行", r.download],
              ["上行", r.upload],
            ].map(([label, v]) => {
              const m = v as typeof r.download;
              return (
                <span key={String(label)}>
                  <strong>
                    {String(label)} {m.bytes > 0 ? m.mbps + " Mbps" : "未测得"}
                  </strong>{" "}
                  · {m.bytes} 字节 / {m.seconds} 秒 {m.note}
                </span>
              );
            })}
          </div>
          {queriedExit && (
            <p>
              公网 IPv4 {presentedText(r.ipv4 || "未取得")} · IPv6{" "}
              {presentedText(r.ipv6 || "未取得")}
            </p>
          )}
          <AskAIButton moduleName="外网 HTTP 测速" summaryText={"下行 "+r.download.mbps+" Mbps · 上行 "+r.upload.mbps+" Mbps · 下载 "+r.download.bytes+" 字节 · 上传 "+r.upload.bytes+" 字节"}/>
          <p>{r.note}</p>
        </>
      )}
    </div>
  );
}
export function DNSPanel({ seed }: { seed: string }) {
  const [host, H] = useState(seed || ""),
    j = useFieldTask<Awaited<ReturnType<typeof api.CompareDNS>>>("dnscompare");
  return (
    <FieldBox title="多 DNS / DoH 并发比武">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void j.run(() => api.CompareDNS(host.trim()));
        }}
      >
        <label>
          要对照的域名
          <input
            required
            value={host}
            onChange={(e) => H(e.target.value)}
            placeholder="例如 www.baidu.com"
          />
        </label>
        <TaskButtons title="同时查四路 DNS" {...j} job="dnscompare" />
      </form>
      {j.result && (
        <>
          <table>
            <thead>
              <tr>
                <th>解析器</th>
                <th>耗时</th>
                <th>返回地址</th>
                <th>说明</th>
              </tr>
            </thead>
            <tbody>
              {j.result.map((d) => (
                <tr key={d.source}>
                  <td>{d.source}</td>
                  <td>{d.ms} ms</td>
                  <td>{d.ips?.map(presentedText).join(" · ") || "—"}</td>
                  <td>{d.note}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <AskAIButton moduleName="DNS 与 DoH" summaryText={j.result.map((d,i)=>"解析器 "+(i+1)+" · "+d.ms+" ms · "+(d.ips?.length||0)+" 个地址").join("\n")}/>
          <p>
            同一域名可能因 CDN
            调度返回不同地址。遇到一条线路特别慢或独有异常地址时，再用另一条网络复查。
          </p>
        </>
      )}
    </FieldBox>
  );
}
export function CertificatePanel({ seed }: { seed: string }) {
  const [host, H] = useState(seed || ""),
    j = useFieldTask<Awaited<ReturnType<typeof api.CheckCertificate>>>("ssl"),
    r = j.result;
  return (
    <FieldBox title="HTTPS / SSL 证书到期体检">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void j.run(() => api.CheckCertificate(host.trim()));
        }}
      >
        <label>
          域名或主机:端口
          <input
            required
            value={host}
            onChange={(e) => H(e.target.value)}
            placeholder="例如 example.org:443"
          />
        </label>
        <TaskButtons title="读取证书" {...j} job="ssl" />
      </form>
      {r && (
        <>
          <div className="readouts">
            <span
              className={
                r.days < 7 || !r.matched || !r.trusted
                  ? "bad"
                  : r.days < 30
                    ? "warn"
                    : "good"
              }
            >
              {r.days < 0 ? "证书已过期" : "剩余 " + r.days + " 天"}
            </span>
            <span>域名{r.matched ? "匹配" : "不匹配"}</span>
            <span>信任链{r.trusted ? "通过" : "未通过"}</span>
          </div>
          <AskAIButton moduleName="TLS 证书" summaryText={"有效期剩余 "+r.days+" 天 · 主机名"+(r.matched?"匹配":"不匹配")+" · 信任链"+(r.trusted?"通过":"未通过")}/>
          <p>
            {presentedText(r.host)} · 颁发者 {r.issuer} · 截至 {r.expires}
          </p>
          <p>{r.note}</p>
        </>
      )}
    </FieldBox>
  );
}
type Stats = Awaited<ReturnType<typeof api.SocketSummary>>;
function Ranking({ title, rows,maskNames=false }: { maskNames?:boolean;title: string; rows: Stats["processes"] }) {
  const max = Math.max(1, ...(rows || []).map((x) => x.count));
  return (
    <div>
      <h3>{title}</h3>
      {rows?.length ? (
        rows.map((x, i) => (
          <div className="rank080" key={i}>
            <span>{maskNames?"进程 #"+(i+1):presentedText(x.name)}</span>
            <b>{x.count}</b>
            <i style={{ width: (100 * x.count) / max + "%" }} />
          </div>
        ))
      ) : (
        <small>本次没有记录</small>
      )}
    </div>
  );
}
export function SessionPanel({masked=false}:{masked?:boolean}) {
  const j = useFieldTask<Stats>(),
    r = j.result;
  useEffect(() => {
    void j.run(() => api.SocketSummary());
  }, []);
  let offset = 0;
  const groups = r
    ? ([
        ["已建立", r.states?.ESTABLISHED || 0, "var(--accent)"],
        ["监听", r.states?.LISTEN || 0, "var(--warning)"],
        ["TIME_WAIT", r.states?.TIME_WAIT || 0, "var(--danger)"],
        [
          "其他 TCP",
          Math.max(
            0,
            r.tcp -
              (r.states?.ESTABLISHED || 0) -
              (r.states?.LISTEN || 0) -
              (r.states?.TIME_WAIT || 0),
          ),
          "var(--muted)",
        ],
        ["UDP 端点", r.udp, "var(--info)"],
      ] as const)
    : [];
  return (
    <section className="panel rel field080">
      <header>
        <h2>本机会话状态</h2>
        <button
          disabled={j.busy}
          onClick={() => void j.run(() => api.SocketSummary())}
        >
          刷新会话统计
        </button>
      </header>
      {j.error && <p role="alert">{j.error}</p>}
      {r && (
        <>
          <div className="session-grid080">
            <div>
              <svg
                className="session-ring080"
                viewBox="0 0 120 120"
                aria-label="TCP 状态与 UDP 端点分布"
                role="img"
              >
                <circle
                  cx="60"
                  cy="60"
                  r="45"
                  fill="none"
                  stroke="var(--line)"
                  strokeWidth="12"
                />
                {groups.map(([s, n, c]) => {
                  const pct = r.total ? (100 * n) / r.total : 0,
                    off = offset;
                  offset += pct;
                  return (
                    pct > 0 && (
                      <circle
                        key={s}
                        cx="60"
                        cy="60"
                        r="45"
                        pathLength="100"
                        fill="none"
                        stroke={c}
                        strokeWidth="12"
                        strokeDasharray={pct + " " + (100 - pct)}
                        strokeDashoffset={-off}
                        transform="rotate(-90 60 60)"
                      />
                    )
                  );
                })}
                <text
                  x="60"
                  y="62"
                  textAnchor="middle"
                  fill="currentColor"
                  fontSize="20"
                >
                  {r.total}
                </text>
                <text
                  x="60"
                  y="78"
                  textAnchor="middle"
                  fill="currentColor"
                  fontSize="11"
                >
                  端点总计
                </text>
              </svg>
              <p>
                TCP {r.tcp} · UDP {r.udp}
              </p>
              <div className="legend080">
                {groups.map(([s, n, c]) => (
                  <span key={s}>
                    <i style={{ background: c }} />
                    {s} {n}
                  </span>
                ))}
              </div>
              <small>
                CLOSE_WAIT {r.states?.CLOSE_WAIT || 0} · SYN_SENT{" "}
                {r.states?.SYN_SENT || 0}
              </small>
            </div>
            <Ranking maskNames={masked} title="进程排行" rows={r.processes} />
            <Ranking title="远端端口排行" rows={r.services} />
          </div>
          {r.warnings?.map((s) => (
            <p key={s} className="warn">
              {s}
            </p>
          ))}
        </>
      )}
    </section>
  );
}
