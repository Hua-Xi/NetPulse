// SPDX-License-Identifier: GPL-3.0-only
import { useRef, useState } from "react";
import "./rectifications.css";

export type FieldIssue = {
  id: string; place: string; issue: string; owner: string;
  stage: string; proof: string; createdAt: string; updatedAt: string;
};
export type IssueBoard = { revision: string; items: FieldIssue[] };
export type IssueEdit = { revision: string; item: FieldIssue; remove: boolean };
export type Finding = { ip: string; issue: string; action: string };
const labels: Record<string, string> = {open:"待处理",retest:"待复测",done:"已复测通过"};
export const stageLabel = (value: string) => labels[value] || "待处理";
export function issueCounts(items: FieldIssue[]) {
  let open = 0, retest = 0, done = 0;
  for (const item of items) {
    if (item.stage === "done") done++;
    else if (item.stage === "retest") retest++;
    else open++;
  }
  return {open,retest,done};
}
export function issueBrief(items: FieldIssue[]) {
  const c = issueCounts(items);
  return "整改记录 " + items.length + " 条，待处理 " + c.open + " 条，待复测 " + c.retest + " 条，已复测通过 " + c.done + " 条。";
}
const blank: FieldIssue = {id:"",place:"",issue:"",owner:"",stage:"open",proof:"",createdAt:"",updatedAt:""};

