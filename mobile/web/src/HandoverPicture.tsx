// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useRef, useState } from "react";
import { native } from "./api";
import { canPreview, drawHandover, handoverSections } from "./handoverImage";
import type { Observation } from "./scanObservation";
import type { FieldIssue } from "./followUp";
import type { Project, Report } from "./types";
import { Card, Field, Notice } from "./ui";
import Confirmation from "./Confirmation";

export function HandoverPicture({site, observation, items, masked, reports, locked}: {
  site: Project; observation?: Observation; items: FieldIssue[]; masked: boolean; reports: Report[]; locked?:boolean;
}) {
  const [note, setNote] = useState(""), [privateView, setPrivateView] = useState(true);
  const [image, setImage] = useState<{url:string; masked:boolean; note:string; site:string;
    reports:Report[]; observation?:Observation; items:FieldIssue[]}>();
  const [status, say] = useState("");
  const [confirmShare, confirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const pending = useRef("");
  const hide = masked || privateView;
  const ready=canPreview(reports,observation,items,note,hide);
  const preview = !locked && image && image.items === items && image.masked === hide && image.note === note && image.site === site.name &&
    image.reports === reports && image.observation === observation ? image.url : "";
  useEffect(() => {setImage(undefined); say(""); confirm(false);}, [hide, reports, note, observation, site.name, items, locked]);
  useEffect(() => {
    function gallery(e: Event) {
      if (pending.current !== "save") return;
      pending.current = ""; setBusy(false); say(String((e as CustomEvent).detail));
    }
    function shared(e: Event) {
      if (pending.current !== "share") return;
      pending.current = ""; setBusy(false);
      try {
        const raw = (e as CustomEvent).detail;
        const result = typeof raw === "string" ? JSON.parse(raw) : raw;
        say(result.ok ? "已打开系统分享面板。" : result.error || "未能分享图片。");
      } catch { say("未获取系统分享结果。"); }
    }
    window.addEventListener("netpulse-handover-saved", gallery);
    window.addEventListener("netpulse-document", shared);
    return () => {
      window.removeEventListener("netpulse-handover-saved", gallery);
      window.removeEventListener("netpulse-document", shared);
    };
  }, []);
  function create() {
    if (!ready || locked) return;
    try {
      const url = drawHandover(site.name, handoverSections(reports, observation, note, hide, items), hide);
      setImage({url, masked:hide, note, site:site.name, reports, observation, items});
      say(hide ? "已隐藏设备标识、现场名称和手写原文。" : "原文预览已生成，请核对后分享。");
    } catch (e) { setImage(undefined); say(String(e)); }
  }
  function send(share: boolean) {
    confirm(false);
    if (!preview || pending.current) return;
    try {
      const bridge = native();
      pending.current = share ? "share" : "save"; setBusy(true); say("");
      if (share && bridge.saveFieldDocument) bridge.saveFieldDocument("handover-png", preview.split(",")[1], true);
      else if (!share && bridge.saveHandoverImage) bridge.saveHandoverImage(preview);
      else throw Error("当前设备未提供图片导出接口。");
    } catch (e) { pending.current = ""; setBusy(false); say(String(e)); }
  }
  return <Card title="现场验收汇总图">
    <Field label="工程师现场说明"><textarea maxLength={240} rows={2} value={note}
      disabled={busy} onChange={e => setNote(e.target.value)} /></Field>
    <label className="handover-privacy"><input type="checkbox" checked={hide} disabled={masked || busy}
      onChange={e => setPrivateView(e.target.checked)} /><span>隐藏现场、设备标识、整改原文及手写说明</span></label>
    <div className="buttons"><button className="primary" disabled={busy || !ready || locked} onClick={create}>生成 PNG 预览</button></div>
    {!ready && <small>{hide && note.trim() ? "当前设置会隐藏手写说明，请增加检查记录或整改项。" : "先做一次检查或登记问题，再生成汇总图。"}</small>}
    {preview && <><img alt="本次现场验收汇总图预览" style={{maxWidth:"100%", height:"auto"}} src={preview}/>
      <div className="buttons"><button disabled={busy} onClick={() => send(false)}>保存到相册</button>
      <button disabled={busy} onClick={() => hide ? send(true) : confirm(true)}>分享现场验收汇总图</button></div></>}
    {confirmShare && <Confirmation title="分享包含现场原文的现场验收汇总图？" submitLabel="打开系统分享"
      cancel={() => confirm(false)} submit={() => send(true)}><p>图片含设备标识或工程师说明，请先核对预览。</p></Confirmation>}
    <Notice>{status}</Notice>
  </Card>;
}
