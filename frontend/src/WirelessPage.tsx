import { AskAIButton } from "./aiHandoff";
import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { presentedText } from "./sharePrivacy";
import { errorText } from "./format";

export function WirelessPage({ masked }: { masked: boolean }) {
  const [report, setReport] =
      useState<Awaited<ReturnType<typeof api.WirelessScan>>>(),
    [view, setView] = useState<Awaited<ReturnType<typeof api.RoamingView>>>(),
    [seconds, setSeconds] = useState(3),
    [busy, lock] = useState(false),
    [scanning, setScanning] = useState(false),
    [roamingError, setRoamingError] = useState(""),
    [msg, say] = useState("");
  useEffect(() => {
    let live = true,
      t = 0;
    async function refresh() {
      try {
        const r = await api.RoamingView();
        if (live) { setView(r); setRoamingError(""); }
      } catch (e) {
        if (live) setRoamingError(errorText(e));
      } finally {
        if (live) t = window.setTimeout(refresh, 1500);
      }
    }
    void refresh();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, []);
  async function run(task: () => Promise<void>) {
    lock(true);
    say("");
    try {
      await task();
    } catch (e) {
      say(errorText(e));
    } finally {
      lock(false);
    }
  }
  async function scan() {
    setReport(undefined);
    setScanning(true);
    try {
      await run(async () => setReport(await api.WirelessScan()));
    } finally {
      setScanning(false);
    }
  }
  return (
    <section className="panel rel final-page">
      <header>
        <h2>附近的无线信道</h2>
        <button
          className="primary"
          disabled={busy}
          onClick={() => void scan()}
        >
          {scanning ? "正在读取…" : "扫描附近 Wi-Fi"}
        </button>
      </header>
      <p role="status">
        {msg ||
          report?.note ||
          "扫描后可查看附近 AP 的信号，并比较同频与相邻信道的拥挤程度。"}
      </p>
      {(report?.locationDenied || report?.timedOut || report?.note?.includes("隐私和安全性")) && (
        <button onClick={() => void run(() => api.LocationSettings())}>
          打开 Windows 位置权限设置
        </button>
      )}
      {report && !report.locationDenied && !report.timedOut && !!(report.aps?.length || report.channels?.length) && (
        <>
          <AskAIButton moduleName="无线信道扫描" summaryText={[
            "附近接入点 "+(report.aps?.length||0)+" 个 · 弱信号 "+(report.aps||[]).filter(ap=>ap.rssi < -70).length+" 个",
            "建议 2.4 GHz 信道 "+(report.recommended24||"暂无")+" · 5 GHz 信道 "+(report.recommended5||"暂无"),
            ...(report.channels||[]).slice().sort((a,b)=>b.load-a.load).slice(0,10).map(c=>c.band+" 信道 "+c.channel+" · 同频 AP "+c.count+" · 拥挤分 "+c.load),
          ].join("\n")}/>
          {["2.4GHz", "5GHz"].map((band) => {
            const list = (report.channels || []).filter((c) => c.band === band),
              max = Math.max(1, ...list.map((c) => c.load)),
              rec =
                band === "2.4GHz" ? report.recommended24 : report.recommended5;
            return (
              <section key={band}>
                <h3>
                  {band}{" "}
                  <small>{rec ? "建议先试信道 " + rec : "暂无推荐"}</small>
                </h3>
                <div className="channel-strip">
                  {list.map((c) => (
                    <div
                      key={c.channel}
                      className={c.channel === rec ? "chosen" : ""}
                      title={c.count + " 个同频 AP，拥挤分 " + c.load}
                    >
                      <span>{c.channel}</span>
                      <meter
                        aria-label={"信道 " + c.channel + " 拥挤分"}
                        min={0}
                        max={max}
                        value={c.load}
                      />
                      <small>{c.count} 台</small>
                    </div>
                  ))}
                </div>
              </section>
            );
          })}
          <details open>
            <summary>附近 AP · {report.aps?.length || 0} 个</summary>
            <div className="final-scroll">
              <table>
                <thead>
                  <tr>
                    {[
                      "网络名称",
                      "BSSID",
                      "频段 / 信道",
                      "信号强度",
                      "网卡",
                    ].map((h) => (
                      <th key={h}>{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {(report.aps || []).map((ap, i) => (
                    <tr key={ap.interface + ap.bssid + i}>
                      <td>
                        {masked ? "Wi-Fi #" + (i + 1) : ap.ssid || "隐藏名称"}
                      </td>
                      <td>{presentedText(ap.bssid)}</td>
                      <td>
                        {ap.band} / {ap.channel}
                      </td>
                      <td>
                        {ap.rssi} dBm · {ap.quality}%
                      </td>
                      <td>{ap.interface}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </details>
        </>
      )}
      <h3>走动漫游记录</h3>
      <div className="final-actions">
        <label>
          采样间隔（秒）
          <input
            type="number"
            min={1}
            max={30}
            disabled={view?.running}
            value={seconds}
            onChange={(e) => setSeconds(+e.target.value)}
          />
        </label>
        <button
          disabled={busy}
          onClick={() =>
            void run(async () => {
              if (view?.running) await api.StopRoaming();
              else await api.StartRoaming(seconds);
              setView(await api.RoamingView());
            })
          }
        >
          {view?.running ? "停止漫游记录" : "开始漫游记录"}
        </button>
      </div>
      <p>
        {roamingError || view?.note ||
          "沿现场路线走动，记录接入点切换和弱信号；显示最近 300 条。"}
      </p>
      {!!view?.events?.length && (
        <div className="final-scroll">
          <table>
            <thead>
              <tr>
                <th>时间</th>
                <th>网络</th>
                <th>接入点变化</th>
                <th>信号</th>
                <th>记录</th>
              </tr>
            </thead>
            <tbody>
              {[...view.events].reverse().map((e, i) => (
                <tr key={e.at + i}>
                  <td>{new Date(e.at).toLocaleTimeString()}</td>
                  <td>{masked ? "Wi-Fi" : e.ssid || "—"}</td>
                  <td>
                    {presentedText(
                      [e.previousBSSID, e.bssid].filter(Boolean).join(" → "),
                    )}
                  </td>
                  <td>{e.quality}%</td>
                  <td>{e.note}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export function FirewallPanel({ masked }: { masked: boolean }) {
  const [report, set] =
      useState<Awaited<ReturnType<typeof api.FirewallStatus>>>(),
    [checked, setChecked] = useState<Awaited<ReturnType<typeof api.FirewallStatus>>>(),
    [proto, P] = useState("TCP"),
    [port, N] = useState(8080),
    [busy, B] = useState(false),
    [msg, M] = useState("");
  useEffect(() => {
    let live = true;
    B(true);
    api
      .FirewallStatus("", 0)
      .then((v) => {
        if (live) set(v);
      })
      .catch((e) => {
        if (live) M(errorText(e));
      })
      .finally(() => {
        if (live) B(false);
      });
    return () => {
      live = false;
    };
  }, []);
  async function check() {
    B(true);
    M("");
    setChecked(undefined);
    try {
      const response = await api.FirewallStatus(proto, port);
      set(response);
      setChecked(response);
    } catch (e) {
      M(errorText(e));
    } finally {
      B(false);
    }
  }
  return (
    <section className="panel rel final-page">
      <h2>Windows 入站防火墙</h2>
      <p className="overview-bar">
        {report?.networks?.length
          ? report.networks
              .map(
                (n, i) =>
                  (masked ? "网络 " + (i + 1) : n.name) + " · " + n.profile,
              )
              .join(" / ")
          : "当前网络配置文件"}
        　
        {(report?.profiles || [])
          .map(
            (p) =>
              p.name +
              "：" +
              (p.enabled ? "已启用" : "已关闭") +
              (p.blockAll ? "（阻止全部入站）" : ""),
          )
          .join("　")}
      </p>
      <form
        className="final-actions"
        onSubmit={(e) => {
          e.preventDefault();
          void check();
        }}
      >
        <label>
          入站协议
          <select value={proto} disabled={busy} onChange={(e) => { P(e.target.value); setChecked(undefined); M(""); }}>
            <option>TCP</option>
            <option>UDP</option>
          </select>
        </label>
        <label>
          本地监听端口
          <input
            type="number"
            required
            min={1}
            max={65535}
            value={port}
            disabled={busy}
            onChange={(e) => { N(+e.target.value); setChecked(undefined); M(""); }}
          />
        </label>
        <button className="primary" disabled={busy}>
          {busy ? "正在读取…" : "检查入站规则"}
        </button>
      </form>
      <p role="status">{msg || checked?.conclusion || (busy ? "" : "选择协议和端口后检查入站规则。")}</p>
      {checked && checked.port > 0 && (
        <small>
          {checked.protocol} / {checked.port} · {checked.guidance}
        </small>
      )}
      {!!checked?.rules?.length && (
        <details>
          <summary>匹配的候选规则 · {checked.rules.length} 条</summary>
          <div className="final-scroll">
            <table>
              <thead>
                <tr>
                  <th>规则</th>
                  <th>配置文件</th>
                  <th>动作</th>
                  <th>附加条件</th>
                </tr>
              </thead>
              <tbody>
                {checked.rules.map((r, i) => (
                  <tr key={i}>
                    <td>{presentedText(r.name)}</td>
                    <td>{r.profile}</td>
                    <td>{r.action}</td>
                    <td>
                      {r.conditional
                        ? "需核对程序、地址等限制"
                        : "未发现额外限制"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </section>
  );
}