export function Rectifications({board, findings, masked, save, locked, setEditing, children}: {
  board: IssueBoard; findings: Finding[]; masked: boolean;
  save: (change: IssueEdit) => Promise<void>; locked?: boolean;
  setEditing?: (editing: boolean) => void;
  children?: React.ReactNode;
}) {
  const [draft, setDraft] = useState<FieldIssue>();
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [info, say] = useState("");
  const [query, setQuery] = useState("");
  const [status, filter] = useState("");
  const [limit, expand] = useState(8);
  const [maxRows, show] = useState(5);
  const editor = useRef<HTMLDivElement>(null);
  const guard = useRef(false);
  const readOnly = busy || locked;
  function edit(item?: FieldIssue) {
    setDraft(item);
    setRemoving(false);
    setEditing?.(!!item);
    say("");
    if (item) window.setTimeout(() => {
      const el = editor.current;
      if (el) el.scrollIntoView({block:"nearest"});
    },0);
  }
  function change(k: keyof FieldIssue, value: string) {
    if (draft) setDraft({...draft,[k]:value});
    say("");
    setRemoving(false);
  }
  const previous = draft?.id ? board.items.find(v => v.id===draft.id) : undefined;
  const validation = !draft ? "" : !draft.place.trim() || !draft.issue.trim() ?
    "请填写点位和问题。" : draft.stage === "done" && !draft.proof.trim() ?
    "标为复测通过前，请写明复测结果。" : draft.stage === "done" && previous && previous.stage !== "done" &&
      previous.proof === draft.proof.trim() ? "请补充本次复测结果，再标为通过。" : "";
  async function commit(remove: boolean) {
    if (!draft || readOnly || masked || guard.current || (!remove && validation)) return;
    guard.current = true;
    setBusy(true);
    try {
      await save({revision:board.revision,item:draft,remove});
      edit();
      setQuery("");
      filter("");
      expand(8);
      say(remove ? "已删除这条整改记录。" : "已保存到本机当前现场。");
    } catch(e) {
      say(e instanceof Error ? e.message : String(e));
    } finally { guard.current = false; setBusy(false); }
  }
  const q = query.trim().toLowerCase();
  const rows = board.items.filter(i => (!status || i.stage === status) &&
    (!q || [i.place,i.issue,i.owner,i.proof].join(" ").toLowerCase().indexOf(q) !== -1));
  const counts = issueCounts(board.items);
  return <div className="np-rework">
    {!!findings.length && <div className="np-doubts">
      <h3>待核对项 · {findings.length}</h3>
      {findings.slice(0,maxRows).map((v,i) => {
        const existing = board.items.find(r => r.place === v.ip && r.issue === v.issue);
        return <div className="np-issue-row" key={i}>
          <div><b>{masked ? "核对项 " + (i+1) : v.ip}　{v.issue}</b>
            <small>{v.action}</small></div>
          {!masked && <button type="button" disabled={readOnly || !!draft}
            onClick={() => edit(existing || {...blank,place:v.ip,issue:v.issue})}>
            {existing ? "查看整改" : "转为整改"}</button>}
        </div>;
      })}
      {findings.length > maxRows && <button type="button" onClick={() => show(maxRows+20)}>再看 {Math.min(findings.length-maxRows,20)} 项</button>}
      <small>疑点来自留存读数，登记整改后仍需复测更新读数。</small>
    </div>}
    <div className="np-issue-head"><div><h3>整改与复测</h3>
      <small>待处理 {counts.open}　待复测 {counts.retest}　已通过 {counts.done}</small></div>
      {!masked && !draft && <button type="button" disabled={readOnly} onClick={() => edit(blank)}>＋ 登记问题</button>}
    </div>
    {masked ? <small>外发打码中，已隐藏整改明细。关闭打码后可登记和编辑。</small> :
      <>
      {children}
      {draft && <div ref={editor} className="np-issue-editor">
        <label>点位或设备<input aria-label="点位或设备" placeholder="如 东门 1 号摄像头" maxLength={80} disabled={readOnly} value={draft.place} onChange={e=>change("place",e.target.value)}/></label>
        <label>现场问题<input aria-label="现场问题" placeholder="如 夜间画面闪烁" maxLength={240} disabled={readOnly} value={draft.issue} onChange={e=>change("issue",e.target.value)}/></label>
        <label>负责人（选填）<input aria-label="负责人（选填）" maxLength={40} disabled={readOnly} value={draft.owner} onChange={e=>change("owner",e.target.value)}/></label>
        <label>处理状态<select aria-label="处理状态" disabled={readOnly} value={draft.stage} onChange={e=>change("stage",e.target.value)}>
          <option value="open">待处理</option><option value="retest">待复测</option><option value="done">已复测通过</option>
        </select></label>
        <label className="np-issue-full">处理与复测说明<textarea aria-label="处理与复测说明" rows={2} maxLength={320} disabled={readOnly}
          placeholder="做了什么、何时复测、结果如何。请勿记录密码。" value={draft.proof} onChange={e=>change("proof",e.target.value)}/></label>
        <div className="np-issue-full">
          {removing ? <>
            <p>删除这条记录后无法恢复，确定删除？</p>
            <button type="button" disabled={readOnly} onClick={()=>void commit(true)}>确认删除记录</button>
            <button type="button" disabled={readOnly} onClick={()=>setRemoving(false)}>保留记录</button>
          </> : <>
            {validation && <small>{validation}</small>}
            <button type="button" className="primary" disabled={readOnly || !!validation} onClick={()=>void commit(false)}>{busy?"保存中…":"保存整改记录"}</button>
            <button type="button" disabled={readOnly} onClick={()=>edit()}>取消编辑</button>
            {draft.id && <button type="button" disabled={readOnly} onClick={()=>setRemoving(true)}>删除记录</button>}
          </>}
        </div>
      </div>}
      {info && <p role="status">{info}</p>}
      {board.items.length>0 && !draft && <>
        <div className="np-issue-tools"><input placeholder="搜点位、问题或负责人" aria-label="搜索整改记录" value={query}
          onChange={e=>{setQuery(e.target.value);expand(8);}}/>
          <select aria-label="按处理状态筛选" value={status} onChange={e=>{filter(e.target.value);expand(8);}}>
            <option value="">全部状态</option><option value="open">待处理</option><option value="retest">待复测</option><option value="done">已通过</option>
          </select></div>
        {!rows.length && <small>没有符合条件的整改记录。</small>}
        {rows.slice(0,limit).map(i=><div key={i.id} className="np-issue-row">
          <div><b>{i.place} · {i.issue}</b><small>{stageLabel(i.stage)} · {i.owner || "未指定负责人"} · {new Date(i.updatedAt).toLocaleString()}</small>
            {i.proof && <small>{i.proof}</small>}</div>
          <button type="button" disabled={readOnly} onClick={()=>edit(i)}>更新记录</button>
        </div>)}
        {rows.length>limit && <button type="button" onClick={()=>expand(limit+20)}>更多记录（剩 {rows.length-limit} 条）</button>}
      </>}
    </>}
  </div>;
}
