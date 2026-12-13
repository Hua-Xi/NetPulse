import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import * as api from "../wailsjs/go/main/App";
import { QR } from "./FieldKit";
import { Dialog, useDecision, usePageExit } from "./Dialog";
import { maskAddresses } from "./sharePrivacy";

import { IssueTransfer } from "./IssueTransfer";
import { Rectifications } from "./Rectifications";
import { issueBrief, type IssueEdit } from "./followUp";
import { normalizeCIDRInput, networkTextInput } from "./networkInput";
import { rectify, handover } from "../wailsjs/go/models";
import type { Mode } from "./types";
import "./field-review.css";
type Report = Awaited<ReturnType<typeof api.HandoverView>>;
type Asset = Report["assets"][number];
function displayDate(at?: string) {
   if (!at) return "尚未保存";
   const date = new Date(at);
   return isNaN(date.getTime()) ? "时间待核对" : date.toLocaleString();
 }
 function addressReading(s:string) {
   return s === "在线" ? "有响应" : s === "离线" ? "无响应" : s === "疑似休眠/抖动" ? "响应不稳定" : "未记录";
 }
 async function assetDigest(project: string, assets: Asset[], exitAt:string) {
  const b = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(
      JSON.stringify([
        project, exitAt,
        assets.map((a) => [a.id, a.name, a.ip, a.mac, a.port, a.area, a.state, a.seenAt, a.exitReading]),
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
  hash, exitAt,
}: {
  project: string;
  assets: Asset[];
  hash: string;
  exitAt: string;
}) {
  return (
    <article className="accept-sheet asset-paper">
      <h1>现场资产点位明细</h1>
      <p>
        {project} · {assets.length} 个点位　离场基线 {displayDate(exitAt)}
      </p>
      <table>
        <thead>
          <tr>
            <th>资产码</th>
            <th>点位 / 区域</th>
            <th>IP / MAC</th>
            <th>台账留存 / 离场地址读数</th>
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
                {a.port && <small>{a.port}</small>}
                <small>台账 {a.state} · {displayDate(a.seenAt)}</small>
                <b>离场 {a.exitReading || "未记录"}</b>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <footer>明细内容 SHA-256　{hash}</footer>
    </article>
  );
}
export function HandoverPage({ masked, go }: { masked: boolean; go: (page: Mode)=>void }) {
  const [editing, setEditing] = useState(false);
  const [loaded, setLoaded] = useState("");
  const exit = usePageExit();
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
  const net = normalizeCIDRInput(cidr);
  const stale = !!report && net !== loaded;
  const frozen = busy || editing;
  const ready = !!report && !stale && !reading && !frozen;
  const review = report?.review;
  const available = review?.hasContent ?? !!report?.assets?.length;
  useEffect(() => {
    if (!exit || !editing) return;
    const verify = () => decide("整改记录尚未保存。离开后将丢失本次编辑，确认离开？", {cancel:"继续编辑",confirm:"放弃并离开"});
    exit.current=verify;
    return () => { if (exit.current===verify) exit.current=null; };
  },[exit,editing,decide]);
  useEffect(() => { if (masked) P(false); }, [masked]);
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
        setLoaded(net);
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
  async function updateIssue(change: IssueEdit) {
    const board = await api.ChangeRectification(rectify.Edit.createFrom(change));
    R(old => {
      if (!old) return old;
      const updated = {...old,board} as Report;
      const v = old.review;
      if (v) updated.review = handover.Review.createFrom({...v,hasContent:!!(old.assets?.length || old.comparison?.length ||
        v.switchRecords || v.videoRecords || v.hasMap || v.hasMosaic || v.addressNotes || events.length || board.items.length)});
      return updated;
    });
  }
  async function copySummary() {
    if (!ready || !report || !available) return;
    const lines = ["NetPulse 现场交接简报（脱敏）",
      "台账点位 " + rows.length + " 个，交换机读数 " + (review?.switchRecords || 0) + " 条，监控读数 " + (review?.videoRecords || 0) + " 条。",
      (review?.hasComparison ? "已有进离场对比。" : "进离场对比尚不完整。") + "待核对 " + (review?.findings.length || 0) + " 项。",
      issueBrief(report.board?.items || []),
      "以上为留存记录，验收结论需现场确认。"];
    try { await navigator.clipboard.writeText(lines.join("\n")); M("已复制脱敏交接简报，只含统计信息。"); }
    catch { M("复制失败，请允许剪贴板访问后重试。"); }
  }
  async function save(kind: "zip" | "csv") {
    if (!ready || (kind === "zip" ? !available : !rows.length)) return;
    if (
      masked &&
      !(await decide(
        "交付文件保留完整地址和点位。ZIP 还可能包含图纸、整改原文和负责人，请核对接收人。确认导出？",
      ))
    )
      return;
    const path =
      kind === "zip"
        ? await api.ExportHandover(net)
        : await api.ExportLabels(net);
    M(path ? (masked ? "已保存，文件路径已打码。" : "已保存到 " + path) : "已取消保存。");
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
    await load(net, "基线已保存，重新读取交付明细失败。");
  }
  const printableProject = masked ? "现场已打码" : report?.project || "当前现场";
  useEffect(() => {
    if (!paper) return;
    let live = true;
    F("");
    assetDigest(printableProject, rows, report?.exitAt || "")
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
            含 A4 签收单、工程台账、待核对清单与整改记录。导出文件保留现场原文。
          </p>
        </div>
        <button
          className="primary"
          disabled={!ready || !available}
          onClick={() => void act(() => save("zip"))}
        >
          导出甲方交付包 ZIP
        </button>
      </header>
      <div className="final-actions">
        <label>
          IPAM 网段
          <input
            {...networkTextInput}
            disabled={frozen || masked}
            value={masked && cidr ? "已打码" : cidr}
            onChange={(e) => { C(e.target.value); M(""); }}
            onBlur={() => C(net)}
            placeholder="自动选取或填 /24"
          />
        </label>
        <button disabled={frozen} onClick={() => void load(net)}>
          刷新交付明细
        </button>
        <button disabled={!ready || !rows.length} onClick={() => void act(() => save("csv"))}>
          导出标签机 CSV
        </button>
        <button aria-describedby={!rows.length || !ready || masked ? "asset-print-note" : undefined} disabled={!rows.length || !ready || masked} onClick={() => P(true)}>
          A4 资产二维码打印单
        </button>
        {(!rows.length || !ready || masked) && <small id="asset-print-note" className="subtle">
          {editing ? "请先保存或取消整改编辑。" : masked ? "打印含资产标识，请先关闭外发打码。" : busy || reading ? "正在处理交付明细，请稍候。" : report && !stale ? "打印标签前，请先扫描并入库。" : "请刷新交付明细后再打印。"}
        </small>}
      </div>
      <p role="status">
        {stale ? "网段已修改，请刷新交付明细后再导出。" : msg ? safe(msg) :
          (reading ? "正在读取现场交付明细…" : printableProject + " · " + rows.length + " 个资产点位")}
      </p>
      {report && !stale && <>
      <section className="np-before-send">
        <header><h3>交付前核对</h3>
          <button disabled={!ready || !available} onClick={() => void copySummary()}>复制脱敏交接简报</button>
        </header>
        <div className="np-evidence-counts">
          <div><strong>{rows.length}</strong>台账点位</div>
          <div><strong>{review?.switchRecords || 0}</strong>交换机读数</div>
          <div><strong>{review?.videoRecords || 0}</strong>监控读数</div>
          <div><strong>{review?.findings.length || 0}</strong>待核对项</div>
        </div>
        <p>{!available ? "还没有交付材料。可以先扫描入库，或在下方登记现场问题。" :
          "台账来自留存记录，不代表设备此刻在线。"}{report.cidr && " IPAM：" + (masked ? "已打码" : report.cidr) + "（只影响地址分配表）。"}</p>
        <div className="np-handover-links">
          <button disabled={frozen} onClick={()=>go("scanner")}>去扫描设备</button>
          <button disabled={frozen} onClick={()=>go("inventory")}>核对资产台账</button>
          {review?.hasMap && <span>已附现场图或标点</span>}
          {review?.hasMosaic && <span>已附验收拼图</span>}
        </div>
      </section>
      {report.board && <Rectifications board={report.board} findings={review?.findings || []} masked={masked}
        save={updateIssue} locked={busy} setEditing={setEditing}>
        <small>记录保存在本机当前现场，随交付 ZIP 导出。跨端现场包不含整改清单。</small>
        <IssueTransfer board={report.board} save={updateIssue} site={printableProject} locked={frozen}/>
      </Rectifications>}
      <details open>
        <summary>进场与离场对比</summary>
        <div className="final-actions">
          <button
            disabled={frozen}
            onClick={() => void act(() => stage("entry"))}
          >
            保存进场基线
          </button>
          <button disabled={frozen || !report.entryAt} onClick={() => void act(() => stage("exit"))}>
            保存离场基线
          </button>
        </div>
        <p>{report.entryAt && !report.exitAt ? "进场已保存。请重新测量，再保存离场基线。" : report.stageNote}</p>
        <small>
          进场 {displayDate(report?.entryAt)}　离场{" "}
          {displayDate(report?.exitAt)}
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
                    <td>{addressReading(r.before)}</td>
                    <td>{addressReading(r.after)}</td>
                    <td>{r.result}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </details>
      <details>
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
      {paper && report && !masked && !stale && (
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
                exitAt={report?.exitAt || ""}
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
