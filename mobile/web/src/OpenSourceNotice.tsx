import Confirmation from "./Confirmation";

export const openSourcePreference = "openSourceNotice";

export function OpenSourceMessage() {
  return <>
    <p><strong>NetPulse 网脉是免费开源软件。</strong>官方下载和使用无需付费。</p>
    <p>如果你是付费购买本软件，请联系卖家或在原交易平台申请退款。</p>
    <p>官方发布地址为 github.com/Hua-Xi/NetPulse。</p>
  </>;
}

export function OpenSourceNotice({ dismiss }: { dismiss: () => void }) {
  return <Confirmation title="免费开源说明" cancel={dismiss} cancelLabel="知道了">
    <OpenSourceMessage />
  </Confirmation>;
}
