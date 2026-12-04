// SPDX-License-Identifier: GPL-3.0-only
import { askDiagnosticAI } from "./diagnosticAI";

type Stream = {
  id: string; ip?: string; codec?: string; width?: number; height?: number; fps?: number;
  configKbps?: number; liveKbps?: number;
};
export type StreamSummary = {
  streams?: Stream[]; high?: Stream[]; configMbps: number; liveMbps: number;
  liveCount: number; configCount: number; savingsMbps: number;
};
export function NVRStreams({ summary, masked=false }: { summary?: StreamSummary; masked?: boolean }) {
  if (!summary) return null;
  const streams = summary.streams || [];
  const high = summary.high || [];
  const rates = "实时报送 " + (summary.liveCount ? summary.liveMbps.toFixed(1) + " Mbps（" + summary.liveCount + " 路）" : "未上报") +
    " · 配置上限 " + (summary.configCount ? summary.configMbps.toFixed(1) + " Mbps（" + summary.configCount + " 路）" : "未上报");
  const candidates = high.length ? "通道 " + high.map(row => row.id).join("、") + " 使用 H.264 或超过 4 Mbps。先核对业务画质要求，再评估 H.265 和 2–4 Mbps。按 4 Mbps 上限粗估可减少 " + summary.savingsMbps.toFixed(1) + " Mbps。" : "";
  return <section className="lanbench-card">
    <h3>主码流与接入带宽</h3>
    <p>{rates}</p>
    {Math.max(summary.configMbps, summary.liveMbps) > 450 && <p className="lanbench-warning">已上报项合计高于 450 Mbps，请核对录像机接入口负载。</p>}
    {candidates && <p>{candidates}</p>}
    <details><summary>查看各通道码流</summary>
      {streams.length ? streams.map(row => <p key={row.id}>
        {row.id} · {row.codec || "编码未上报"} · {row.width && row.height ? row.width + "×" + row.height : "分辨率未上报"} · {row.fps ? row.fps + " fps" : "帧率未上报"}<br />
        实时 {row.liveKbps ? row.liveKbps + " kbps" : "未上报"} · 配置 {row.configKbps ? row.configKbps + " kbps" : "未上报"} · 源地址 {masked ? "已打码" : row.ip || "未上报"}
      </p>) : <p>设备没有上报码流明细。</p>}
    </details>
    <button onClick={() => askDiagnosticAI("录像机码流体检", [rates,candidates].filter(Boolean).join("\n"))}>交给 AI 分析</button>
  </section>;
}
