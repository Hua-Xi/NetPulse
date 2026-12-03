import DropPanel,{type Snapshot,type Peer} from "./DropPanel";
import {setDropCode} from "./dropCode";
import {QR} from "./FieldKit";
import {BrowserOpenURL,ClipboardSetText} from "../wailsjs/runtime/runtime";
type API={DropOpenInbox():Promise<void>;DropReadQR():Promise<string>;DropStart():Promise<void>;DropStop():Promise<void>;DropStatus():Promise<Snapshot>;DropConnect(a:string):Promise<Peer>;DropText(a:string,t:string):Promise<string>;DropFiles(a:string):Promise<void>;DropForget(a:string):Promise<void>;DropDecide(id:string,ok:boolean):Promise<void>;DropCancel(id:string):Promise<void>;DropAuto(yes:boolean):Promise<void>;DropSave(id:string):Promise<void>};
export default function DesktopDrop(){
 const a=window.go?.main?.App as unknown as API;
 if(!a?.DropStatus)return <p>当前核心未提供快传。</p>;
 return <DropPanel api={{status:()=>a.DropStatus(),start:()=>a.DropStart(),stop:()=>a.DropStop(),connect:v=>a.DropConnect(v),
 text:(v,t)=>a.DropText(v,t),file:v=>a.DropFiles(v),forget:v=>a.DropForget(v),decide:(id,ok)=>a.DropDecide(id,ok),cancel:id=>a.DropCancel(id),auto:y=>a.DropAuto(y),openInbox:()=>a.DropOpenInbox(),save:id=>a.DropSave(id),copy:ClipboardSetText,link:BrowserOpenURL,
 scan:()=>{void a.DropReadQR().then(text=>{if(text)window.dispatchEvent(new CustomEvent("netpulse-qr-image",{detail:JSON.stringify({text})}))}).catch(e=>window.dispatchEvent(new CustomEvent("netpulse-qr-image",{detail:JSON.stringify({error:String(e)})})))},
 qr:url=><QR url={url} label="本机快传接收码"/>,recover:t=>{setDropCode(t);window.dispatchEvent(new CustomEvent("netpulse-device-transfer",{detail:"recovery"}))}}}/>
}
