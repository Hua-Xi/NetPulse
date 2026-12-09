import {useEffect, useRef, useState} from "react";
import {message, native} from "./api";
import {makeQR} from "./recoveryQR";
import {SharedXMLPreview, type SharedXML} from "./SharedRecoveryXML";
import {Field, Notice} from "./ui";

export function LocalRecoveryMaterials() {
  const [file, setFile] = useState<SharedXML>();
  const [raw, setRaw] = useState(""), [image, setImage] = useState("");
  const [note, setNote] = useState("");
  const picking = useRef(false), saving = useRef(false), selection = useRef(0);

  useEffect(() => {
    function picked(event: Event) {
      if (!picking.current) return;
      picking.current = false;
      try {
        const result = JSON.parse((event as CustomEvent).detail);
        if (result.cancelled) return;
        if (result.error || !result.data) throw Error(result.error || "所选 XML 为空。");
        setFile({id: String(++selection.current), name: result.name, data: result.data});
        setNote("");
      } catch (error) {
        setFile(undefined);
        setNote(message(error));
      }
    }
    function saved(event: Event) {
      if (saving.current) setNote(String((event as CustomEvent).detail));
      saving.current = false;
    }
    window.addEventListener("netpulse-recovery-xml", picked);
    window.addEventListener("netpulse-qr-saved", saved);
    return () => {
      window.removeEventListener("netpulse-recovery-xml", picked);
      window.removeEventListener("netpulse-qr-saved", saved);
    };
  }, []);

  return <section aria-label="手机本地材料">
    <h4>手机本地材料</h4>
    <button onClick={() => {
      try {
        const bridge = native();
        if (!bridge.pickRecoveryXml) throw Error("此设备没有提供文件选择器。");
        picking.current = true;
        setNote("");
        bridge.pickRecoveryXml();
      } catch (error) {
        picking.current = false;
        setNote(message(error));
      }
    }}>导入本地 XML</button>
    {file && <SharedXMLPreview file={file} devices={[]} localPreview onDismiss={() => setFile(undefined)}/>}
    <Field label="粘贴申请原文"><textarea value={raw} autoComplete="off" spellCheck={false}
      onChange={event => {setRaw(event.target.value);setImage("");setNote("");}}/></Field>
    <button disabled={!raw} onClick={() => {
      try {
        if (!/^[\x21-\x7e]{1,2048}$/.test(raw)) throw Error("请粘贴完整的单行申请串（最多 2048 个可见 ASCII 字符，无空格或换行）。");
        setImage(makeQR(raw));setNote("");
      } catch (error) {setImage("");setNote(message(error));}
    }}>将原文绘制为二维码</button>
    {image && <><img className="field-share-qr" alt="手工申请原文二维码" src={image}/>
      <button onClick={() => {
        try {
          const bridge = native();
          if (!bridge.saveQrImage) throw Error("此设备未提供相册保存入口。");
          saving.current = true;bridge.saveQrImage(image);
        } catch (error) {saving.current = false;setNote(message(error));}
      }}>将原文二维码保存到相册</button></>}
    <Notice>{note}</Notice>
  </section>;
}
