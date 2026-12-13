import version from "../../VERSION?raw";
import { OpenSourceMessage } from "./OpenSourceNotice";
import { useEffect, useState } from "react";
import {
  ClipboardList,
  FileDown,
  FileUp,
  FolderCog,
  LockKeyhole,
  Scale,
} from "lucide-react";
import { message, native, request } from "./api";
import { brief, helpBrief, encodedSize, maxBytes } from "./field";
import { HandoverPicture } from "./HandoverPicture";
import { ProjectSwitch } from "./ProjectSwitch";
import { IssueTransfer } from "./IssueTransfer";
import { Rectifications } from "./Rectifications";
import { issueBrief, type FieldIssue, type IssueBoard, type IssueEdit } from "./followUp";
import { currentObservation, lastObservation, linkKey } from "./scanObservation";
import { scanFindings } from "./handoverImage";
import Confirmation from "./Confirmation";
import "./handoff.css";
import type { Adapter, Project, Report } from "./types";
import { Card, Field, Notice, useJob } from "./ui";
import license from "../LICENSE.txt?raw";
import notices from "../THIRD-PARTY.txt?raw";

const emptyIssues: FieldIssue[] = [];
export function Handoff({
  site, adapter, scan, check,
  masked,
  reports,
  save,
}: {
  site: Project | null;
  scan?: ()=>void;
  check?: ()=>void;
  adapter?: Adapter;
  masked: boolean;
  reports: Report[];
  save: (s: Project, imported: boolean) => void;
}) {
  const [name, setName] = useState(site?.name || ""),
    [note, setNote] = useState(site?.siteNote || ""),
    [pending, setPending] = useState<Record<string, unknown> | null>(null),
    [status, setStatus] = useState(""),
    [siteFeedback, setSiteFeedback] = useState(""),
    [edit, setEdit] = useState(false);
  const job = useJob();
  const [board,setBoard] = useState<IssueBoard>();
  const [boardError,reportError] = useState("");
  const [refresh,reload] = useState(0);
  const [switching,lock] = useState(false);
  const [editing,setEditing] = useState(false);
  const [copyMessage,say] = useState("");
  const [confirmFile,confirmExport] = useState(false);
  const id=site?.id || "legacy." + site?.name;
  const prior=lastObservation(id);
  const observation=prior?.completed && currentObservation(prior) && prior.link===linkKey(id,adapter) ? prior : undefined;
  const findings=scanFindings(observation);
  const items=board?.items || emptyIssues;
  const hasChecks=!!(reports.length || observation);
  const blocked=job.busy || switching || editing;
  const canCopy=!blocked && !!(hasChecks || items.length);
  useEffect(()=>{
    if (!site) return;
    let active=true;
    setBoard(undefined);
    reportError("");
    request<IssueBoard>("rectifications").then(b=>{
      if(!b.revision || !Array.isArray(b.items)) throw Error("当前版本无法读取整改清单。");
      if(active) setBoard(b);
    }).catch(e=>{if(active) reportError(message(e));});
    return ()=>{active=false;};
  },[id,refresh,site?.createdAt]);
  useEffect(()=>say(""),[board,reports,observation]);
  async function saveIssue(change:IssueEdit) {
    const b=await request<IssueBoard>("rectifications",change);
    if (!b?.revision || !Array.isArray(b.items)) throw Error("未确认保存结果，请重新打开清单核对。");
    setBoard(b);
  }
  function exportPackage() {
    confirmExport(false);
    void job.run(async ()=>{
      setStatus("");
      const bridge=native();
      if (bridge.exportCurrentSite) bridge.exportCurrentSite();
      else bridge.exportSite(JSON.stringify(await request("export")));
    });
  }
  const trimmedName = name.trim();
  const nameError = !trimmedName || Array.from(trimmedName).length > 80
    ? "现场名称须为 1–80 字。" : "";
  const noteError = Array.from(note).length > 512 ? "现场备注最多 512 字。" : "";
  useEffect(() => {
    setName(site?.name || "");
    setNote(site?.siteNote || "");
  }, [site]);
  useEffect(() => {
    function stage(ev: Event) {
      setPending(null);
      setStatus("");
      try {
        const raw = (ev as CustomEvent<string>).detail;
        if (typeof raw !== "string" || encodedSize(raw) > maxBytes)
          throw Error("现场包超过 16 MiB 或内容无效。");
        const obj = JSON.parse(raw);
        if (obj?.schema !== "netpulse.site/1")
          throw Error("请选择 netpulse.site/1 现场交接包。");
        setPending(obj);
      } catch (e) {
        setStatus("现场包读取失败，请检查文件格式和大小。");
      }
    }
    window.addEventListener("netpulse-import", stage);
    return () => window.removeEventListener("netpulse-import", stage);
  }, []);
  const summary = [brief("",true,reports.slice(-12)),
    observation ? "当前网卡已完成扫描，待核对 "+findings.length+" 项。" : "当前网卡暂无完整扫描。",
    board ? issueBrief(items) : "本机整改清单尚未核实。",
    "以上为留存记录，验收结论需现场确认。"].join("\n");
  function copy(help:boolean) {
    if(!canCopy) return;
    try {
      native().copyText(help ? helpBrief(reports) : summary);
      say(help ? "脱敏求助摘要已复制。" : "简报已复制，可粘贴到微信。");
    } catch { say("复制失败，请检查系统剪贴板权限。"); }
  }
  return (
    <>
      <Card title="当前现场" extra={<FolderCog />}>
        <div className="row">
          <b>{masked ? "现场已打码" : site?.name || "读取中"}</b>
          <button disabled={!site || blocked} onClick={() => {
            setSiteFeedback("");
            setEdit((v) => !v);
          }}>
            {edit ? "收起" : "编辑"}
          </button>
        </div>
        {edit && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (nameError || noteError) return;
              void job.run(async () => {
                setSiteFeedback("");
                try {
                  const p = await request<Project>("project", {
                    name: trimmedName,
                    siteNote: note,
                  });
                  save(p, false);
                  setEdit(false);
                  setSiteFeedback("现场信息已保存。");
                } catch (err) {
                  setSiteFeedback(masked ? "现场保存失败，请检查输入和连接。" : message(err));
                }
              });
            }}
          >
            <Field label="现场名">
              <input
                required
                value={name}
                type={masked ? "password" : "text"}
                disabled={job.busy}
                aria-invalid={!!nameError}
                onChange={(e) => { setSiteFeedback(""); setName(e.target.value); }}
              />
            </Field>
            <Notice>{nameError}</Notice>
            <Field label="现场备注">
              <input
                type={masked ? "password" : "text"}
                disabled={job.busy}
                aria-invalid={!!noteError}
                value={note}
                onChange={(e) => { setSiteFeedback(""); setNote(e.target.value); }}
              />
            </Field>
            <Notice>{noteError}</Notice>
            <button className="primary" disabled={job.busy || !!nameError || !!noteError}>
              保存现场
            </button>
          </form>
        )}
        <Notice>{siteFeedback}</Notice>
        {site && !masked && <ProjectSwitch site={site} save={save} lock={lock} disabled={edit || blocked || !!pending}/>}
      </Card>
      <Card title="交接前核对">
        <div className="np-mobile-checks">
          <div><b>{reports.length}</b>检查记录</div>
          <div><b>{observation ? findings.length : "—"}</b>待核对项</div>
          <div><b>{board ? items.length : "—"}</b>整改记录</div>
        </div>
        <small>{observation ? "最近完整扫描　"+new Date(observation.at).toLocaleString() :
          "当前网卡暂无完整扫描，暂不判断设备是否在线。"} 检查记录按本次打开期间的网卡分开显示。</small>
        <div className="buttons">
          {scan && <button disabled={blocked} onClick={scan}>去扫描设备</button>}
          {check && <button disabled={blocked} onClick={check}>去检查网络</button>}
        </div>
        {site && !board && !boardError && <small>正在读取本机整改清单…</small>}
        {boardError && <Notice>{masked ? "本机整改清单读取失败。" : boardError}
          <button onClick={()=>reload(v=>v+1)}>重新读取清单</button></Notice>}
        {board && <Rectifications board={board} findings={findings} masked={masked} save={saveIssue}
          locked={job.busy || switching || edit} setEditing={setEditing}>
          <small>随本机现场保存。完整清单可在「Excel 台账」另存，跨端现场包不含整改记录。</small>
          <IssueTransfer board={board} save={saveIssue} site={site?.name||"当前现场"} locked={blocked||edit}/>
        </Rectifications>}
      </Card>
      {site && <HandoverPicture key={id} site={site} observation={observation} masked={masked} reports={reports}
        items={items} locked={blocked || !board}/>}
      <Card title="微信群聊简报" extra={<ClipboardList />}>
        {reports.length>12 && <small>简报只列最近 12 条检查。</small>}
        {hasChecks || items.length ? <pre className="brief">{summary}</pre> : <small>还没有可交接的检查或整改记录。</small>}
        <div className="buttons">
          <button className="primary" disabled={!canCopy} onClick={()=>copy(false)}>复制脱敏微信简报</button>
          <button disabled={!canCopy || !reports.length} onClick={()=>copy(true)}>复制脱敏求助摘要</button>
        </div>
        <Notice>{copyMessage}</Notice>
      </Card>
      <Card title="现场交接包" extra={<LockKeyhole />}>
        <p>
          与桌面 NetPulse
          互通。交接包保留资产地址和现场备注，外发打码只影响界面和简报。
        </p>
        <div className="buttons">
          <button
            disabled={blocked || edit}
            onClick={() =>
              job.run(async () => {
                setPending(null);
                native().importSite();
              })
            }
          >
            <FileUp size={17} />
            导入
          </button>
          <button disabled={blocked || edit || !site} onClick={()=>masked?confirmExport(true):exportPackage()}>
            <FileDown size={17} />
            导出
          </button>
        </div>
        <small>.netpulse.json · 16 MiB 以内</small>
        {confirmFile && <Confirmation title="导出完整现场包？" cancel={()=>confirmExport(false)} submit={exportPackage} submitLabel="确认导出">
          <p>现场包包含真实设备地址和现场备注，外发打码不会修改文件内容。请核实接收人。</p>
        </Confirmation>}
        {pending && (
          <div className="result">
            <h3>导入并替换当前现场？</h3>
            <p>
              本次包含{" "}
              {Array.isArray(pending.assets) ? pending.assets.length : 0}{" "}
              条资产、
              {Array.isArray(pending.reservations)
                ? pending.reservations.length
                : 0}{" "}
              条地址备注。手机只会保留上一个现场，请先另存更早的材料。
            </p>
            <div className="buttons">
              <button
                disabled={blocked || edit}
                className="primary"
                onClick={() =>
                  job.run(async () => {
                    const p = await request<Project>("import", pending);
                    save(p, true);
                    setPending(null);
                    setEdit(false);
                    setStatus("已载入交接现场。");
                  })
                }
              >
                确认导入
              </button>
              <button onClick={() => setPending(null)}>取消</button>
            </div>
          </div>
        )}
      </Card>
      <Notice>{job.error && masked ? "操作失败，请检查输入和连接。" : job.error || status}</Notice>
      <details className="card">
        <summary>
          <Scale size={18} /> 关于与开源许可
        </summary>
        <p>
          NetPulse Mobile {version.trim()}
          <br />
          本地运行的网络与弱电现场工作台。
        </p>
        <OpenSourceMessage />
        <p>
          本程序依据 GNU GPL 第 3
          版发布，可使用、研究、修改和再分发。程序按现状提供。
        </p>
        <details>
          <summary>查看 GPL-3.0 全文</summary>
          <pre className="license">{license}</pre>
        </details>
        <details>
          <summary>第三方组件许可</summary>
          <pre className="license">{notices}</pre>
        </details>
      </details>
    </>
  );
}
