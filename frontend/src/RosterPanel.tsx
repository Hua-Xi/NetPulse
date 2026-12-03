import { useEffect, useRef, useState } from "react";
import { useDecision } from "./Dialog";

export type RosterDevice = { ip: string; mac?: string; serial?: string; name?: string; model?: string; conflictingSerials?: string[] };
type Row = { ip: string; serial: string; name: string; lookup?: string; state: string; deviceIndex: number; media: boolean };
type Comparison = { rows: Row[]; extra: number[] };
type RosterAPI = {
  ImportRosterExcel(encoded:string):Promise<string>;
  ComparePointRoster(text: string, devices: RosterDevice[], observed: string): Promise<Comparison>;
  SavePointLedger(entries: (RosterDevice & { spot: string })[], observed: string): Promise<void>;
};
const api = () => window.go?.main?.App as unknown as RosterAPI | undefined;
function equipment(d: RosterDevice) {
  return [d.ip, d.mac, d.serial, d.model || d.name, d.conflictingSerials?.length && ("序列号冲突：" + d.conflictingSerials.join(" / "))].filter(Boolean).join(" · ");
}

export function RosterPanel({ devices, observedAt = "" }: { devices: RosterDevice[]; observedAt?: string }) {
  const decide = useDecision();
  const [text, setText] = useState("");
  const [open, setOpen] = useState(false);
  const [result, setResult] = useState<Comparison>();
  const [selected, select] = useState<number[]>([]);
  const [spots, setSpots] = useState<Record<number, string>>({});
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  const request = useRef(0);
  // A selection belongs to this observation, including on views that refresh without unmounting.
  const eligible = devices.flatMap((d, i) => d.ip && !d.conflictingSerials?.length ? [i] : []);
  const generation = JSON.stringify([observedAt, devices.map(d => [d.ip, d.mac, d.serial, d.name, d.model, d.conflictingSerials])]);
  useEffect(() => {
    setResult(undefined); select([]); setSpots({}); setStatus(""); setBusy(false);
    return () => { request.current++; };
  }, [generation]);

  function edit(value: string) {
    request.current++; setText(value); setResult(undefined); setStatus(""); setBusy(false);
  }
  async function readFile(file?: File) {
    if (!file) return;
    const excel=/\.xlsx$/i.test(file.name);
    if (file.size > (excel ? 4 : 1)*1024*1024) { setStatus(excel?"Excel 文件超过 4 MiB":"清单文本超过 1 MiB"); return; }
    const ticket = ++request.current;
    try {
      let contents:string;
      if (excel) {
        const backend=api();
        if(!backend)throw Error("现场数据库未打开");
        const data=new Uint8Array(await file.arrayBuffer());
        let binary="";
        for(const byte of data)binary+=String.fromCharCode(byte);
        contents=await backend.ImportRosterExcel(btoa(binary));
      } else contents=await file.text();
      if (ticket === request.current) edit(contents);
    } catch (e) { if (ticket === request.current) setStatus(String(e)); }
  }
  async function compare() {
    const ticket = ++request.current;
    setBusy(true); setStatus(""); setResult(undefined);
    try {
      const backend = api();
      if (!backend) throw Error("现场数据库未打开");
      const data = await backend.ComparePointRoster(text, devices, observedAt);
      if (ticket !== request.current) return;
      setResult(data);
    } catch (e) { if (ticket === request.current) setStatus(String(e)); }
    finally { if (ticket === request.current) setBusy(false); }
  }
  const defaults: Record<number, string> = {};
  for (const row of result?.rows || []) if (row.deviceIndex >= 0 && row.name) defaults[row.deviceIndex] = row.name;
  const spot = (i: number) => spots[i] ?? defaults[i] ?? "";
  async function save() {
    const ticket = ++request.current;
    setBusy(true); setStatus("");
    try {
      if (!await decide("将所选 " + selected.length + " 台设备的身份与点位备注写入当前现场台账？同一设备再次入账时会更新记录。")) return;
      if (ticket !== request.current) return;
      const backend = api();
      if (!backend) throw Error("现场数据库未打开");
      await backend.SavePointLedger(selected.map(i => ({ ...devices[i], spot: spot(i) })), observedAt);
      if (ticket === request.current) { setStatus("已写入 " + selected.length + " 台设备，可在 IPAM 地址矩阵与现场交付中查看。"); select([]); }
    } catch (e) { if (ticket === request.current) setStatus(String(e)); }
    finally { if (ticket === request.current) setBusy(false); }
  }

  return <details className="rel" onToggle={e => setOpen(e.currentTarget.open)}><summary>施工清单与点位台账</summary>
    {open && <>
    <p>粘贴 Excel 表格，或导入 UTF-8 CSV / TSV。可用表头「IP、序列号、点位名」指定列顺序。原生 .xlsx 读取首张工作表的 A 列。</p>
    <label>施工清单<textarea rows={4} value={text} disabled={busy} onChange={e => edit(e.target.value)} /></label>
    <div className="rel-toolbar">
      <label>导入清单文件<input type="file" accept=".csv,.tsv,.txt,.xlsx" disabled={busy} onChange={e => { void readFile(e.target.files?.[0]); e.target.value = ""; }} /></label>
      <button disabled={busy || !text.trim()} onClick={() => void compare()}>核对清单</button>
    </div>
    {result && <>
      <p role="status">清单 {result.rows.length} 行 · {["已匹配", "未发现", "身份冲突"].map(s => s + " " + result.rows.filter(r => r.state === s).length).join(" · ")} · 额外发现 {result.extra.length} 台 · 已匹配中媒体未确认 {result.rows.filter(r => r.state === "已匹配" && !r.media).length} 台</p>
      <div className="table-scroll"><table><thead><tr><th>清单行 / 点位</th><th>身份核对</th><th>现场设备</th><th>媒体证据</th></tr></thead><tbody>
        {result.rows.map((r, i) => <tr key={i}><td>{i + 1} · {[r.ip, r.serial, r.name, r.lookup].filter(Boolean).join(" · ")}</td><td>{r.state}</td><td>{r.deviceIndex >= 0 && devices[r.deviceIndex] ? equipment(devices[r.deviceIndex]) : "—"}</td><td>{r.state === "已匹配" ? (r.media ? "已确认" : "媒体未确认") : "—"}</td></tr>)}
      </tbody></table></div>
      {result.extra.length > 0 && <p>额外发现　{result.extra.map(i => devices[i] && equipment(devices[i])).filter(Boolean).join("；")}</p>}
    </>}
    <h3>点位入账</h3>
    <div className="rel-toolbar">
      <label><input type="checkbox" checked={eligible.length > 0 && selected.length === eligible.length} disabled={busy || !eligible.length} onChange={e => select(e.target.checked ? eligible : [])} /> 全选现场设备（{eligible.length}）</label>
      <button disabled={!selected.length || busy} onClick={() => void save()}>写入当前现场台账</button>
    </div>
    {devices.length > 0 && <div className="table-scroll"><table><thead><tr><th>选择现场设备</th><th>点位备注</th></tr></thead><tbody>
      {devices.map((d, i) => <tr key={i}><td><label><input type="checkbox" checked={selected.includes(i)} disabled={busy || !d.ip || !!d.conflictingSerials?.length} onChange={e => select(ids => e.target.checked ? ids.concat(i) : ids.filter(n => n !== i))} /> {equipment(d)}</label></td>
      <td><input aria-label={"点位备注 " + (d.serial || d.ip)} value={spot(i)} maxLength={128} disabled={busy} onChange={e => setSpots({ ...spots, [i]: e.target.value })} /></td></tr>)}
    </tbody></table></div>}
    {status && <p role="status">{status}</p>}
    </>}
  </details>;
}
