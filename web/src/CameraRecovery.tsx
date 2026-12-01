import {DeviceRecoveryQR,RecoveryMaterials} from "./HikRecovery";
import {useEffect,useState} from "react";
import qrCode from "qrcode-generator";
import {native,request} from "./api";
import {Card,Field,Notice,useJob} from "./ui";
import type {Adapter,Device,Discovery} from "./types";

import {recoveryBrand,recoveryBrands,type RecoveryBrand} from "./recoveryBrands";
export function CameraFields({d}:{d:Device}) {
  const fields = [["序列号",d.serial],["固件",d.firmware],["子网掩码",d.mask],["默认网关",d.defaultGateway],
    ["DHCP",d.dhcp],["启动时间",d.bootTime],["激活状态",d.activated],["重置能力",d.resetAbility]];
  if(!fields.some(row=>row[1])) return null;
  return <dl className="camera-fields">{fields.filter(row=>row[1]).map(([label,value])=><div key={label}>
    <dt>{label}</dt><dd>{value}</dd></div>)}</dl>;
}
function makeQR(text:string) {
  const utf8=qrCode.stringToBytesFuncs["UTF-8"];
  if(utf8)qrCode.stringToBytes=utf8;
  const qr=qrCode(0,"M");qr.addData(text);qr.make();
  const cvs=document.createElement("canvas"),size=qr.getModuleCount(),px=8;
  cvs.width=cvs.height=(size+8)*px;
  const ctx=cvs.getContext("2d");
  if(!ctx) throw Error("当前 WebView 无法生成二维码图片");
  ctx.fillStyle="#fff";ctx.fillRect(0,0,cvs.width,cvs.height);
  ctx.fillStyle="#111";
  for(let y=0;y<size;y++)for(let x=0;x<size;x++)if(qr.isDark(y,x))ctx.fillRect((x+4)*px,(y+4)*px,px,px);
  return cvs.toDataURL("image/png");
}
export default function CameraRecovery({adapter,incoming,masked}:{adapter?:Adapter;incoming:Device[];masked:boolean}) {
  const [devices,setDevices]=useState(incoming),[ip,setIP]=useState(incoming[0]?.ip||"");
  const [imageKind,setImageKind]=useState(""),[image,setImage]=useState(""),[note,setNote]=useState(""),[officialCode,setOfficialCode]=useState("");
  const target=devices.find(d=>d.ip===ip);
  const [manualBrand,setManualBrand]=useState<RecoveryBrand | "">("");
  const detected = recoveryBrand(target), vendor=manualBrand || detected;
  const brand=vendor ? recoveryBrands[vendor] : undefined;
  const textCode=vendor==="mercury" || vendor==="tplink";
  const job=useJob();
  useEffect(()=>{
    const done=(e:Event)=>setNote(String((e as CustomEvent).detail));
    window.addEventListener("netpulse-qr-saved",done);
    return ()=>window.removeEventListener("netpulse-qr-saved",done);
  },[]);
  useEffect(()=>{if(masked){setImage("");setOfficialCode("");setNote("");}},[masked]);
  if(masked)return <Notice>关闭外发打码后可查看设备恢复指引。</Notice>;
  return <>
    <Card title="1 · 选择要恢复的设备">
      <button disabled={!adapter||job.busy} onClick={()=>void job.run(async()=>{
        native().enableDiscovery?.();
        const result=await request<Discovery>("discover",{ip:adapter?.ip});
        const list=(result.devices||[]).filter(d=>d.method.includes("SADP")||d.method.includes("DHIP")||d.method.includes("ONVIF") || (!!recoveryBrand(d) && /IPC|NVR|DVRIP|Xiongmai|Uniview|摄像|录像|camera/i.test(d.method+" "+d.name)));
        setDevices(list);setManualBrand("");setIP(list[0]?.ip||"");setImage("");setOfficialCode("");
        if(!list.length)setNote("当前网卡未发现可选摄像头。");
      })}>发现摄像头</button>
      <Field label="设备"><select value={ip} onChange={e=>{setIP(e.target.value);setManualBrand("");setImage("");setOfficialCode("");}}>
        <option value="">请选择</option>{devices.map(d=><option key={d.ip} value={d.ip}>{d.ip} · {d.name||d.vendor}</option>)}
      </select></Field>
      {target&&<CameraFields d={target}/>}
    </Card>
    <Card title="2 · 按厂商指引申请重置">
      <Field label="找回流程品牌"><select value={vendor} onChange={e=>{
        setManualBrand(e.target.value as RecoveryBrand);setImage("");setOfficialCode("");setNote("");
      }}>
        <option value="">选择机身标注的品牌</option>{(Object.keys(recoveryBrands) as RecoveryBrand[]).map(key=><option key={key} value={key}>{recoveryBrands[key].name}</option>)}
      </select></Field>
      <p>{brand?.guide || "可先选择机身标注的品牌，再打开对应官方指引。"}</p>
      {!!vendor&&<div className="buttons">
        <button onClick={()=>native().openCameraHelp?.(vendor)}>打开官方指引</button>
        <button onClick={()=>void job.run(async()=>{setImageKind("官方支持页面二维码");setImage(makeQR(recoveryBrands[vendor].url));setNote("");})}>生成官方入口二维码</button>
      </div>}
      {vendor==="hikvision" && detected==="hikvision" && target && <DeviceRecoveryQR key={target.ip} device={target} show={value=>{
        setImageKind("设备返回的恢复邮箱二维码");setImage(makeQR(value));setNote("");
      }}/>}
      {(target || vendor) &&<Field label={textCode ? "原厂找回窗口显示的安全码" : "原厂工具提供的二维码原文（选填）"}>
        <textarea value={officialCode} maxLength={1000} onChange={e=>{setOfficialCode(e.target.value);setImage("");}}/>
      </Field>}
      {textCode && officialCode.trim() && <button onClick={()=>{native().copyText(officialCode);setNote("已复制原厂安全码，可在官方验证窗口粘贴。");}}>复制原厂安全码</button>}
      {!textCode && officialCode.trim()&&<button onClick={()=>void job.run(async()=>{setImageKind("原厂原文二维码");setImage(makeQR(officialCode));setNote("");})}>生成原厂原文二维码</button>}
      {image&&<><img className="field-share-qr" src={image} alt={imageKind}/>
        <p>请按生成方式核对二维码来源。设备恢复挑战码由设备或厂商工具生成。</p>
        <button onClick={()=>{if(native().saveQrImage)native().saveQrImage?.(image);else setNote("此设备未提供相册保存入口。");}}>一键保存到相册</button></>}
      </Card>
    {vendor && <RecoveryMaterials key={[vendor,adapter?.name,adapter?.ip,target?.ip,target?.serial].join("/")} device={target} brand={vendor} adapter={adapter} qrImage={makeQR}/>}
    <Card title="3 · 核对回执并完成恢复">
      <p>核对回执所属设备、完整序列号和有效期。回原厂工具导入回执或输入官方验证码，再验证原设备的新凭据。</p>
      <Notice>{job.error||note}</Notice>
    </Card>
  </>;
}
