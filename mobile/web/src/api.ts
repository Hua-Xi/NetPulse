import type { Native } from "./types";
export function native(): Native {
  if (!window.NetPulseNative)
    throw Error("请在 NetPulse Mobile 安卓应用中打开此功能。");
  return window.NetPulseNative;
}
export function request<T>(path: string, body?: unknown, onStart?: (xhr: XMLHttpRequest) => void): Promise<T> {
  return new Promise((resolve, reject) => {
    const con = JSON.parse(native().getConnection());
    if (
      location.hostname !== "127.0.0.1" ||
      location.port !== String(con.port) ||
      !con.token
    )
      throw Error("本地核心连接已失效，请重新打开工作台。");
    const xhr = new XMLHttpRequest();
    xhr.open(body === undefined ? "GET" : "POST", "/api/" + path);
    const cameraBatch = path === "cctv/preview" || path === "cctv/apply" || path === "cctv/reboot";
    const audit = path === "fabric/audit" || path === "fabric/trace";
    const localRead = path === "trees" || path === "project" || path === "interfaces" || path === "trees/library";
    xhr.timeout = localRead ? 5000 : cameraBatch || path === "root/run" ? 195000 : path === "root/toggle" ? 130000 : audit ? 105000 : path === "scan" ? 120000 : 45000;
    xhr.setRequestHeader("X-NetPulse-Token", con.token);
    let payload: string | ArrayBuffer | null = null;
    if (body instanceof ArrayBuffer) {
      xhr.setRequestHeader("Content-Type", "application/octet-stream");
      payload = body;
    } else if (body !== undefined) {
      xhr.setRequestHeader("Content-Type", "application/json");
      payload = JSON.stringify(body);
    }
    xhr.onload = () => {
      try {
        const data = JSON.parse(xhr.responseText);
        if (xhr.status < 200 || xhr.status >= 300)
          throw Error(data.error || "本地核心请求失败");
        if (/(-start|\/(start|sink|probe|morse|stop|receive-stop))$/.test(path)) window.NetPulseNative?.refreshBackgroundTasks?.();
        resolve(data);
      } catch (err) {
        reject(err);
      }
    };
    xhr.onerror = () => reject(Error(localRead ? "无法连接本机核心，请重试。" : "无法连接本机核心，请重新打开工作台。"));
    xhr.ontimeout = () => reject(Error(localRead ? "本机核心读取超时。" : "等待超时，请核对目标和当前网络。"));
    xhr.onabort = () => reject(Error("请求已取消。"));
    onStart?.(xhr);
    xhr.send(payload);
  });
}
export function message(err: unknown) {
  return err instanceof Error ? err.message : "操作未完成，请重试。";
}
