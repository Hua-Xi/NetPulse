import type { CameraDetails } from "./CameraFields";

export const recoveryVendors = {
  dahua: {
    label: "大华 IPC / NVR",
    steps: ["在设备网页或 ConfigTool 选择对应设备，打开密码重置。根据该固件公布的方式选择邮箱、二维码或 XML。", "使用 DMSS 扫描设备给出的找回二维码，在预留邮箱接收验证码。XML 方式需在 ConfigTool 导出 ExportFile.xml，由官方支持验证后返回 Result.xml，再在原重置窗口导入。"],
    url: "https://dahuawiki.com/FAQ/Password_Reset_IPC_ConfigTool",
    qr: true,
  },
  uniview: {
    label: "宇视 IPC",
    steps: ["打开所选设备的登录页，或在 EZTools 里核对设备序列号，进入忘记密码。", "按此固件提供的二维码、绑定邮箱或官方申请入口核验身份。提交申请时准备机身序列号、设备显示的日期和所有权凭证，在原设备使用厂家回件。"],
    url: "https://www.uniview.com/res/202504/30/20250430_1958213_How%20to%20Retrieve%20a%20Uniview%20Camera%27s%20Password_974041_168459_0.pdf",
    qr: true,
  },
  vigi: {
    label: "TP-LINK VIGI",
    steps: ["在 VIGI 摄像机网页、VIGI 客户端或 NVR 的登录页进入忘记密码，核对绑定邮箱。", "按设备页面提示发送验证码。如果设备离线并显示找回二维码，用已登录的 VIGI App 扫描。去预留邮箱取回验证码，在同一设备完成重设。"],
    url: "https://www.tp-link.com/ca/support/faq/2870/",
    qr: true,
  },
  tplinkcn: {
    label: "普联国内安防 IPC / NVR",
    steps: ["用电脑上的 TP-LINK 安防系统，在同网段发现设备并进入忘记密码。", "按在线身份核验完成重设。离线时在厂商客户端选暂时无法联网，向官方“TP-LINK安防服务”提交它显示的安全码，将官方验证码填回原设备窗口。"],
    url: "https://security.tp-link.com.cn/m/service2/detail_article_2966.html",
    qr: false,
  },
  mercury: {
    label: "水星安防 IPC",
    steps: ["已绑定的设备可在水星安防 App 内进入摄像机设置。电脑端可在水星安防系统的未添加设备列表中选择更多、设置密码、忘记密码。", "使用绑定的 MERCURY ID 或客户端手机核验。离线时按型号在原厂工具查看安全码，向官方“MERCURY水星服务”申请验证码并填回原窗口。"],
    url: "https://service.mercurycom.com.cn/article-1578.html",
    qr: false,
  },
  tapo: {
    label: "Tapo 摄像机账户",
    steps: ["在已绑定设备的 Tapo App 里打开实况，进入设备设置、高级设置、摄像机账户。该账户用于第三方 RTSP / ONVIF 连接。", "按应用显示的身份验证或忘记密码选项操作。摄像机账户和 TP-Link ID 各有自己的恢复入口。"],
    url: "https://www.tp-link.com/uk/support/faq/2790/",
    qr: false,
  },
  xm: {
    label: "雄迈 IPC / DVR",
    steps: ["在本机核对机身品牌和型号。部分 H.265 DVR 的本地登录屏提供安全问题或找回二维码，请使用设备显示的验证步骤。", "OEM 机型和 IPC 的找回方式可能不同。若设备没有找回入口，准备铭牌和归属证明，交由相应品牌售后或雄迈技术支持核验。"],
    url: "https://www.xiongmaitech.com/news/info/10/152",
    qr: true,
  },
};
export type RecoveryVendor = keyof typeof recoveryVendors;

export function knownRecoveryVendor(d?: CameraDetails): RecoveryVendor | undefined {
  if (!d) return;
  const name = [d.vendor, d.model, ...(d.protocols || [])].join(" ");
  if (/dahua|大华|DHIP/i.test(name)) return "dahua";
  if (/uniview|宇视/i.test(name)) return "uniview";
  if (/xiongmai|雄迈/i.test(name)) return "xm";
  if (/mercury|水星|\bM(?:IPC|NVR)/i.test(name)) return "mercury";
  if (/vigi/i.test(name)) return "vigi";
  if (/TL-(?:IPC|NVR|NAIPC)/i.test(name)) return "tplinkcn";
  if (/Tapo/i.test(name)) return "tapo";
  // TDP is shared across product lines. A selected camera without a model/brand
  // marker requires the operator to choose its exact product family.
  return;
}
export function supportsVendorDesk(d?: CameraDetails) {
  return !!(knownRecoveryVendor(d) || d?.protocols?.includes("TDP"));
}
export function localRecoveryURL(ip: string, port: string, https: boolean) {
  const parts = ip.split(".");
  if (parts.length !== 4 || parts.some(x => !/^(0|[1-9]\d{0,2})$/.test(x) || +x > 255) ||
      +parts[0] === 0 || +parts[0] >= 224 || +parts[0] === 127) return "";
  if (port && (!/^[1-9]\d{0,4}$/.test(port) || +port > 65535)) return "";
  return (https ? "https://" : "http://") + ip + (port ? ":" + port : "") + "/";
}
