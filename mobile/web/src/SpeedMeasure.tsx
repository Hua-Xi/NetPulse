import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import { useEffect, useState } from "react";
import { RouteLoad } from "./RouteLoad";
import { request } from "./api";
import type { Network } from "./types";
import { Card, Field, Notice, Tabs, useJob } from "./ui";
import useMeasures from "./useMeasures";
import type { Task } from "./measureModel";
import "./measure.css";

type Transfer = { bytes: number; mbps: number; seconds: number; note?: string };
type HttpResult = {
  download: Transfer;
  upload: Transfer;
  latencyMs: number;
  jitterMs: number;
  samples: number;
  note: string;
};
type LanResult = { up?: Transfer; down?: Transfer };
type DNSRow = {
  source: string;
  ms: number;
  ips: string[] | null;
  note: string;
};
type Cert = {
  host: string;
  issuer: string;
  expires: string;
  days: number;
  matched: boolean;
  trusted: boolean;
  level: string;
  note: string;
};
type Ticket = { listen: string; token: string };

function Rate({
  label,
  v,
  masked,
}: {
  label: string;
  v?: Transfer;
  masked: boolean;
}) {
  if (!v) return null;
  return (
    <p>
      {label} ·{" "}
      {v.bytes > 0 ? (
        <>
          <strong>{v.mbps.toFixed(2)} Mbps</strong> ·{" "}
          {(v.bytes / 1048576).toFixed(2)} MiB / {v.seconds.toFixed(2)} 秒
        </>
      ) : (
        "无有效读数"
      )}
      {!masked && v.note && <small className="measure-detail">{v.note}</small>}
    </p>
  );
}
function Result({ task, masked }: { task: Task; masked: boolean }) {
  const result = task.result;
  if (task.running) return <Notice>正在测量…</Notice>;
  if (task.cancelled) return <Notice>已停止测量。</Notice>;
  if (task.error)
    return (
      <Notice>{masked ? "测量失败，详细原因已隐藏。" : task.error}</Notice>
    );
  if (!result) return null;
  if (task.kind === "http") {
    const r = result as HttpResult;
    return (
      <>
        <Rate label="下载" v={r.download} masked={masked} />
        <AskAIButton moduleName="外网 HTTP 测速" summaryText={"下行 "+r.download.mbps+" Mbps · 上行 "+r.upload.mbps+" Mbps · 空载延迟 "+r.latencyMs+" ms · 抖动 "+r.jitterMs+" ms · 响应 "+r.samples+" 次"}/>
        <Rate label="上传" v={r.upload} masked={masked} />
        <p>
          空载延迟 {r.samples ? r.latencyMs.toFixed(1) + " ms" : "未测到"} ·
          抖动 {r.samples > 1 ? r.jitterMs.toFixed(1) + " ms" : "样本不足"} ·{" "}
          {r.samples} 次回应
        </p>
        {!masked && <small>{r.note}</small>}
      </>
    );
  }
  if (task.kind === "dns")
    return (
      <div>
        <AskAIButton moduleName="DNS 与 DoH" summaryText={(result as DNSRow[]).map((r,i)=>"解析器 "+(i+1)+" · "+r.ms+" ms · "+(r.ips?.length||0)+" 个地址").join("\n")}/>
        {(result as DNSRow[]).map((r, i) => (
          <section key={i}>
            <strong>{masked ? "解析器 " + (i + 1) : r.source}</strong>
            <p>
              {r.ms.toFixed(1)} ms · {r.ips?.length || 0} 个地址
            </p>
            {!masked && (
              <p>
                {r.ips?.join("、")} {r.note}
              </p>
            )}
          </section>
        ))}
      </div>
    );
  if (task.kind === "tls") {
    const r = result as Cert;
    return (
      <>
        <p>
          {r.trusted ? "证书链可信" : "证书链未获信任"} ·{" "}
          {r.matched ? "主机名匹配" : "主机名不匹配"}
        </p>
        <p>
          到期 {r.expires} · 剩余 {r.days} 天
        </p>
        <AskAIButton moduleName="TLS 证书" summaryText={(r.trusted?"信任链通过":"信任链未通过")+" · 主机名"+(r.matched?"匹配":"不匹配")+" · 剩余 "+r.days+" 天"}/>
        {!masked && (
          <p>
            {r.host} · {r.issuer} · {r.note}
          </p>
        )}
      </>
    );
  }
  const r = result as LanResult;
  return (
    <>
      <Rate label="上行" v={r.up} masked={masked} />
      <Rate label="下行" v={r.down} masked={masked} />
      <AskAIButton moduleName="局域网点对点测速" summaryText={(r.up?"上行 "+r.up.mbps+" Mbps":"上行未测")+ " · "+(r.down?"下行 "+r.down.mbps+" Mbps":"下行未测")}/>
    </>
  );
}
export default function SpeedMeasure({ masked, gateway, change, preferred }: {
  masked: boolean; gateway: boolean; change(single: boolean): void; preferred?: string;
}) {
  return <>
    <div className="tabs lanbench-tabs" role="group" aria-label="外网 HTTP 测速方式">
      <button type="button" aria-pressed={!gateway} onClick={() => change(false)}>外网上下行测速</button>
      <button type="button" aria-pressed={gateway} onClick={() => change(true)}>单机测速 + 网关带载</button>
    </div>
    {gateway ? <RouteLoad method="single" masked={masked} preferred={preferred}/> : <InternetSpeed masked={masked}/>}
  </>;
}

