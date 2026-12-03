import type { Device } from "./types";

export const recoveryBrands = {
  hikvision: { name: "海康威视", url: "https://www.hikvision.com/cn/password-reset/", guide: "手机或工程宝与设备接在同一局域网时，可用所选网卡和设备 MAC 获取本次找回二维码。已配置恢复邮箱的设备也可使用管理员凭据读取邮箱二维码。", xml: true, qr: true },
  dahua: { name: "大华", url: "https://dahuawiki.com/FAQ/Password_Reset_IPC_ConfigTool", guide: "使用 ConfigTool 的 Password Reset 为所选设备导出 ExportFile.xml，提交官方支持。收到 Result.xml 后在同一轮找回操作中导入，并在设备上设置新密码。支持邮箱验证的机型可按设备提示用 DMSS 扫码。", xml: true, qr: true },
  tplink: { name: "TP-LINK 安防", url: "https://security.tp-link.com.cn/service/detail_article_3936.html", guide: "在安防客户端或录像机的忘记密码页记录所选设备的安全码。在「TP-LINK 安防服务」的密码重置入口提交，收到临时密码后回原窗口完成重设。", xml: false, qr: false },
  vigi: { name: "TP-LINK VIGI", url: "https://www.tp-link.com/ca/support/faq/2870/", guide: "按 VIGI 登录页显示的选项操作。已配置恢复邮箱的设备可通过邮箱验证，提供二维码的机型按原厂提示使用 VIGI App 扫码。", xml: false, qr: true },
  tapo: { name: "Tapo", url: "https://www.tp-link.com/uk/support/faq/2790/", guide: "Tapo 使用 TP-Link ID 登录。请在 Tapo App 的登录页选择忘记密码，通过绑定邮箱恢复账号。若问题是摄像机本地账户，请在已授权 App 中核对对应摄像机的本地账户设置。", xml: false, qr: false },
  mercury: { name: "水星", url: "https://service.mercurycom.com.cn/article-1578.html", guide: "在水星安防客户端的忘记密码页通过已绑定的 MERCURY ID 验证。若客户端提示使用安全码，请记录原文和设备 IP，并按水星支持指引提交。", xml: false, qr: false },
  uniview: { name: "宇视", url: "https://www.uniview.com/res/202504/30/20250430_1958213_How%20to%20Retrieve%20a%20Uniview%20Camera%27s%20Password_974041_168459_0.pdf", guide: "在设备的忘记密码页核对序列号和设备日期。按型号选择预留邮箱、EZView 扫码或原厂恢复申请，收到验证码后回原设备完成验证。", xml: false, qr: true },
  xiongmai: { name: "雄迈 / 雄迈方案", url: "https://www.xiongmaitech.com/about/contact/3", guide: "先核对机身品牌和具体型号。仅当该型号的本机找回页提供二维码时，按该页要求使用官方应用验证。其他机型请联系设备品牌或雄迈技术支持，并提供型号、机身序列号及设备显示的日期。", xml: false, qr: true },
} as const;
export type RecoveryBrand = keyof typeof recoveryBrands;

export function recoveryBrand(d?: Device): RecoveryBrand | "" {
  if (!d) return "";
  const text = [d.method, d.vendor, d.name].join(" ");
  if (/SADP|hikvision|海康/i.test(text)) return "hikvision";
  if (/DHIP|dahua|大华/i.test(text)) return "dahua";
  if (/uniview|宇视|宇視|\bUNV\b/i.test(text)) return "uniview";
  if (/xiongmai|雄迈|雄邁|XMeye|DVRIP/i.test(text)) return "xiongmai";
  if (/mercury|水星/i.test(text)) return "mercury";
  if (/\bVIGI\b/i.test(text)) return "vigi";
  if (/Tapo/i.test(text)) return "tapo";
  if (/TL-(?:IPC|NVR|NAIPC)/i.test(text)) return "tplink";
  return "";
}
export function recoveryDocumentLabel(brand: RecoveryBrand, name: string) {
  if (brand === "dahua") {
    if (/^exportfile\.xml$/i.test(name)) return "ConfigTool 导出申请文件名";
    if (/^result\.xml$/i.test(name)) return "ConfigTool 官方回件文件名";
  }
  return "XML 文件";
}

export type RecoveryItem = {
  kind: "xml"|"qr"; name:string; mediaType:string; size:number; etag:string; sha256:string;
  vendor:string; vendorLabel?:string; ip?:string; serial?:string; source:string;
};

function itemBrand(item:RecoveryItem): RecoveryBrand | "" {
  if (item.vendor === "tplinkcn") return "tplink";
  if (item.vendor === "xm") return "xiongmai";
  if (item.vendor === "tplink" && /vigi/i.test(item.vendorLabel||"")) return "vigi";
  if (item.vendor === "tplink" && /tapo/i.test(item.vendorLabel||"")) return "tapo";
  return Object.prototype.hasOwnProperty.call(recoveryBrands,item.vendor) ? item.vendor as RecoveryBrand : "";
}

export function materialMismatch(item:RecoveryItem, brand:RecoveryBrand|"", device?:Device) {
  const vendor = itemBrand(item);
  if (brand && vendor && vendor!==brand) return "共享材料的品牌与当前选择不同。";
  if (device?.serial && item.serial && device.serial!==item.serial) return "共享材料的序列号与所选设备不同。";
  if (device?.ip && item.ip && device.ip!==item.ip) return "共享材料的 IP 与所选设备不同。";
  return "";
}

export function describeMaterial(item:RecoveryItem) {
  const vendor = itemBrand(item);
  const name = vendor ? recoveryBrands[vendor].name : "品牌未确认";
  const source = item.source==="device-response" ? "电脑版记录为设备接口回包" :
    item.source==="vendor-export" ? "电脑版记录为原厂工具导出" :
    item.source==="operator-selected" ? "电脑操作者选定，仅表示人工关联" : "材料来源未确认";
  return [name,"IP "+(item.ip||"未提供"),"序列号 "+(item.serial||"未提供"),source].join(" · ");
}
