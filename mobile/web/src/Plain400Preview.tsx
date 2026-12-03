import {useEffect, useRef, useState} from "react";
import {message, native} from "./api";
import {makeQR} from "./recoveryQR";
import {Notice} from "./ui";
import type {RecoveryXML} from "./xmlPreview";

type Props = {xml: Extract<RecoveryXML, {format: "hikvision-400"}>; data: string; name?: string; size: number};

export function Plain400Preview({xml, data, name, size}: Props) {
  const [image, setImage] = useState(""), [note, setNote] = useState("");
  const sharing = useRef(false), savingQR = useRef(false);
  useEffect(() => {
    function shared(e: Event) {
      if (!sharing.current) return;
      sharing.current = false;
      const result = JSON.parse(String((e as CustomEvent).detail));
      setNote(result.error || "已打开系统分享。");
    }
    window.addEventListener("netpulse-document", shared);
    function savedQR(e: Event) {
      if (savingQR.current) setNote(String((e as CustomEvent).detail));
      savingQR.current = false;
    }
    window.addEventListener("netpulse-qr-saved", savedQR);
    return () => {
      window.removeEventListener("netpulse-document", shared);
      window.removeEventListener("netpulse-qr-saved", savedQR);
    };
  }, []);
  return <section aria-label="海康 400 申请文件">
    <strong>海康 400 申请文件（纯文本格式）</strong>
    <p>完整序列号：<span style={{wordBreak:"break-all"}}>{xml.serial}</span> · {size} 字节</p>
    <div className="buttons">
      <button onClick={() => {
        try {setImage(makeQR(xml.challenge)); setNote("");}
        catch (e) {setNote(message(e));}
      }}>将此文件申请串绘制为二维码</button>
      <button onClick={() => {
        const bridge = native();
        if (!bridge.shareRecoveryXml) {setNote("本机未提供文件分享入口。"); return;}
        sharing.current = true;
        try {bridge.shareRecoveryXml(data, name || xml.serial.slice(-9) + ".xml");}
        catch (e) {sharing.current = false; setNote(message(e));}
      }}>分享 XML 原文件</button>
    </div>
    {image && <><img alt="文件申请串二维码" className="field-share-qr" src={image}/>
      <button onClick={() => {
        const bridge = native();
        if (!bridge.saveQrImage) {setNote("本机未提供相册保存入口。"); return;}
        savingQR.current = true;
        try {bridge.saveQrImage(image);}
        catch (e) {savingQR.current = false; setNote(message(e));}
      }}>保存申请二维码到相册</button></>}
    <Notice>{note}</Notice>
  </section>;
}
