import { AskAIButton } from "./aiHandoff";
import type {SwitchLink,SwitchProposal} from "./aiSwitch";
import { useEffect, useState } from "react";
import { BookOpen, Copy, Search, Terminal } from "lucide-react";
import { message, native, request } from "./api";
import Console from "./Console";

import type { Adapter } from "./types";
import type { Log } from "./ui";
import { vendors } from "./field";
import { Card, Field, Notice, Tabs } from "./ui";
import type { Manual, Translation } from "./types";

export default function Switchboard({ tab, setTab, initialTarget, masked, log, proposal, takeProposal, onLink }: {
  initialTarget?: string;
  proposal?:SwitchProposal;
  takeProposal?:()=>void;
  onLink?:(link?:SwitchLink)=>void;
  tab: number;
  setTab: (index: number) => void;
  siteId?: string;
  masked: boolean;
  adapter?: Adapter;
  log: Log;
}) {
  const [q, setQ] = useState(""),
    [vendor, setVendor] = useState(""),
    [text, setText] = useState("");
  const [manual, setManual] = useState<Manual[]>([]),
    [translations, setTranslations] = useState<Translation[]>([]),
    [error, setError] = useState(""),
    [copied, setCopied] = useState("");
  useEffect(() => {
    let active = true;
    setError("");
    setCopied("");
    setTranslations([]);
    const timer = window.setTimeout(async () => {
      try {
        if (tab === 1) {
          const rows = await request<Manual[]>(
            "manual?q=" +
              encodeURIComponent(q) +
              "&vendor=" +
              encodeURIComponent(vendor),
          );
          if (active) setManual(rows || []);
        } else if (tab === 2 && text.trim()) {
          const rows = await request<Translation[]>("translate", { text });
          if (active) {
            setTranslations(rows || []);
            const summary = Array.from(new Set(rows.filter(v => v.title).map(v => v.title))).slice(0, 8).join("、");
            if (summary) log("交换机日志", summary, summary);
          }
        }
      } catch (e) {
        if (active) setError(message(e));
      }
    }, 120);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [tab, q, vendor, text]);
  return (
    <>
      <Tabs labels={["终端", "命令手册", "日志翻译"]} value={tab} onChange={setTab} />
      <div hidden={tab!==0}><Console masked={masked} initialTarget={initialTarget} proposal={proposal} takeProposal={takeProposal} onLink={onLink}/></div>
      {tab === 0 ? null : tab === 1 ? (
        <Card title="离线命令手册" extra={<BookOpen />}>
          <div className="searchbox">
            <Search size={18} />
            <input
              aria-label="搜索离线命令"
              type={masked ? "password" : "text"}
              placeholder="搜索 VLAN、端口、环路…"
              value={q}
              maxLength={256}
              onChange={(e) => setQ(e.target.value)}
            />
          </div>
          <Field label="设备厂商">
            <select value={vendor} onChange={(e) => setVendor(e.target.value)}>
              <option value="">全部厂商</option>
              {Object.keys(vendors).map((key) => (
                <option key={key} value={key}>
                  {vendors[key]}
                </option>
              ))}
            </select>
          </Field>
          <small className="muted">{manual.length} 条匹配</small>
          <Notice>{error && masked ? "读取失败，请重试。" : error}</Notice>
          {manual.map((m) => (
            <details className="entry" key={m.id}>
              <summary>
                <small>{vendors[m.vendor] || m.vendor}</small>
                <b>{m.title}</b>
              </summary>
              <pre>{m.commands.join("\n")}</pre>
              <p>{m.notes}</p>
              <button
                onClick={() => {
                  try {
                    native().copyText(m.commands.join("\n"));
                    setCopied(m.id);
                  } catch (e) {
                    setError(message(e));
                  }
                }}
              >
                <Copy size={16} />
                {copied === m.id ? "已复制" : "复制命令"}
              </button>
            </details>
          ))}
        </Card>
      ) : (
        <Card title="英文 Syslog 翻译" extra={<Terminal />}>
          <Field label="粘贴交换机日志（每行一条）">
            {masked ? (
              <input
                type="password"
                value={text}
                onChange={(e) => setText(e.target.value)}
              />
            ) : (
              <textarea
                rows={5}
                value={text}
                maxLength={32768}
                placeholder="例如 %LINK-3-UPDOWN…"
                onChange={(e) => setText(e.target.value)}
              />
            )}
          </Field>
          <small className="muted">90 条离线词典，输入后自动匹配。</small>
          <Notice>{error && masked ? "读取失败，请重试。" : error}</Notice>
          {!!translations.length && <AskAIButton moduleName="交换机 Syslog 告警" summaryText={"收到 "+translations.length+" 条日志 · "+translations.filter(v=>v.title).length+" 条匹配离线词条"}
            suggestedQuestion="请按告警数量和匹配情况给出只读的现场核对顺序。"/>}
          {translations.map((v, i) => (
            <div className="result" key={i}>
              <small>{v.vendor || "通用"}</small>
              <h3>{v.title || "未匹配到词条"}</h3>
              {!masked && <pre>{v.line}</pre>}
              <p>{v.action}</p>
            </div>
          ))}
        </Card>
      )}
    </>
  );
}