function InternetSpeed({ masked }: { masked: boolean }) {
  const { status, problem, refresh } = useMeasures(),
    job = useJob();
  const [tab, setTab] = useState(0),
    [source, setSource] = useState("custom"),
    [down, setDown] = useState(""),
    [up, setUp] = useState("");
  const [seconds, setSeconds] = useState(3),
    [rate, setRate] = useState(20),
    [streams, setStreams] = useState(1);
  const [host, setHost] = useState(""),
    [server, setServer] = useState(""),
    [doh, setDoh] = useState(""),
    [tls, setTls] = useState("");
  const [bind, setBind] = useState(""),
    [port, setPort] = useState("0"),
    [peer, setPeer] = useState(""),
    [key, setKey] = useState(""),
    [direction, setDirection] = useState("both"),
    [ticket, setTicket] = useState<Ticket | null>(null);
  useEffect(() => {
    let alive = true;
    void request<Network>("interfaces")
      .then((n) => {
        const nic = n.interfaces.find((i) => i.ip.indexOf(":") < 0);
        if (alive && nic) setBind((v) => v || nic.ip);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);
  useEffect(() => {
    if (masked || !status?.lan.running) {
      setTicket(null);
      return;
    }
    let alive = true;
    void request<Ticket>("measure/lan-ticket", {})
      .then((t) => {
        if (alive) setTicket(t);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [masked, status?.lan.running, status?.lan.startedAt]);
  const launch = (name: string, args: unknown) =>
    job.run(async () => {
      await request("measure/" + name, args);
      await refresh();
    });
  const busy = job.busy || !!status?.speed.running;
  const common = (
    <div className="measure-params">
      <Field label="每方向测量秒数">
        <input
          type="number"
          min={1}
          max={tab === 0 ? 15 : 30}
          value={seconds}
          onChange={(e) => setSeconds(Number(e.target.value))}
        />
      </Field>
      <Field label="每方向限速（Mbps）">
        <input
          type="number"
          min={1}
          max={500}
          value={rate}
          onChange={(e) => setRate(Number(e.target.value))}
        />
      </Field>
    </div>
  );
  return (
    <div data-task-controls="speed lan-server" className="measure-page">
      <Tabs
        labels={["广域测速", "局域网双端", "DNS / DoH", "TLS 证书"]}
        value={tab}
        onChange={setTab}
      />
      <Card
        title={
          ["广域测速", "局域网 TCP 测速", "DNS / DoH 对照", "TLS 证书检查"][tab]
        }
      >
        {masked ? (
          <Notice>外发打码已隐藏地址、端点和配对口令。</Notice>
        ) : (
          <>
            {tab === 0 && (
              <>
                <Field label="测速来源">
                  <select
                    value={source}
                    onChange={(e) => setSource(e.target.value)}
                  >
                    <option value="custom">自选 HTTP(S) 端点</option>
                    <option value="cloudflare">Cloudflare（外网）</option>
                    <option value="ovh">OVHcloud（仅下载）</option>
                  </select>
                </Field>
                {source === "custom" && (
                  <>
                    <Field label="下载地址（GET）">
                      <input
                        {...networkTextInput}
                        type="text"
                        value={down}
                        onChange={(e) => setDown(e.target.value)}
                      />
                    </Field>
                    <Field label="上传地址（POST，可留空）">
                      <input
                        {...networkTextInput}
                        type="text"
                        value={up}
                        onChange={(e) => setUp(e.target.value)}
                      />
                    </Field>
                  </>
                )}
                {common}
                <Field label="并发连接数">
                  <input
                    type="number"
                    min={1}
                    max={4}
                    value={streams}
                    onChange={(e) => setStreams(Number(e.target.value))}
                  />
                </Field>
                <button
                  disabled={busy || (source === "custom" && !down.trim())}
                  onClick={() =>
                    launch("http", {
                      source,
                      downloadUrl: down.trim(),
                      uploadUrl: up.trim(),
                      seconds,
                      rateMbps: rate,
                      streams,
                    })
                  }
                >
                  开始测速
                </button>
              </>
            )}
            {tab === 1 && (
              <>
                <Field label="本机局域网 IP">
                  <input
                    {...networkTextInput}
                    value={bind}
                    onChange={(e) => setBind(normalizeNetworkInput(e.target.value))}
                  />
                </Field>
                <Field label="监听端口（0 为自动分配）">
                  <input
                    inputMode="numeric"
                    value={port}
                    onChange={(e) => setPort(normalizeNetworkInput(e.target.value))}
                  />
                </Field>
                {!status?.lan.running && (
                  <button
                    disabled={!bind || job.busy || !/^\d*$/.test(port) || Number(port)>65535}
                    onClick={() =>
                      launch("lan-start", {
                        ip: bind.trim(),
                        port: Number(port),
                        rateMbps: rate,
                      })
                    }
                  >
                    开启接收端
                  </button>
                )}
                {status?.lan.running && ticket && (
                  <div className="measure-ticket">
                    <p>
                      接收地址 <code>{ticket.listen}</code>
                    </p>
                    <p>
                      一次性口令 <code>{ticket.token}</code>
                    </p>
                  </div>
                )}
                <Field label="对端 IP:端口">
                  <input
                    {...networkTextInput}
                    value={peer}
                    placeholder="192.168.1.20:5201"
                    onChange={(e) => setPeer(normalizeNetworkInput(e.target.value))}
                  />
                </Field>
                <Field label="对端一次性口令">
                  <input
                    type="password"
                    value={key}
                    autoComplete="off"
                    onChange={(e) => setKey(e.target.value)}
                  />
                </Field>
                <Field label="方向">
                  <select
                    value={direction}
                    onChange={(e) => setDirection(e.target.value)}
                  >
                    <option value="both">双向</option>
                    <option value="up">上行</option>
                    <option value="down">下行</option>
                  </select>
                </Field>
                {common}
                <button
                  disabled={busy || !peer || !key}
                  onClick={() =>
                    launch("lan-client", {
                      config: {
                        target: peer.trim(),
                        seconds,
                        direction,
                        rateMbps: rate,
                      },
                      token: key.trim(),
                    })
                  }
                >
                  连接对端测速
                </button>
              </>
            )}
            {tab === 2 && (
              <>
                <Field label="待解析域名">
                  <input
                    {...networkTextInput}
                    value={host}
                    onChange={(e) => setHost(normalizeNetworkInput(e.target.value))}
                  />
                </Field>
                <Field label="DNS 服务器（IP 或 IP:端口）">
                  <input
                    {...networkTextInput}
                    value={server}
                    onChange={(e) => setServer(normalizeNetworkInput(e.target.value))}
                  />
                </Field>
                <Field label="DoH 地址（HTTPS）">
                  <input
                    {...networkTextInput}
                    value={doh}
                    type="text"
                    onChange={(e) => setDoh(e.target.value)}
                  />
                </Field>
                <p>两个服务器地址均留空时，使用手机当前 DNS。</p>
                <button
                  disabled={busy || !host.trim()}
                  onClick={() =>
                    launch("dns", {
                      host: host.trim(),
                      server: server.trim(),
                      dohUrl: doh.trim(),
                    })
                  }
                >
                  检查解析
                </button>
              </>
            )}
            {tab === 3 && (
              <>
                <Field label="HTTPS 主机或地址">
                  <input {...networkTextInput} value={tls} onChange={(e) => setTls(e.target.value)} />
                </Field>
                <button
                  disabled={busy || !tls.trim()}
                  onClick={() => launch("tls", { target: tls.trim() })}
                >
                  检查证书
                </button>
              </>
            )}
          </>
        )}
        {status?.speed.running && (
          <button disabled={job.busy} onClick={() => launch("speed-stop", {})}>
            停止测量
          </button>
        )}
        {status?.lan.running && (
          <button disabled={job.busy} onClick={() => launch("lan-stop", {})}>
            关闭接收端
          </button>
        )}
        <Notice>
          {(job.error || problem) &&
            (masked ? "操作未完成。" : job.error || problem)}
        </Notice>
      </Card>
      {status?.speed.kind && (
        <Card title="最近一次测量">
          <Result task={status.speed} masked={masked} />
        </Card>
      )}
      {status?.lan.kind && (
        <Card title="接收端状态">
          {status.lan.running ? (
            <p>已开启，等待配对或传输完成。</p>
          ) : (
            <Result task={status.lan} masked={masked} />
          )}
        </Card>
      )}
    </div>
  );
}
