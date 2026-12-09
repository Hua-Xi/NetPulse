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
import type { Adapter, Project, Report } from "./types";
import { Card, Field, Notice, useJob } from "./ui";
import license from "../LICENSE.txt?raw";
import notices from "../THIRD-PARTY.txt?raw";

export function Handoff({
  site, adapter,
  masked,
  reports,
  save,
}: {
  site: Project | null;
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
  const summary = brief("", true, reports.slice(-12));
  return (
    <>
      <Card title="当前现场" extra={<FolderCog />}>
        <div className="row">
          <b>{masked ? "现场已打码" : site?.name || "读取中"}</b>
          <button disabled={!site || job.busy} onClick={() => {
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
      </Card>
      {site && <HandoverPicture key={site.id || site.name} site={site} adapter={adapter} masked={masked} reports={reports}/>}
      <Card title="微信群聊简报" extra={<ClipboardList />}>
        <pre className="brief">{summary}</pre>
        <button
          className="primary"
          onClick={() =>
            job.run(async () => {
              native().copyText(summary);
              setStatus("简报已复制，可粘贴到微信。");
            })
          }
        >
          复制脱敏微信简报
        </button>{" "}
        <button onClick={() => job.run(async () => {
          native().copyText(helpBrief(reports));
          setStatus("脱敏求助摘要已复制。");
        })}>复制脱敏求助摘要</button>
      </Card>
      <Card title="现场交接包" extra={<LockKeyhole />}>
        <p>
          与桌面 NetPulse
          互通。交接包保留资产地址和现场备注，外发打码只影响界面和简报。
        </p>
        <div className="buttons">
          <button
            disabled={job.busy}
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
          <button
            disabled={job.busy}
            onClick={() =>
              job.run(async () => {
                const bridge = native();
                if (bridge.exportCurrentSite) bridge.exportCurrentSite();
                else bridge.exportSite(JSON.stringify(await request("export")));
              })
            }
          >
            <FileDown size={17} />
            导出
          </button>
        </div>
        <small>.netpulse.json · 16 MiB 以内</small>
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
              条地址备注。
            </p>
            <div className="buttons">
              <button
                disabled={job.busy}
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
