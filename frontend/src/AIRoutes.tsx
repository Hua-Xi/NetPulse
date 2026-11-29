import { routes } from "./navigation";
import type { Mode } from "./types";
import { Icon } from "./Icon";
const aliases: Partial<Record<Mode, string[]>> = {
  discovery: ["二层发现", "工程宝找设备"],
  mtu: ["Path MTU"],
  mtr: ["MTR", "逐跳追踪"],
  monitor: ["多目标监控", "盯盘"],
  scanner: ["Nmap 扫描中心"],
  netcard: ["网卡管家"],
};
export function AIRoutes({
  text,
  jump,
}: {
  text: string;
  jump: (page: Mode) => void;
}) {
  const hits = (Object.keys(routes) as Mode[])
    .filter(
      (k) =>
        k !== "ai" &&
        [routes[k].title, ...(aliases[k] || [])].some((t) => text.includes(t)),
    )
    .slice(0, 5);
  return hits.length ? (
    <div className="ai-route-cards">
      {hits.map((k) => (
        <button key={k} onClick={() => jump(k)}>
          <Icon name={routes[k].icon} size={16} />
          前往「{routes[k].title}」 ↗
        </button>
      ))}
    </div>
  ) : null;
}
