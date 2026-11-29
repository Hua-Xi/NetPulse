import { createContext, useContext } from "react";

export const GlossaryContext = createContext<
  Record<string, { title: string; description: string }>
>({});
const aliases: [string, string][] = [
  ["超时阈值", "fallbackAfter"],
  ["回退端口", "fallbackPorts"],
  ["自动回退", "autoTcpFallback"],
  ["TCP 自动", "autoTcpFallback"],
  ["反向解析", "reverseDns"],
  ["查询名称", "dnsName"],
  ["查询类型", "dnsType"],
  ["关键词", "keyword"],
  ["UDP 负载", "udpPayload"],
  ["最小 MTU", "minMTU"],
  ["最大 MTU", "maxMTU"],
  ["起始负载", "startSize"],
  ["结束负载", "endSize"],
  ["步进", "step"],
  ["并发", "concurrency"],
  ["源 IP", "source"],
  ["禁止分片", "df"],
  ["目标端口", "port"],
  ["TCP 端口", "port"],
  ["最大跳数", "maxHops"],
  ["TTL", "ttl"],
  ["TOS", "tos"],
  ["负载", "size"],
  ["次数", "count"],
  ["轮数", "count"],
  ["间隔", "intervalMs"],
  ["超时", "timeoutMs"],
];
export function Help({ text, field = "" }: { text: string; field?: string }) {
  const glossary = useContext(GlossaryContext);
  const key = glossary[field]
    ? field
    : aliases.find(([alias]) => (field || text).includes(alias))?.[1];
  const description = (key && glossary[key]?.description) || text;
  return (
    <span
      className="help"
      title={description}
      aria-label={description}
      tabIndex={0}
    >
      ?
    </span>
  );
}
