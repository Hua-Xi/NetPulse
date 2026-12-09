// Use the real recovery screen, offline QR renderer and gallery bridge.
import {createRoot} from "react-dom/client";
import qrCode from "qrcode-generator";
import CameraRecovery from "../src/CameraRecovery";
import type {Adapter, Device} from "../src/types";
import "../src/layout.css";

const wlan: Adapter={ip:"192.168.1.2",prefix:24,name:"wlan0",gateway:""};
const wired: Adapter={...wlan,ip:"192.168.9.3",name:"eth0"};
const device: Device={ip:"192.168.1.60",mac:"AA:BB:CC:DD:EE:FE",vendor:"Hikvision",method:"SADP",name:"工程摄像机",state:"online",serial:"A/.-"+"x".repeat(20)+"D12345678",activated:"false"};
const second: Device={...device,name:"备用摄像机",mac:"aa-bb-cc-dd-ee-10",serial:"B".repeat(29)+"D12345679",activated:"true"};
const withoutMAC: Device={...device,name:"缺少 MAC",mac:"",ip:"192.168.1.70"};
const root=createRoot(document.getElementById("root")!);
let candidates=[device];
function render(adapter=wlan,masked=false) {
  root.render(<CameraRecovery adapter={adapter} incoming={candidates} masked={masked}/>);
}
const check=(b:unknown,m:string)=>{if(!b)throw Error(m);};
let saved="",copied="",locks=0;
const peerXML="<Recovery/>";
const sharedItem={kind:"xml",name:"paired.xml",mediaType:"application/xml",size:peerXML.length,etag:'"fixture"',sha256:"b".repeat(64),vendor:"hikvision",serial:device.serial,ip:device.ip,source:"operator-selected"};
let revoked=false;
const exports400:unknown[][]=[];
const writes:{op:string;mac:string;code:string;password:string}[]=[];
const receipt=btoa("<Encrypt>synthetic-auth</Encrypt>");
const officialReceipt=btoa("m25r".repeat(43));
let selectedReceipt=receipt;
const receiptWrites:{receipt:string;confirmed:boolean;serial:string;path:string}[]=[];
const savedZips:unknown[][]=[];
window.NetPulseNative={
  getConnection:()=>JSON.stringify({port:location.port,token:"test"}),
  saveQrImage:(data:string)=>{saved=data;window.dispatchEvent(new CustomEvent("netpulse-qr-saved",{detail:"二维码已保存至相册"}));},
  copyText:(value:string)=>{copied=value;},
  enableDiscovery:()=>{locks++;},
  pickRecoveryXml:()=>setTimeout(()=>window.dispatchEvent(new CustomEvent("netpulse-recovery-xml",{detail:JSON.stringify({name:"Encrypt.xml",data:selectedReceipt})})),0),
  saveRecoveryFile:(...args:unknown[])=>{savedZips.push(args);},
  exportHikvision400:(...args:unknown[])=>{exports400.push(args);setTimeout(()=>window.dispatchEvent(new CustomEvent("netpulse-document",{detail:JSON.stringify({ok:true})})),0);},
} as typeof window.NetPulseNative;
const code=btoa("mobile-fixture".repeat(7)+String.fromCharCode(255,255,254,253,252,251,1));
const body: {adapter:string;source:string;mac:string}[]=[];
let discovered=[device,second,withoutMAC];
let discoveryBody: {adapter?:string;ip?:string}={};
let wire={qrText:code,questionsKnown:true,enabledQuestions:[2,9],questionError:""};
let pending:(()=>void)|undefined, blocked=false;
class FixtureXHR {
  url="";
  responseText="";
  status=200;
  onload=()=>{};
  onabort=()=>{};
  open(_:string,url:string){this.url=url;}
  abort(){this.onabort();}
  setRequestHeader(){}
  send(payload?:string) {
    let reply:unknown;
    this.status=200;
    if (this.url==="/api/discover") {
      discoveryBody=JSON.parse(payload!);
      reply={devices:discovered};
    }
    else if (this.url==="/api/cctv/sadp-recovery") {
      const q=JSON.parse(payload!);body.push(q);reply={...wire,xml400:{name:q.serial.slice(-9)+".xml",data:btoa(wire.qrText+q.serial)}};
    } else if (/^\/api\/cctv\/sadp-(reset|activate)$/.test(this.url)) {
      const write={...JSON.parse(payload!),op:this.url.split("-").pop()};
      writes.push(write);
      if(write.mac===second.mac && write.op==="reset"){
        this.status=400;reply={error:"模拟设备拒绝"};
      }else reply={ok:true};
    } else if(this.url.indexOf("/api/link/recovery/check-receipt?")===0) {
      reply={format:selectedReceipt===officialReceipt?"hikvision-receipt":"experimental"};
    } else if(this.url==="/api/cctv/sadp-receipt-reset"||this.url==="/api/cctv/sadp-experimental-receipt-reset"){
      receiptWrites.push({...JSON.parse(payload!),path:this.url});
      reply=this.url.endsWith("/sadp-receipt-reset")?{status:"success"}:{status:"unconfirmed",detail:"结果待核对：超时未收到设备回包。"};
    } else if(this.url==="/api/cctv/sadp-400-zip"){
      const devices=JSON.parse(payload!);
      check(devices.length===2&&devices.every((d:{challenge:string})=>d.challenge===code),"ZIP 未使用选中的原申请");
      reply={name:"海康400申请.zip",data:"UEs="};
    } else if (this.url==="/api/cctv/recovery-qr") reply={code:"fixture-email-qr"};
    else if (this.url==="/api/link/recovery/list") reply={documents:revoked?[]:[sharedItem],session:"fixture"};
    else if (this.url==="/api/link/recovery/xml") {
      const q=JSON.parse(payload!);
      check(q.session==="fixture"&&q.item.etag===sharedItem.etag,"配对目录与取件不一致");
      reply={data:btoa(peerXML),mediaType:"application/xml"};
    } else if (this.url.startsWith("/api/link/recovery/check-xml")) reply={format:"xml",root:"Recovery"};
    else throw Error("意外接口 "+this.url);
    this.responseText=JSON.stringify(reply);
    if(this.url==="/api/cctv/sadp-recovery" && blocked) pending=()=>this.onload();
    else setTimeout(()=>this.onload(),10);
  }
}
window.XMLHttpRequest=FixtureXHR as unknown as typeof XMLHttpRequest;
const button=(text:string)=>Array.from(document.querySelectorAll("button")).find(b=>b.textContent===text);
const picture=()=>document.querySelector<HTMLImageElement>('img[alt="设备重置二维码"]');
async function until(test:()=>unknown,msg:string) {
  for(let i=0;i<200;i++){if(test())return;await new Promise(done=>setTimeout(done,10));}
  throw Error(msg);
}
async function read() {
  button("一键获取重置二维码")!.click();
  await until(()=>!!picture(),"设备未显示二维码");
}
function select(index:number) {
  const list=document.querySelector("select")!;
  list.selectedIndex=index;
  list.dispatchEvent(new Event("change",{bubbles:true}));
}
async function checkPNG(img:HTMLImageElement) {
  await until(()=>img.complete&&img.naturalWidth>0,"图像解码失败");
  const qr=qrCode(0,"M");qr.addData(code);qr.make();
  const n=qr.getModuleCount(), scale=img.naturalWidth/(n+8);
  const canvas=document.createElement("canvas");canvas.width=canvas.height=img.naturalWidth;
  const ctx=canvas.getContext("2d")!;ctx.drawImage(img,0,0);
  for(let y=-4;y<n+4;y++)for(let x=-4;x<n+4;x++){
    const pixel=ctx.getImageData(Math.floor((x+4.5)*scale),Math.floor((y+4.5)*scale),1,1).data;
    const dark=x>=0&&x<n&&y>=0&&y<n&&qr.isDark(y,x);
    check((pixel[0]<128)===dark && pixel[3]===255,"二维码内容或留白错误");
  }
}
async function exercise(){
  check((window as Window & {findIndexMissingAtBoot?:boolean}).findIndexMissingAtBoot,"测试未移除浏览器自带的 findIndex");
  check([device,second].findIndex(d=>d.mac===second.mac)===1 && [device].findIndex(d=>d.mac===second.mac)===-1,"发布兼容脚本未恢复 findIndex");
  render();
  await until(()=>button("一键获取重置二维码"),"未发现本机入口");
  check(body.length===0,"选择设备时自动发出了恢复申请");
  check(!document.body.innerText.includes("生成官方入口二维码") && !document.body.innerText.includes("读取恢复邮箱二维码"),"高级功能未折叠");
  check(document.body.innerText.includes("海康威视") && document.body.innerText.includes("序列号"),"缺少设备摘要");
  const materials=button("读取材料目录")!.closest("details")!;
  check(!materials.open,"电脑共享入口应默认折叠");
  materials.querySelector("summary")!.click();
  button("读取材料目录")!.click();
  await until(()=>button("取回 paired.xml"),"手机未显示配对电脑文件");
  button("取回 paired.xml")!.click();
  await until(()=>document.body.innerText.includes("XML 根元素 Recovery"),"XML 未预览");
  button("选择位置并保存")!.click();
  check(savedZips.pop()?.join("|")==="recovery-xml|"+btoa(peerXML)+"|paired.xml","保存内容应与电脑共享内容完全相同");
  revoked=true;button("读取材料目录")!.click();
  await until(()=>document.body.innerText.includes("电脑当前没有共享材料"),"没有显示材料撤销");
  check(!button("选择位置并保存")&&!button("取回 paired.xml"),"刷新目录时应清理旧预览");
  materials.querySelector("summary")!.click();
  const first=button("一键导出 400 XML")!;
  const partner=first.closest("details")!;
  check(!partner.open && partner.querySelector("summary")?.textContent==="合作伙伴 400 XML 导出（可选）","XML 导出未默认收起");
  partner.querySelector("summary")!.click();
  first.click();first.click();
  await until(()=>!!picture() && exports400.length===1,"首次导出未同时打开保存和展示二维码");
  check(JSON.stringify(exports400[0])===JSON.stringify([code,device.serial,false]),"首次保存串或序列号与设备不同");
  check(button("重置所选设备密码") && body.length===1,"首次导出未保留安全码表单或重复请求");
  check(locks===1 && JSON.stringify(body[0])===JSON.stringify({adapter:"wlan0",source:wlan.ip,mac:"aa-bb-cc-dd-ee-fe",serial:device.serial,model:device.name}),"使用了错误的接口或 MAC");
  check(document.body.innerText.includes("已启用的密保题号：2、9"),"未显示密保题号");
  check(document.body.innerText.includes("海康威视ONLINE") && document.body.innerText.includes("从相册选图"),"缺少官方回件说明");
  await checkPNG(picture()!);
  button("保存到相册（发给微信/海康小程序）")!.click();check(saved===picture()!.src,"相册收到的 PNG 与显示不同");
  button("复制原文")!.click();check(copied===code,"复制时更改了设备返回的密文");
  check(document.querySelector('[role="dialog"][aria-label="本次设备重置二维码"]'),"二维码未在弹窗中显示");
  button("拿到安全码了 → 下一步设新密码")!.click(); await until(()=>!picture() && !!document.activeElement?.textContent?.includes("第 3 步 · 设置新密码"),"未转到设置新密码");
  const summary=(label:string)=>Array.from(document.querySelectorAll<HTMLElement>("summary")).find(s=>s.textContent===label)!;
  check(summary("更多找回方式（XML / 电脑直传 / 手工原文）") && !button("认证并读取设备二维码"),"本地材料入口缺失");
  wire={...wire,questionsKnown:false,enabledQuestions:[],questionError:"设备超时。"};
  await read();
  await until(()=>document.body.innerText.includes("密保启用状态未知"),"密保查询失败被当作未设置");
  // Two devices can claim the same IPv4; MAC remains part of the selection.
  candidates=[device,second,withoutMAC];render();
  await until(()=>document.querySelector("select")?.options.length===4,"同 IP 候选未分别列出");
  check(!button("一键获取重置二维码"),"多台设备时自动选中了第一台");
  select(2);
  await until(()=>document.querySelector("dl")?.textContent?.includes(second.serial!),"选第二台时未展示完整序列号");
  check(!button("认证并读取设备二维码"),"IP 冲突时展示了对设备 IP 发送凭据的入口");
  await until(()=>!picture(),"切换同 IP 设备未清除旧码");
  wire={...wire,questionsKnown:true,enabledQuestions:[],questionError:""};
  await read();check(body[body.length-1].mac===second.mac,"同 IP 的设备选择不正确");
  check(document.body.innerText.includes("设备未启用密保问题"),"已知空题号未区分");
  select(3);await until(()=>button("一键获取重置二维码")?.disabled,"没有 MAC 时仍可申请");
  select(1);await until(()=>!button("一键获取重置二维码")?.disabled,"无法重新选择设备");
  const beforeSwitch=exports400.length;blocked=true;button("一键导出 400 XML")!.click();await until(()=>pending,"申请未到接口");
  candidates=[device];render(wired);await until(()=>document.body.innerText.includes("eth0"),"网卡未切换");
  pending!();await new Promise(done=>setTimeout(done,30));check(!picture() && exports400.length===beforeSwitch,"旧网卡的迟到响应覆盖当前网卡或触发保存");
  blocked=false;await read();check(body[body.length-1].source===wired.ip,"请求未绑定新网卡");
  render(wired,true);await until(()=>!picture()&&!button("一键获取重置二维码"),"打码时仍显示设备材料");
  candidates=[];render();await until(()=>button("发现摄像头"),"未显示发现入口");
  const offline = button("导入本地 XML")!.closest("details")!;
  check(!offline.open,"本地材料应默认折叠");
  offline.querySelector("summary")!.click();
  selectedReceipt=btoa("<Recovery/>");
  button("导入本地 XML")!.click();
  await until(()=>document.body.innerText.includes("根元素 Recovery"),"无设备时应能预览手机本地 XML");
  selectedReceipt=receipt;
  input("粘贴申请原文",code);
  await until(()=>!button("将原文绘制为二维码")?.disabled,"未接受手工原文");
  button("将原文绘制为二维码")!.click();
  const manual = () => document.querySelector<HTMLImageElement>('img[alt="手工申请原文二维码"]');
  await until(manual,"未显示离线二维码");await checkPNG(manual()!);
  input("粘贴申请原文","错误\n内容");
  await until(()=>!manual(),"修改原文后旧二维码未清除");
  button("将原文绘制为二维码")!.click();
  await until(()=>document.body.innerText.includes("单行申请串"),"非法原文缺少就近提示");
  offline.querySelector("summary")!.click();
  button("发现摄像头")!.click();await until(()=>document.querySelector("select")?.options.length===4,"发现结果丢失设备或 MAC");
  select(1);await until(()=>button("一键获取重置二维码"),"无法选择发现结果");
  check(discoveryBody.ip===wlan.ip && discoveryBody.adapter===wlan.name,"发现未绑定选定网卡");
  await read();check(body[body.length-1].mac==="aa-bb-cc-dd-ee-fe","发现后丢失 MAC");
  discovered=[];button("发现摄像头")!.click();
  await until(()=>document.body.innerText.includes("本轮未收到摄像头应答"),"未保留旧应答");
  check(document.querySelector("select")!.options.length===4&&!button("一键获取重置二维码"),"未确认的旧设备仍可操作");
  candidates=[{...device,identityAmbiguous:true}];render();
  await until(()=>button("一键获取重置二维码")?.disabled,"身份歧义时仍可执行操作");
  check(!document.body.textContent?.includes("海康批量激活 / 重置"),"歧义对象进入批量列表");
  for(const ip of ["0.0.0.0","192.0.2.20"]) {
    candidates=[{...device,ip}];render();
    await until(()=>document.querySelector("select")?.selectedOptions[0]?.textContent?.includes(ip),"无管理地址设备显示失败");
    check(!button("认证并读取设备二维码"),"无管理地址仍提供邮箱认证");
    await read();
    check(body[body.length-1].mac==="aa-bb-cc-dd-ee-fe","邮箱地址问题阻断了 MAC 申请");
  }
  candidates=[{...device,ip:"192.168.1.80",vendor:"大华",method:"DHIP"}];render();
  await until(()=>document.body.innerText.includes("ConfigTool"),"未显示大华指引");
  check(!button("一键获取重置二维码") && button("打开官方指引")?.offsetWidth && !document.body.innerText.includes("生成官方入口二维码"),"非海康流程显示错误");
  candidates=[device,second];render();
  await until(()=>document.querySelector("select")?.options.length===3,"未显示两个候选");select(1);
  await until(()=>button("一键获取重置二维码"),"未返回海康恢复入口");
  await read();
  function input(label:string,value:string,scope:ParentNode=document) {
    const field=Array.from(scope.querySelectorAll("label.field")).find(l=>l.firstElementChild?.textContent===label);
    const box=field?.querySelector("input, textarea");
    if(!box) throw Error("缺少字段 "+label);
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(box),"value")!.set!.call(box,value);
    box.dispatchEvent(new Event("input",{bubbles:true}));
  }
  const beforeReuse=body.length;
  button("一键导出 400 XML")!.click();
  check(body.length===beforeReuse && JSON.stringify(exports400.slice(-1))===JSON.stringify([[code,device.serial,false]]),"400 XML 未复用当前材料或分享内容错误");
  const pastedCode="QUJD".repeat(43);
  const codeField=Array.from(document.querySelectorAll("label.field")).find(l=>l.firstElementChild?.textContent==="官方安全码或长口令");
  check(codeField?.querySelector("input")?.maxLength===2048,"找回输入仍会截断长口令");
  input("官方安全码或长口令",pastedCode);
  input("新管理员密码（8–16 位字母/数字/符号）","Fixture123!");
  await until(()=>!button("重置所选设备密码")?.disabled,"单台写回入口不可用");
  button("重置所选设备密码")!.click();
  await until(()=>button("确认执行"),"单台重置未显示确认");
  check(writes.length===0,"单台重置在确认前写入");
  button("确认执行")!.click();
  await until(()=>document.body.innerText.includes("设备已受理。"),"单台重置未回显");
  check(writes[0]?.mac==="aa-bb-cc-dd-ee-fe" && writes[0].code===pastedCode,"单台重置发送错误");

  const batch=summary("海康批量激活 / 重置").parentElement!;
  summary("海康批量激活 / 重置").click();
  batch.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')[0].click();
  input("统一密码（8–16 位字母/数字/符号）","Init1234",batch);
  await until(()=>!button("批量激活")?.disabled,"未激活设备无法激活");
  button("批量激活")!.click();
  await until(()=>button("确认执行"),"缺少批量激活确认");
  button("确认执行")!.click();
  await until(()=>document.body.innerText.includes("设备已受理激活"),"批量激活未回显");
  check(writes[1]?.op==="activate" && writes[1].code==="","激活请求有误");
  batch.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')[1].click();
  button("批量获取二维码和 400 XML")!.click();
  await until(()=>batch.querySelectorAll("img").length===2,"批量取件未逐台显示二维码");
  button("批量导出 400 ZIP")!.click();
  await until(()=>savedZips.length===1,"批量 ZIP 未交给系统保存");
  check(JSON.stringify(savedZips[0])===JSON.stringify(["recovery-zip","UEs=","海康400申请.zip"]),"批量 ZIP 保存格式错误");
  input("统一密码（8–16 位字母/数字/符号）","Changed123!",batch);
  input("重置安全码（每行：序列号或 IP 空格 8 位安全码）","D12345678 AAAB1234\nD12345679 BBBA1234",batch);
  await until(()=>!button("批量重置")?.disabled,"批量重置入口不可用");
  button("批量重置")!.click();
  await until(()=>button("确认执行"),"缺少批量重置确认");
  button("确认执行")!.click();
  await until(()=>document.body.innerText.includes("模拟设备拒绝"),"批量失败未回显");
  check(writes.length===4 && writes[2].code==="AAAB1234" && writes[3].code==="BBBA1234" && writes[3].mac===second.mac,"批量匹配或执行顺序错误");
  button("选择回执 XML")!.click();
  await until(()=>document.body.innerText.includes("已选择 Encrypt.xml"),"没有载入回执");
  input("新管理员密码（8–16 位字母/数字/符号）","Receipt123!");
  button("重置所选设备密码")!.click();
  await until(()=>document.body.innerText.includes("尚未针对这种回执格式完成实机抓包验证"),"缺少实验二次确认");
  check(receiptWrites.length===0,"未经确认即提交");
  const receiptDialog=()=>document.querySelector('[aria-label="确认实验性回执重置"]');
  (receiptDialog()!.querySelector("button") as HTMLButtonElement).click();
  await until(()=>!receiptDialog(),"取消未关闭回执确认");
  check(receiptWrites.length===0,"取消后发去了请求");
  button("重置所选设备密码")!.click();
  await until(()=>receiptDialog(),"未再次显示回执确认");
  const confirmReceipt=Array.from(receiptDialog()!.querySelectorAll("button")).find(b=>b.textContent==="确认执行");
  confirmReceipt!.click();
  await until(()=>document.body.innerText.includes("待核对：超时未收到设备回包"),"回执结果未真实回显");
  check(receiptWrites.length===1 && receiptWrites[0].receipt===receipt && receiptWrites[0].confirmed && receiptWrites[0].serial===device.serial,"回执丢失、匹配错误或自动重试");
  selectedReceipt=officialReceipt;
  button("选择回执 XML")!.click();
  await until(()=>document.body.innerText.includes("海康官方单行回执"),"正式回执未识别");
  check((codeField?.querySelector("input") as HTMLInputElement).value===atob(officialReceipt),"正式回执未回填至同一表单");
  input("新管理员密码（8–16 位字母/数字/符号）","Receipt123!");
  button("重置所选设备密码")!.click();
  await until(()=>document.querySelector('[aria-label="确认重置所选设备密码"]'),"缺少正式通道确认");
  check(receiptWrites.length===1,"正式回执未经确认即提交");
  button("确认执行")!.click();
  await until(()=>document.body.innerText.includes("设备已受理。"),"正式回执设备结果未展示");
  check(receiptWrites.length===2&&receiptWrites[1].receipt===officialReceipt&&receiptWrites[1].path.endsWith("/sadp-receipt-reset"),"正式回执未按原文单次提交");
  // The same form accepts an official receipt delivered from Android share or LAN transfer.
  const shared={id:"external-share", name:"Encrypt_shared.xml",data:officialReceipt};
  root.render(<CameraRecovery adapter={wlan} incoming={candidates} masked={false} sharedXML={shared}/>);
  await until(()=>document.body.innerText.includes("已选择 Encrypt_shared.xml"),"分享回执未自动载入");
  check(codeField?.querySelector("input")?.value===atob(officialReceipt),"分享回执未回填");
  check(receiptWrites.length===2 && writes.length===4,"接收回执时触发了写入");
  document.body.dataset.result="RECOVERY_PASS";
}
exercise().catch(error=>{document.body.dataset.result=String(error);});
