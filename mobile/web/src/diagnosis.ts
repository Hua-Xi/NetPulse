import type { Probe, Stage } from "./types";

export function linkHelp(hasInterface: boolean) {
  return hasInterface
    ? "当前网卡没有默认网关。如果在家上网，请检查路由器和 Wi-Fi 后刷新。直连摄像头时，可以填写设备地址继续检测。"
    : "手机还没有取得网络地址。请先连接家里的 Wi-Fi，或插好工程宝网线，再点「重新读取网卡」。";
}

export function gatewayUrl(gateway: string) {
  if (!gateway) return "";
  return gateway.includes(":")
    ? "http://[" + gateway.replace("%", "%25") + "]"
    : "http://" + gateway;
}

// Android can supply a scoped IPv6 gateway. WebView's URL parser rejects the
// interface zone, so validate the address and keep its zone for Go's socket.
export function httpTargetHost(address: string) {
  if (!/^https?:\/\//i.test(address)) return "";
  let zone = "";
  const browserAddress = address.replace(
    /^(https?:\/\/\[[a-f\d:.]+)%25([\w.~-]+)\]/i,
    (_, host: string, name: string) => {
      zone = "%" + name;
      return host + "]";
    },
  );
  try {
    const url = new URL(browserAddress);
    return url.username || url.password
      ? ""
      : url.hostname.replace(/^\[|\]$/g, "") + zone;
  } catch {
    return "";
  }
}

// Older cores returned only ok and detail. Never copy a raw error or host into a public report.
export function stageEvidence(stage: Stage) {
  if (stage.status && stage.summary)
    return { status: stage.status, text: stage.summary };
  if (stage.detail === "未执行") return { status: "not_run", text: "未执行" };
  if (stage.name === "DNS" && stage.detail.includes("跳过"))
    return { status: "skipped", text: "目标为 IP，跳过域名查询" };
  if (stage.name === "网关" && stage.detail === "未获取网关")
    return { status: "skipped", text: "未取得网关，已跳过" };
  if (stage.name === "TCP/TLS") {
    if (stage.detail === "TCP 已连接")
      return {
        status: "passed",
        text: "TCP 已连接，HTTP 明文连接，未使用 TLS",
      };
    if (stage.detail.includes("证书校验通过"))
      return { status: "passed", text: "TCP 已连接，TLS 握手及证书校验通过" };
    if (stage.detail.startsWith("TLS 握手失败"))
      return { status: "failed", text: "TCP 已连接，TLS 握手失败" };
  }
  return {
    status: stage.ok ? "passed" : "failed",
    text: stage.ok ? "通过" : "待查",
  };
}

export function probeConclusion(result: Probe, isGateway: boolean) {
  const subject = isGateway ? "网关" : "目标设备";
  if (result.unavailable) return "探测未完成";
  if (!result.online) return subject + "未回应";
  if (result.detail === "主机回应，端口拒绝连接")
    return subject + "可达，端口拒绝连接";
  if (result.detail === "端口已连接") return subject + "的 TCP 端口可连接";
  return subject + "可达";
}
