import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { selectedDiscoveryInterface } from "./evidence";
import { Dialog } from "./Dialog";
import type { Mode, Session } from "./types";
import {
  brief,
  probeReport,
  scanReport,
  monitorReport,
  protectReport,
  noFields,
  type AcceptanceFields,
  type ResultReport,
  type MonitorShareView,
  type ScanView,
  discoveryReport,
  type DiscoveryShare,
} from "./shareReport";
import { renderResultImage } from "./resultImage";
import { maskAddresses } from "./sharePrivacy";

type ShareAPI = {
  AcceptanceFingerprint(data:Omit<ResultReport,"wave"> & AcceptanceFields):Promise<string>;
  LoadScan(id: string): Promise<ScanView>;
  DiscoveryFor(index: number): Promise<DiscoveryShare>;
  MonitorView(since: number): Promise<MonitorShareView>;
  SaveResultPNG(data: string): Promise<string>;
  SaveAcceptanceHTML(
    data: Omit<ResultReport, "wave"> & AcceptanceFields,
  ): Promise<string>;
};
type Props = {
  provided?: ResultReport;
  mode: Mode;
  title: string;
  session?: Session;
  scanID: string;
  masked: boolean;
  notify: (msg: string, error?: boolean) => void;
};
function Sheet({ r, fields, digest }: { r: ResultReport; fields: AcceptanceFields; digest:string }) {
  return (
    <article className="accept-sheet">
      <h1>网络现场验收单</h1>
      <p>
        {r.title} · {r.at}
      </p>
      <dl>
        <dt>点位 / 项目</dt>
        <dd>{fields.project || "________________"}</dd>
        <dt>测试人</dt>
        <dd>{fields.tester || "________________"}</dd>
        <dt>测试范围</dt>
        <dd>{r.scope}</dd>
      </dl>
      <h2>实测结论</h2>
      <p>
        {r.conclusion}
        <br />
        {r.evidence}
        <br />
        {r.next}
      </p>
      {fields.note && (
        <>
          <h2>结论备注</h2>
          <p>{fields.note}</p>
        </>
      )}
      <h2>实测明细</h2>
      <table>
        <thead>
          <tr>
            {r.columns.map((h) => (
              <th key={h}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {r.rows.map((row, i) => (
            <tr key={i}>
              {row.map((v, j) => (
                <td key={j}>{v}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <footer>
        现场签收 ____________________　　 日期 ____________________<br/>内容 SHA-256　{digest}
      </footer>
    </article>
  );
}
export function ShareActions({
  mode,
  provided,
  title,
  session,
  scanID,
  masked,
  notify,
}: Props) {
  const [busy, setBusy] = useState(false),
    [snapshot, save] = useState<ResultReport>(),
    [fields, setFields] = useState<AcceptanceFields>(noFields);
  const [digest,setDigest]=useState("");
  const lock = useRef(false);
  const api = window.go?.main?.App as unknown as ShareAPI | undefined;
  async function capture() {
    if(provided)return provided;
    if (mode === "discovery") {
      const index = selectedDiscoveryInterface();
      if (!api || !index) throw Error("请先选择发现网卡。");
      const v = await api.DiscoveryFor(index);
      if (!v?.rounds) throw Error("当前网卡尚无发现结果。");
      return discoveryReport(v);
    }
    if (mode === "scanner") {
      if (!scanID || !api) throw Error("请先运行扫描或选择一条历史扫描记录。");
      return scanReport(await api.LoadScan(scanID));
    }
    if (mode === "monitor") {
      if (!api) throw Error("请在网脉桌面程序中查看监控。");
      const v = await api.MonitorView(0);
      if (!v?.frames?.length) throw Error("当前工作区尚无监控读数。");
      return monitorReport(v);
    }
    if (!session || session.kind !== mode)
      throw Error("请先开始探测或打开该类型的历史结果。");
    return probeReport(session, title);
  }
  async function run(fn: () => Promise<void>) {
    if (lock.current) return;
    lock.current = true;
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      notify(String(e));
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  const protectedFields = masked
    ? {
        project: maskAddresses(fields.project),
        tester: maskAddresses(fields.tester),
        note: maskAddresses(fields.note),
      }
    : fields;
  const safe = snapshot ? protectReport(snapshot, masked) : undefined;
  useEffect(()=>{
    let current=true;setDigest("");
    if(safe&&api?.AcceptanceFingerprint){
      const {wave,...r}=safe;
      api.AcceptanceFingerprint({...r,...protectedFields}).then(h=>{if(current&&typeof h==="string")setDigest(h)}).catch(()=>{if(current)setDigest("")});
    }
    return()=>{current=false};
  },[snapshot,masked,fields,api]);

  return (
    <>
      <div className="share-actions">
        <button
          disabled={busy}
          onClick={() =>
            void run(async () => {
              await navigator.clipboard.writeText(
                brief(await capture(), masked),
              );
              notify("群聊简报已复制", false);
            })
          }
        >
          复制群聊简报
        </button>
        {!provided && <button
          disabled={busy}
          onClick={() =>
            void run(async () => {
              if (!api) throw Error("请在桌面程序中保存结果长图。");
              const data = renderResultImage(
                protectReport(await capture(), masked),
              );
              const file = await api.SaveResultPNG(data);
              if (file) notify("结果长图已保存至 " + file, false);
            })
          }
        >
          保存结果长图 (PNG)
        </button>}
        <button
          disabled={busy}
          onClick={() => void run(async () => save(await capture()))}
        >
          打印 / 导出 A4 验收单
        </button>
      </div>
      {safe && (
        <>
          <Dialog title="A4 现场验收单" close={() => save(undefined)}>
            <p>
              {safe.title} · {safe.at}
            </p>
            <p>
              {safe.conclusion} {safe.evidence}
            </p>
            <div className="accept-fields">
              {(
                [
                  ["project", "点位 / 项目名"],
                  ["tester", "测试人"],
                  ["note", "结论备注"],
                ] as const
              ).map(([key, label]) => (
                <label key={key}>
                  {label}
                  {key === "note" ? (
                    <textarea
                      rows={3}
                      maxLength={1200}
                      placeholder="选填"
                      value={fields[key]}
                      onChange={(e) =>
                        setFields({ ...fields, [key]: e.target.value })
                      }
                    />
                  ) : (
                    <input
                      maxLength={120}
                      placeholder="选填"
                      value={fields[key]}
                      onChange={(e) =>
                        setFields({ ...fields, [key]: e.target.value })
                      }
                    />
                  )}
                </label>
              ))}
            </div>
            <p>
              {safe.rows.length} 条实测明细{masked ? " · 外发地址已打码" : ""}
            </p>
            <footer>
              <button disabled={!digest} onClick={() => window.print()}>打印 / 另存 PDF</button>
              <button
                className="button primary"
                disabled={busy || !api}
                onClick={() =>
                  void run(async () => {
                    const { wave, ...report } = safe;
                    const file = await api!.SaveAcceptanceHTML({
                      ...report,
                      ...protectedFields,
                    });
                    if (file) {
                      save(undefined);
                      notify("A4 验收单已保存至 " + file, false);
                    }
                  })
                }
              >
                保存离线 A4 验收单
              </button>
            </footer>
          </Dialog>
          {createPortal(
            <div className="np-print">
              <Sheet r={safe} fields={protectedFields} digest={digest} />
            </div>,
            document.body,
          )}
        </>
      )}
    </>
  );
}
