import type {cctvprov} from "../wailsjs/go/models";

export type Saved400 = cctvprov.Request400 & {qrText?: string};

const miniProgramQRPrefix = "https://support.hikvision.com/online?code=";

export function recoveryQRText(result: cctvprov.SADPMaterial, model?: string, serial?: string): string {
  const qr = result.qrText || "";
  const name = model?.trim() || "";
  if (!result.challenge || qr !== result.challenge || !/^[A-Za-z0-9][A-Za-z0-9._/-]{0,95}$/.test(name)) return qr;
  if (result.requestType === "getcode") {
    return miniProgramQRPrefix + "B:" + name + "**" + result.challenge;
  }
  const fullSerial = serial?.trim() || "";
  if (result.requestType === "getencryptstring" && /^[!-~]{7,55}[A-Za-z0-9]{9}$/.test(fullSerial)) {
    return miniProgramQRPrefix + name + "**" + result.challenge + fullSerial;
  }
  return qr;
}

export const guides = [
  [
    "海康",
    "在同一网段打开 SADP，选设备后点“忘记密码”，导出设备生成的 XML。将 XML 和铭牌照片交给官方支持。收到回执后在原设备的 SADP 窗口导入并设新密码。",
    "https://pro-av.hikvision.com/content/dam/hikvision/en/support/how-to/password-reset/Reset-password-with-xml-file-via-SADP-on-computer.pdf",
  ],
  [
    "大华",
    "在设备登录页打开找回密码，根据该设备的提示，用 DMSS 扫码并通过预留的身份验证方式完成找回。",
    "https://www.dahuasecurity.com/asset/upload/uploads/soft/20200604/DMSS-App_Users-Manual_V1.1.0.pdf",
  ],
  [
    "宇视",
    "备好设备序列号、设备当前日期和所有权凭证，向宇视提交恢复申请。在对应设备上使用官方回复。",
    "https://global.uniview.com/res/202504/27/20250427_1958009_How%20to%20Submit%20a%20Password%20Reset%20Request%20on%20Uniview%E2%80%99s%20Official%20Website_1013681_168459_0.pdf",
  ],
  [
    "TP-Link",
    "在 VIGI 登录页点“忘记密码”，选择这台机器已设置的邮箱、安全问题或二维码验证方式。没有可用选项时联系技术支持。",
    "https://www.tp-link.com/uk/support/faq/2870/",
  ],
];
