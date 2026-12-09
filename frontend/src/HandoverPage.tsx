import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import * as api from "../wailsjs/go/main/App";
import { QR } from "./FieldKit";
import { Dialog, useDecision } from "./Dialog";
import { maskAddresses } from "./sharePrivacy";

type Report = Awaited<ReturnType<typeof api.HandoverView>>;
type Asset = Report["assets"][number];
async function assetDigest(project: string, assets: Asset[]) {
  const b = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(
      JSON.stringify([
        project,
        assets.map((a) => [a.id, a.name, a.ip, a.mac, a.port, a.area, a.state]),
      ]),
    ),
  );
  return Array.from(new Uint8Array(b), (x) =>
    x.toString(16).padStart(2, "0"),
  ).join("");
}
function PrintAssets({
  project,
  assets,
  hash,
}: {
  project: string;
  assets: Asset[];
  hash: string;
}) {
  return (
    <article className="accept-sheet asset-paper">
      <h1>现场资产点位明细</h1>
      <p>
        {project} · {assets.length} 个点位
      </p>
      <table>
        <thead>
          <tr>
            <th>资产码</th>
            <th>点位 / 区域</th>
            <th>IP / MAC</th>
            <th>端口备注 / 状态</th>
          </tr>
        </thead>
        <tbody>
          {assets.map((a) => (
            <tr key={a.id}>
              <td>
                <QR label={"资产码 " + a.id} url={a.id} />
                <small>{a.id}</small>
              </td>
              <td>
                {a.name || "未命名"}
                <br />
                {a.area}
              </td>
              <td>
                {a.ip}
                <br />
                {a.mac}
              </td>
              <td>
                {a.port}
                <br />
                {a.state}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <footer>明细内容 SHA-256　{hash}</footer>
    </article>
  );
}
export function HandoverPage({ masked }: { masked: boolean }) {
  const [cidr, C] = useState(""),
    [report, R] = useState<Report>(),
    [events, E] = useState<Awaited<ReturnType<typeof api.SensitiveEvents>>>([]),
    [reading, setReading] = useState(true),
    [msg, M] = useState(""),
    [busy, B] = useState(false),
    [paper, P] = useState(false),
    [finger, F] = useState("");
  const decide = useDecision(),
    safe = (s: string) => (masked ? maskAddresses(s) : s);
  const readGeneration = useRef(0);
  async function load(net: string, failurePrefix = "读取现场交付明细失败。") {
    const current = ++readGeneration.current;
    setReading(true);
    R(undefined);
    E([]);
    M("");
    try {
      const [v, log] = await Promise.all([
        api.HandoverView(net),
        api.SensitiveEvents(),
      ]);
      if (current === readGeneration.current) {
        R(v);
        E(log || []);
      }
    } catch (e) {
      if (current === readGeneration.current) M(failurePrefix + String(e));
    } finally {
      if (current === readGeneration.current) setReading(false);
    }
  }
  useEffect(() => {
    void load("");
    return () => { ++readGeneration.current; };
  }, []);
  async function act(fn: () => Promise<void>) {
    B(true);
    M("");
    try {
      await fn();
    } catch (e) {
      M(String(e));
    } finally {
      B(false);
    }
  }
  const rows = (report?.assets || []).map((a) => ({
    ...a,
    name: safe(a.name),
    ip: safe(a.ip),
    mac: safe(a.mac),
    port: safe(a.port),
    area: safe(a.area),
  })) as Asset[];
  async function save(kind: "zip" | "csv") {
    if (
      masked &&
      !(await decide(
        "交付文件会包含项目的完整 IP 和 MAC。确认交给本项目收件人？",
      ))
    )
      return;
    const path =
      kind === "zip"
        ? await api.ExportHandover(cidr)
        : await api.ExportLabels(cidr);
    if (path) M("已保存到 " + path);
  }
  async function stage(k: string) {
    if (
      !(await decide(
        "用当前现场已记录的资产状态保存" +
          (k === "entry" ? "进场" : "离场") +
          "基线？原来的同阶段记录会被替换。",
      ))
    )
      return;
    await api.HandoverStage(k);
    await load(cidr, "基线已保存，重新读取交付明细失败。");
  }
  const printableProject = safe(report?.project || "当前现场");
  useEffect(() => {
    if (!paper) return;
    let live = true;
    F("");
    assetDigest(printableProject, rows)
      .then((h) => {
        if (live) F(h);
      })
      .catch((e) => {
        if (live) M(String(e));
      });
    return () => {
      live = false;
    };
  }, [paper, masked, report]);
  return (
    <section className="panel rel final-page">
      <header>
        <div>
          <h2>甲方工程交付包</h2>
          <p>
            打包当前现场的台账、地址分配、交换机与监控读数，以及已保存的底图和验收拼图。
          </p>
        </div>
        <button
          className="primary"
          disabled={busy}
          onClick={() => void act(() => save("zip"))}
        >
          导出甲方交付包 ZIP
        </button>
      </header>
      <div className="final-actions">
        <label>
          IPAM 网段
          <input
            value={cidr}
            onChange={(e) => C(e.target.value)}
            placeholder="自动选取或填 /24"
          />
        </label>
        <button disabled={busy} onClick={() => void load(cidr)}>
          刷新交付明细
        </button>
        <button disabled={busy} onClick={() => void act(() => save("csv"))}>
          导出标签机 CSV
        </button>
        <button aria-describedby={!rows.length || busy ? "asset-print-note" : undefined} disabled={!rows.length || busy} onClick={() => P(true)}>
          A4 资产二维码打印单
        </button>
        {(!rows.length || busy) && <small id="asset-print-note" className="subtle">
          {busy || reading ? "正在处理交付明细，请稍候。" : report ? "暂无资产点位，请先完成扫描并入库。" : "请刷新交付明细后再打印。"}
        </small>}
      </div>
      <p role="status">
        {msg ||
          (reading ? "正在读取现场交付明细…" : (report?.project || "当前现场") + " · " + rows.length + " 个资产点位")}
      </p>
      {report && <>
      <details open>
        <summary>进场与离场对比</summary>
        <div className="final-actions">
          <button
            disabled={busy}
            onClick={() => void act(() => stage("entry"))}
          >
            保存进场基线
          </button>
          <button disabled={busy} onClick={() => void act(() => stage("exit"))}>
            保存离场基线
          </button>
        </div>
        <p>{report?.stageNote}</p>
        <small>
          进场 {report?.entryAt || "尚未保存"}　离场{" "}
          {report?.exitAt || "尚未保存"}
        </small>
        {!!report?.comparison?.length && (
          <div className="final-scroll">
            <table>
              <thead>
                <tr>
                  <th>设备 IP</th>
                  <th>进场</th>
                  <th>离场</th>
                  <th>变化</th>
                </tr>
              </thead>
              <tbody>
                {report.comparison.map((r) => (
                  <tr key={r.ip}>
                    <td>{safe(r.ip)}</td>
                    <td>{r.before}</td>
                    <td>{r.after}</td>
                    <td>{r.result}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </details>
      <details open>
        <summary>敏感操作流水 · {events.length} 条</summary>
        {events.length ? (
          <div className="final-scroll">
            <table>
              <thead>
                <tr>
                  <th>时间</th>
                  <th>操作</th>
                  <th>结果</th>
                </tr>
              </thead>
              <tbody>
                {events.map((e, i) => (
                  <tr key={i}>
                    <td>{new Date(e.at).toLocaleString()}</td>
                    <td>{e.summary}</td>
                    <td>{e.ok ? "成功" : "未成功"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p>当前项目还没有操作记录。</p>
        )}
      </details>
      </>}
      {paper && report && (
        <>
          <Dialog title="A4 资产明细二维码打印单" close={() => P(false)}>
            <p>
              {printableProject} · {rows.length} 个点位，二维码保存资产编号。
            </p>
            <p className="final-hash">明细内容 SHA-256　{finger}</p>
            <button
              className="primary"
              disabled={!finger}
              onClick={() => window.print()}
            >
              打印 / 另存 PDF
            </button>
          </Dialog>
          {createPortal(
            <div className="np-print">
              <PrintAssets
                project={printableProject}
                assets={rows}
                hash={finger}
              />
            </div>,
            document.body,
          )}
        </>
      )}
    </section>
  );
}
