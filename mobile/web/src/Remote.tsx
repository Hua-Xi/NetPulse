import { useState } from "react";
import { MonitorSmartphone } from "lucide-react";
import { native } from "./api";
import { Card, Notice } from "./ui";

export default function Remote({ masked }: { masked: boolean }) {
  const [error, setError] = useState("");
  function open() {
    if (masked) return;
    const driver = native() as ReturnType<typeof native> & {
      openRemote?: (url: string, pin: string) => void;
    };
    if (!driver.openRemote) {
      setError("请在新版 NetPulse Mobile 安卓应用中打开桌面遥控。");
      return;
    }
    setError("");
    driver.openRemote("", "");
  }
  return (
    <Card title="电脑遥控" extra={<MonitorSmartphone />}>
      <p>{masked ? "关闭外发打码后可打开电脑遥控页。" : "手机和电脑连入同一局域网后，扫描电脑版显示的二维码，或输入地址和六位 PIN。"}</p>
      <button type="button" disabled={masked} onClick={() => { try { open(); } catch { setError("请在安卓应用中使用电脑遥控。"); } }}>扫码或输入地址</button>
      {error && !masked && <Notice>{error}</Notice>}
    </Card>
  );
}
