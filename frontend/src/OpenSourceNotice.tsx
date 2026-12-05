import { useState } from "react";
import { Dialog } from "./Dialog";

const preference = "netpulse.openSourceNotice";

export function OpenSourceMessage() {
  return <>
    <p><strong>NetPulse 网脉是免费开源软件。</strong>官方下载和使用无需付费。</p>
    <p>如果你是付费购买本软件，请联系卖家或在原交易平台申请退款。</p>
    <p>官方发布地址为 github.com/Hua-Xi/NetPulse。</p>
  </>;
}

export function OpenSourceNotice() {
  const [visible, setVisible] = useState(() => {
    try {
      return localStorage.getItem(preference) !== "seen";
    } catch {
      return true;
    }
  });
  if (!visible) return null;

  function dismiss() {
    setVisible(false);
    try {
      localStorage.setItem(preference, "seen");
    } catch {}
  }

  return <Dialog title="免费开源说明" close={dismiss}>
    <OpenSourceMessage />
    <footer>
      <button type="button" className="button primary" data-initial-focus onClick={dismiss}>知道了</button>
    </footer>
  </Dialog>;
}
