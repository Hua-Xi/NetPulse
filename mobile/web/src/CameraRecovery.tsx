import {DeviceRecoveryQR,RecoveryMaterials,SADPRecoveryRequest,type SADPReply} from "./HikRecovery";
import {SADP400Buttons,SADPBatch,SADPSingleReset} from "./SADPWrite";
import {sadpMAC} from "./sadpRecovery";
import {useEffect,useRef,useState} from "react";
import qrCode from "qrcode-generator";
import {native,request} from "./api";
import {Card,Field,Notice,useJob} from "./ui";
import type {Adapter,Device,Discovery} from "./types";

import {recoveryBrand,recoveryBrands,type RecoveryBrand} from "./recoveryBrands";
export function CameraFields({d}:{d:Device}) {
  const fields = [["MAC",d.mac],["序列号",d.serial],["固件",d.firmware],["子网掩码",d.mask],["默认网关",d.defaultGateway],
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
function deviceID(d:Device) {
  return JSON.stringify([d.ip,d.mac || "",d.serial || ""]);
}
export function recoveryNetworkKey(adapter?: Adapter) {
  return JSON.stringify([adapter?.name,adapter?.ip,adapter?.networkId,adapter?.prefix]);
}
type RecoveryProps = {adapter?:Adapter;incoming:Device[];masked:boolean};
export default function CameraRecovery({adapter,incoming,masked}: RecoveryProps) {
  if (masked) return <Notice>关闭外发打码后可查看设备恢复指引。</Notice>;
  return <RecoverySession key={JSON.stringify([recoveryNetworkKey(adapter),incoming.map(deviceID)])}
    adapter={adapter} incoming={incoming}/>;
}
function RecoverySession({adapter,incoming}: Omit<RecoveryProps,"masked">) {
  const [devices,setDevices]=useState(incoming);
  const [selected,setSelected]=useState(incoming[0] ? deviceID(incoming[0]) : "");
  const [manualBrand,setManualBrand]=useState<RecoveryBrand | "">("");
  const [discoveryNote,setDiscoveryNote]=useState("");
  const target=devices.find(d=>deviceID(d)===selected);
  const detected=recoveryBrand(target), vendor=manualBrand || detected;
  const hikvision=devices.filter((device,i)=>recoveryBrand(device)==="hikvision" && !!sadpMAC(device) &&
    devices.findIndex(other=>recoveryBrand(other)==="hikvision" && sadpMAC(other)===sadpMAC(device))===i);
  const job=useJob();
  return <>
    <Card title="第 1 步 · 选设备">
      <button disabled={!adapter||job.busy} onClick={()=>void job.run(async()=>{
        setDevices([]);setSelected("");setManualBrand("");setDiscoveryNote("");
        native().enableDiscovery?.();
        const result=await request<Discovery>("discover",{ip:adapter?.ip,adapter:adapter?.name});
        const list=(result.devices||[]).filter(d=>d.method.includes("SADP")||d.method.includes("DHIP")||d.method.includes("ONVIF") || (!!recoveryBrand(d) && /IPC|NVR|DVRIP|Xiongmai|Uniview|摄像|录像|camera/i.test(d.method+" "+d.name)));
        setDevices(list);setSelected(list[0] ? deviceID(list[0]) : "");
        if(!list.length)setDiscoveryNote("当前网卡未发现可选摄像头。");
      })}>发现摄像头</button>
      {adapter && <small> {adapter.name} · {adapter.ip}</small>}
      <Field label="设备"><select value={selected} onChange={e=>{setSelected(e.target.value);setManualBrand("");}}>
        <option value="">请选择</option>{devices.map(d=><option key={deviceID(d)} value={deviceID(d)}>{d.ip} · {d.name||d.vendor}{d.mac && " · "+d.mac}</option>)}
      </select></Field>
      {target && <dl className="camera-fields">
        {[["型号",target.name],["IP",target.ip],["MAC",target.mac],["序列号",target.serial],
          ["识别品牌",detected ? recoveryBrands[detected].name : "未识别"]].map(([label,value])=>
            <div key={label}><dt style={{width:"5em"}}>{label}</dt><dd style={{flex:"1",minWidth:0}}>{value || "未提供"}</dd></div>)}
      </dl>}
      {!detected && <Field label="机身品牌"><select value={manualBrand} onChange={e=>setManualBrand(e.target.value as RecoveryBrand|"")}>
        <option value="">请选择品牌</option>{(Object.keys(recoveryBrands) as RecoveryBrand[]).map(key=><option key={key} value={key}>{recoveryBrands[key].name}</option>)}
      </select></Field>}
      <Notice>{job.error||discoveryNote}</Notice>
    </Card>
    {adapter && <SADPBatch key={JSON.stringify(hikvision.map(deviceID))} adapter={adapter} devices={hikvision} qrImage={makeQR}
      onChanged={device=>setDevices(previous=>previous.map(d=>sadpMAC(d)===sadpMAC(device)?{...d,activated:"true"}:d))}/>}
    {vendor && <RecoveryActions key={JSON.stringify([selected,vendor])} adapter={adapter} target={target} vendor={vendor}/>}
  </>;
}
type QRResult = {label:string; image:string; wire?:SADPReply};
function RecoveryActions({adapter,target,vendor}: {
  adapter?:Adapter;target?:Device;vendor:RecoveryBrand
}) {
  const brand=recoveryBrands[vendor];
  const textCode=vendor==="mercury" || vendor==="tplink";
  const [qr,setQR]=useState<QRResult>(), [note,setNote]=useState(""), [officialCode,setOfficialCode]=useState("");
  const job=useJob();
  const generation=useRef(0), saving=useRef(false);
  const wireResult=useRef<HTMLDivElement>(null);
  useEffect(()=>{
    if(qr?.wire && wireResult.current) wireResult.current.scrollIntoView(true);
  },[qr]);
  function begin() {
    setQR(undefined);setNote("");
    return ++generation.current;
  }
  function show(requestId:number, label:string, text:string, wire?:SADPReply) {
    if (requestId !== generation.current) return;
    setQR({label,image:makeQR(text),wire});
    setNote("");
  }
  useEffect(()=>{
    const saved=(e:Event)=>{
      if (saving.current) setNote(String((e as CustomEvent).detail));
      saving.current=false;
    };
    window.addEventListener("netpulse-qr-saved",saved);
    return ()=>window.removeEventListener("netpulse-qr-saved",saved);
  },[]);
  function resultView(result:QRResult) {
    const wire=result.wire;
    return <>
      <img className="field-share-qr" src={result.image} alt={result.label}/>
      {wire && <>
        <p>保存到相册后，打开微信「海康威视客户服务」选择相册扫码即可拿安全码。</p>
        <p>{wire.questionsKnown
          ? wire.enabledQuestions?.length ? "已启用的密保题号："+wire.enabledQuestions.join("、") : "设备未启用密保问题。"
          : "密保启用状态未知。"+(wire.questionError || "")}</p>
      </>}
      {!wire && <p>{result.label}</p>}
      <div className="buttons">
        <button className="primary" onClick={()=>{const bridge=native();if(bridge.saveQrImage){saving.current=true;bridge.saveQrImage(result.image);}else setNote("此设备未提供相册保存入口。");}}>一键保存到相册</button>
        {wire && <button onClick={()=>{native().copyText(wire.qrText);setNote("已复制原文。");}}>复制原文</button>}
      </div>
      <Notice>{note}</Notice>
    </>;
  }
  return <>
    <Card title={vendor==="hikvision" ? "第 2 步 · 一键获取重置二维码" : "第 2 步 · 按品牌申请重置"}>
      {vendor==="hikvision" ? target ? <SADPRecoveryRequest device={target} adapter={adapter} ready={!!qr?.wire}
        begin={begin} show={(id,r)=>show(id,"设备重置二维码",r.qrText,r)}/> : <p>请先选择设备。</p>
        : <><p>{brand.guide}</p><button className="primary" onClick={()=>native().openCameraHelp?.(vendor)}>打开官方指引</button></>}
    </Card>
    {qr?.wire && <div ref={wireResult}><Card title="第 3 步 · 保存并扫码">
      {resultView(qr)}
      <SADP400Buttons file={qr.wire.xml400}/>
      {adapter&&target&&<SADPSingleReset device={target} adapter={adapter}/>}
    </Card></div>}
    <details><summary>更多找回方式（XML / 电脑直传 / 手工原文）</summary>
      <div className="buttons">
        {vendor==="hikvision" && <button onClick={()=>native().openCameraHelp?.(vendor)}>打开官方指引</button>}
        <button onClick={()=>void job.run(async()=>{show(begin(),"官方支持页面二维码",brand.url);})}>生成官方入口二维码</button>
      </div>
      {vendor==="hikvision" && target && <DeviceRecoveryQR device={target} begin={begin} show={(id,value)=>show(id,"设备返回的恢复邮箱二维码",value)}/>}
      <Field label={textCode ? "原厂找回窗口显示的安全码" : "原厂工具提供的二维码原文（选填）"}>
        <textarea value={officialCode} maxLength={1000} onChange={e=>{setOfficialCode(e.target.value);begin();}}/>
      </Field>
      {textCode && officialCode.trim() && <button onClick={()=>{native().copyText(officialCode);setNote("已复制原厂安全码，可在官方验证窗口粘贴。");}}>复制原厂安全码</button>}
      {!textCode && officialCode.trim() && <button onClick={()=>void job.run(async()=>{show(begin(),"原厂原文二维码",officialCode);})}>生成原厂原文二维码</button>}
      {qr && !qr.wire && resultView(qr)}
      <Notice>{job.error || (!qr && note)}</Notice>
      <RecoveryMaterials device={target} brand={vendor} adapter={adapter} qrImage={makeQR}/>
    </details>
  </>;
}
