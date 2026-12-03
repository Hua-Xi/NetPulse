import qrCode from "qrcode-generator";

export function makeQR(text:string) {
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
