import { useState } from "react";
import * as api from "../wailsjs/go/main/App";

const guides = [
  [
    "海康",
    "在同一网段打开 SADP，选设备后点“忘记密码”，导出设备生成的 XML。将 XML 和铭牌照片交给官方支持。收到回执后在原设备的 SADP 窗口导入并设新密码。",
    "https://www.hikvision.com/content/dam/hikvision/usa/support/tb/Password-Reset-Procedure-via-SADP.pdf",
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
type FileRow = { ip: string; serial: string; payload: string };
export function CameraRecovery() {
  const [ip, setIP] = useState(""),
    [serial, setSerial] = useState(""),
    [rows, setRows] = useState<FileRow[]>([]);
  const [notice, setNotice] = useState("");
  return (
    <details className="camera-recovery">
      <summary>新机激活与忘记密码</summary>
      <p>
        新设备先在厂商激活页核对铭牌、设置管理员密码。能正常登录后，再用上方的批量配置。
      </p>
      {guides.map(([brand, steps, link]) => (
        <details key={brand}>
          <summary>{brand}找回密码</summary>
          <p>
            {steps}{" "}
            <a href={link} target="_blank" rel="noreferrer">
              查看官方说明
            </a>
          </p>
        </details>
      ))}
      <h4>整理海康 SADP 请求包</h4>
      <p>
        每个 XML 配一个 IP
        和序列号，发给厂商时能对上机器。等待回执期间保持设备供电。
      </p>
      <div className="onsite-fields">
        <label>
          原设备 IP
          <input value={ip} onChange={(e) => setIP(e.target.value)} />
        </label>
        <label>
          铭牌序列号
          <input value={serial} onChange={(e) => setSerial(e.target.value)} />
        </label>
        <label>
          加入原厂请求 XML
          <input
            type="file"
            accept=".xml"
            disabled={!ip || !serial || rows.length >= 64}
            onChange={async (e) => {
              const file = e.target.files?.[0];
              if (!file) return;
              e.target.value = "";
              if (file.size > 128 * 1024) {
                setNotice("单个 XML 最多 128 KiB");
                return;
              }
              try {
                const bytes = new Uint8Array(await file.arrayBuffer());
                let raw = "";
                for (let i = 0; i < bytes.length; i += 8192)
                  raw += String.fromCharCode(...bytes.subarray(i, i + 8192));
                setRows((v) => [
                  ...v,
                  { ip: ip.trim(), serial: serial.trim(), payload: btoa(raw) },
                ]);
                setIP("");
                setSerial("");
                setNotice("");
              } catch {
                setNotice("读取文件失败");
              }
            }}
          />
        </label>
      </div>
      {rows.map((r, i) => (
        <p key={i}>
          {r.ip} · {r.serial}{" "}
          <button
            onClick={() => setRows((v) => v.filter((_, index) => index !== i))}
          >
            移除
          </button>
        </p>
      ))}
      <button
        disabled={!rows.length}
        onClick={() =>
          void api
            .SaveRecoveryRequests(rows)
            .then((p) => {
              if (p) setNotice("已保存请求包");
            })
            .catch((e) => setNotice(String(e)))
        }
      >
        保存请求 ZIP
      </button>
      {notice && <p role="status">{notice}</p>}
    </details>
  );
}
