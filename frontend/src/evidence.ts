import { rememberHandoff } from "./aiHandoff";
import { routes } from "./navigation";
import { summarizeReadings } from "./aiReadings";
import { useEffect } from "react";
import type { Mode } from "./types";
// Keep the selected page's measured result available for the shared AI session after navigation.
const current = new Map<Mode, unknown>();
export const selectedDiscoveryInterface = () =>
  Number(current.get("discovery") || 0);
export function usePageEvidence(page: Mode, value: unknown) {
  useEffect(() => {
    current.set(page, value);
    if (page !== "discovery") rememberHandoff({moduleName: routes[page].title,summaryText:summarizeReadings(value)});

  }, [page, value]);
}
export async function pagePacket(
  page: Mode,
  id: string,
  round: number,
  api: { AIPacket: (page: Mode, id: string, round: number) => Promise<string> },
) {
  if (page === "discovery")
    return api.AIPacket(page, String(current.get(page) || ""), round);
  if (!current.has(page)) return api.AIPacket(page, id, round);
  const json = JSON.stringify(
    current.get(page) ?? { status: "当前页尚无结果" },
    null,
    page==="fiber"?undefined:2,
  );
  return [
    "# NetPulse 诊断包",
    "- 页面：" + page,
    "- 采集时间：" + new Date().toISOString(),
    "",
    "## 当前页实测数据",
    "```json",
    json.length > 42000
      ? JSON.stringify({
          summary: "结果过长，仅附前段",
          excerpt: json.slice(0, 40000),
        })
      : json,
    "```",
  ].join("\n");
}
