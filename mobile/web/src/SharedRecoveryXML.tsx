import {useCallback, useEffect, useRef, useState} from "react";
import {native} from "./api";
import {Card, Field, Notice} from "./ui";
import {ambiguousIdentity, deviceKey} from "./deviceIdentity";
import {readRecoveryXML, xmlCandidates} from "./xmlPreview";
import {Plain400Preview} from "./Plain400Preview";
import type {Device} from "./types";

export type SharedXML = {id: string; name?: string; data?: string; error?: string};

export function useSharedRecoveryXML(): [SharedXML | undefined, () => void] {
  const [file, setFile] = useState<SharedXML>();
  useEffect(() => {
    function receive() {
      const bridge = window.NetPulseNative;
      if (!bridge?.sharedRecoveryXml) return;
      const {token} = JSON.parse(bridge.getConnection());
      if (!token) return;
      const incoming: SharedXML = JSON.parse(bridge.sharedRecoveryXml(token));
      if (incoming.id) setFile(previous => previous?.id === incoming.id ? previous : incoming);
    }
    window.addEventListener("netpulse-shared-xml", receive);
    receive();
    return () => window.removeEventListener("netpulse-shared-xml", receive);
  }, []);
  const dismiss = useCallback(() => {
    if (!file) return;
    const bridge = native();
    bridge.dismissSharedXml?.(JSON.parse(bridge.getConnection()).token, file.id);
    setFile(previous => previous?.id === file.id ? undefined : previous);
  }, [file]);
  return [file, dismiss];
}

type PreviewProps = {file: SharedXML; devices: Device[]; onSelect?: (device: Device) => void; localPreview?: boolean; onDismiss: () => void};

export function SharedXMLPreview(props: PreviewProps) {
  return <Preview key={props.file.id} {...props}/>;
}

function Preview({file, devices, onSelect, onDismiss, localPreview}: PreviewProps) {
  const [preview, setPreview] = useState<Awaited<ReturnType<typeof readRecoveryXML>>>();
  const [error, setError] = useState(file.error || ""), [note, setNote] = useState("");
  const [picked, setPicked] = useState("");
  const saving = useRef(false);
  useEffect(() => {
    let alive = true;
    if (file.data && !file.error) {
      readRecoveryXML(file.data).then(result => { if (alive) setPreview(result); })
        .catch((e: Error) => { if (alive) setError(e.message); });
    }
    function saved(e: Event) {
      if (!saving.current) return;
      saving.current = false;
      const result = JSON.parse(String((e as CustomEvent).detail));
      setNote(result.error || (result.cancelled ? "已取消另存。" : "原文件已保存到所选位置。"));
    }
    window.addEventListener("netpulse-document", saved);
    return () => { alive = false; window.removeEventListener("netpulse-document", saved); };
  }, [file]);
  const matches = preview ? xmlCandidates(preview.fields, devices) : [];
  const selected = devices.find(d => deviceKey(d) === picked);
  const describe = (d: Device) => [d.name, d.ip, d.mac, d.serial].filter(Boolean).join(" · ");
  return <Card title={localPreview ? "本地 XML 预览" : "收到分享的 XML"}>
    <strong>{file.name || "找回材料"}</strong>
    {preview && <>
      {preview.xml.format === "hikvision-400" ?
        <Plain400Preview xml={preview.xml} data={file.data!} name={file.name} size={preview.size}/> :
        <><p>{preview.size} 字节 · {preview.xml.format === "hikvision-receipt" ? "海康官方回执（单行 Base64）" : "根元素 " + preview.xml.root}</p>
          {preview.fields.serial.length > 0 && <p>文件中的序列号：{preview.fields.serial.join("、")}</p>}</>}
      {preview.fields.mac.length > 0 && <p>文件中的 MAC：{preview.fields.mac.join("、")}</p>}
      {!localPreview && <p>{!devices.length ? "发现设备后，可在此核对材料对应的设备。" :
        matches.length === 1 && !ambiguousIdentity(matches[0], devices) ? "一台设备与文件中的身份字段一致：" + describe(matches[0]) :
        "材料未能唯一匹配。请核对机身标签，再从列表选择。"}</p>}
      {onSelect && devices.length > 0 && <><Field label="核对对应设备"><select value={selected ? picked : ""} onChange={e => {setPicked(e.target.value); setNote("");}}>
        <option value="">请选择</option>
        {devices.map(d => <option key={deviceKey(d)} value={deviceKey(d)} disabled={ambiguousIdentity(d, devices)}>{describe(d)}</option>)}
      </select></Field>
      <button disabled={!selected || ambiguousIdentity(selected, devices)} onClick={() => {
        if (selected) {onSelect(selected); setNote("已选择：" + describe(selected) + (preview.xml.format === "hikvision-receipt" ? "。可在「设置新密码」核对已填入的回执。" : ""));}
      }}>使用选中设备</button></>}
      <button onClick={() => {
        const bridge = native();
        if (!bridge.saveRecoveryFile) {setNote("本机没有提供文档保存入口。"); return;}
        saving.current = true;
        bridge.saveRecoveryFile("recovery-xml", file.data!, file.name || "找回材料.xml");
      }}>原样另存 XML</button>
    </>}
    <Notice>{error || note || (!preview && "正在检查文件…")}</Notice>
    <button onClick={onDismiss}>关闭材料</button>
  </Card>;
}
