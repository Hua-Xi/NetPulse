import {useEffect,useState} from "react";
import {Card,Notice} from "./ui";
import {native} from "./api";

import {readQrFields} from "./qrFields";

export default function QrImage({masked}:{masked:boolean}) {
  const [text,setText]=useState(""), [note,setNote]=useState("");
  useEffect(()=>{
    const receive=(e:Event)=>{
      const result=JSON.parse(String((e as CustomEvent).detail)) as {text?:string;error?:string};
      setText(result.text||"");setNote(result.error||"");
    };
    window.addEventListener("netpulse-qr-image",receive);
    return ()=>window.removeEventListener("netpulse-qr-image",receive);
  },[]);
  return <Card title="识图解二维码">
    <p>在本机解析图片，可复制 Wi-Fi 密码与设备验证码。</p>
    <button disabled={masked} onClick={()=>{setText("");setNote("");const bridge=native();if(bridge.pickQrImage)bridge.pickQrImage();else setNote("系统选图不可用。");}}>从相册选图</button>
    {!masked&&text&&readQrFields(text).map(([label,value])=><div className="entry" key={label}>
      <b>{label}</b><pre className="field-result">{value||"无密码"}</pre>
      {value&&<button onClick={()=>{native().copyText(value);setNote("已复制。");}}>复制{label}</button>}
    </div>)}
    <Notice>{masked?"请关闭外发打码后查看识图结果。":note}</Notice>
  </Card>;
}
