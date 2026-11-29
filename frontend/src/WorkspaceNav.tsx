import { QuickHealth } from "./QuickHealth";
import { cleanTarget } from "./targets";
import {CurrentWiFi} from "../wailsjs/go/main/App";
import { useEffect, useState } from "react";
import type { Mode, Environment, HistoryRecord } from "./types";
import { groups, routes, toolGroups, searchRoutes } from "./navigation";
import { Icon } from "./Icon";
import { Dialog } from "./Dialog";
type Nav = (page: Mode) => void;
export function CommandSearch({ go, close }: { go: Nav; close: () => void }) {
  const [q, query] = useState(""),
    [idx, pick] = useState(0);
  const hits = searchRoutes(q);
  function enter(k: Mode) {
    close();
    go(k);
  }
  return (
    <Dialog title="全局快搜" close={close}>
      <input
        autoFocus
        className="search-input"
        aria-label="搜索功能或工具"
        placeholder="输入功能、协议或工具名称…"
        value={q}
        onChange={(e) => {
          query(e.target.value);
          pick(0);
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            e.preventDefault();
            const next = Math.min(
              hits.length - 1,
              Math.max(0, idx + (e.key === "ArrowDown" ? 1 : -1)),
            );
            pick(next);
            document
              .getElementById("hit-" + next)
              ?.scrollIntoView({ block: "nearest" });
          }
          if (e.key === "Enter" && hits[idx]) {
            e.preventDefault();
            enter(hits[idx]);
          }
        }}
      />
      <div className="search-hits">
        {hits.map((k, i) => (
          <button
            id={"hit-" + i}
            className={idx === i ? "selected" : ""}
            key={k}
            onClick={() => enter(k)}
          >
            <Icon name={routes[k].icon} />
            <b>{routes[k].title}</b>
            <small>{routes[k].sub}</small>
          </button>
        ))}
        {!hits.length && <p>未找到匹配工具。</p>}
      </div>
    </Dialog>
  );
}
export function Sidebar({
  mode,
  go,
  version,
}: {
  mode: Mode;
  go: Nav;
  version: string;
}) {
  return (
    <aside className="sidebar">
      <div className="brand">
        <span className="brand-icon">
          <Icon name="pulse" size={26} />
        </span>
        <div>
          <strong>NetPulse</strong>
          <span>网脉 · 网络诊断</span>
        </div>
      </div>
      <nav aria-label="主导航">
        {groups.map((g) => (
          <button
            key={g.id}
            title={g.title}
            aria-current={routes[mode].group === g.id ? "page" : undefined}
            className={
              "nav-item " + (routes[mode].group === g.id ? "active" : "")
            }
            onClick={() => go(g.entry)}
          >
            <Icon name={g.icon} />
            <span>
              <strong>{g.title}</strong>
              <small>{g.sub}</small>
            </span>
          </button>
        ))}
      </nav>
      <div className="sidebar-bottom">
        <button className="version version-link" aria-label="设置与关于" onClick={() => go("about")}>
          NetPulse <b>v{version}</b>
        </button>
      </div>
    </aside>
  );
}
export function GroupTabs({ mode, go }: { mode: Mode; go: Nav }) {
  const group = routes[mode].group;
  if (!["probes", "assets", "maps"].includes(group)) return null;
  return (
    <>
      <nav className="group-tabs" aria-label="功能子导航">
        {(Object.keys(routes) as Mode[])
          .filter((k) => routes[k].group === group)
          .map((k) => (
            <button
              key={k}
              title={routes[k].sub}
              aria-current={k === mode ? "page" : undefined}
              onClick={() => go(k)}
            >
              {routes[k].title}
            </button>
          ))}
      </nav>
      {group === "assets" && (
        <div className="field-guide" aria-label="现场三步引导">
          {(["discovery", "scanner", "inventory"] as Mode[]).map((k, i) => (
            <button onClick={() => go(k)} key={k}>
              <b>{i + 1}</b>
              {["工程宝找设备", "扫端口核验", "存台账 / 对比变化"][i]}
            </button>
          ))}
        </div>
      )}
    </>
  );
}
export function Overview({
  title,
  detail,
  tone = "info",
}: {
  title: string;
  detail?: string;
  tone?: string;
}) {
  return (
    <div role="status" className={"overview-bar " + tone}>
      <Icon name={tone === "warn" ? "info" : "pulse"} size={16} />
      <strong>{title}</strong>
      <span>{detail}</span>
    </div>
  );
}
export function ToolHub({ go }: { go: Nav }) {
  const [q, find] = useState("");
  const matches = searchRoutes(q);
  return (
    <>
      <Overview title="现场工具就绪" detail="选择工具，或按名称、协议搜索" />
      <div className="tool-search">
        <Icon name="search" />
        <input
          value={q}
          onChange={(e) => find(e.target.value)}
          placeholder="搜索工具，例如 CIDR、进程、网卡"
          aria-label="搜索工具"
        />
      </div>
      <div className="tool-wall">
        {toolGroups.map((g) => {
          const items = g.items.filter(
            (k) => matches.includes(k) || g.title.includes(q),
          );
          return (
            items.length > 0 && (
              <section key={g.title} className="panel tool-group">
                <h2>{g.title}</h2>
                {items.map((k) => (
                  <button key={k} onClick={() => go(k)}>
                    <i>
                      <Icon name={routes[k].icon} />
                    </i>
                    <span>
                      {routes[k].title}
                      <small>{routes[k].sub}</small>
                    </span>
                    <b>›</b>
                  </button>
                ))}
              </section>
            )
          );
        })}
      </div>
      {!toolGroups.some(
        (g) => g.title.includes(q) || g.items.some((k) => matches.includes(k)),
      ) && <p>没有匹配的工具。</p>}
    </>
  );
}
export function Home({
  heal,
  env,
  go,
  masked,
  onProbe,
  history,
  load,
  active,
}: {
  heal?: import("react").ReactNode;
  env?: Environment;
  go: Nav;
  masked: boolean;
  onProbe: (s: string) => void;
  history: HistoryRecord[];
  load: (id: string) => void;
  active: number;
}) {
  const [draft, set] = useState<string>();
  const [activeLink, setActiveLink]=useState<Awaited<ReturnType<typeof CurrentWiFi>>>();
  useEffect(()=>{let live=true;CurrentWiFi().then(v=>{if(live)setActiveLink(v)}).catch(()=>{});return ()=>{live=false}},[]);
  const nic = env?.interfaces.find(i=>i.up && i.index===activeLink?.index) || env?.interfaces.find((i) => i.up && i.gateways?.length),
    gw = activeLink?.gateway || nic?.gateways?.find(g => /^\d+\./.test(g)) || nic?.gateways?.[0];
  const address = draft ?? gw ?? "127.0.0.1";
  return (
    <>
      <QuickHealth masked={masked} openHosts={()=>go("hosts")}/>
      {heal}
      <div className="home-summary">
        {[
          [masked ? "本机" : env?.hostname || "待检测", "本机主机", "monitor"],
          [nic?.name || "待检测", "活跃网卡", "network"],
          [
            nic?.linkSpeedMbps ? nic.linkSpeedMbps + " Mbps" : "—",
            "协商速率",
            "bars",
          ],
          [String(active), "后台任务", "pulse"],
        ].map(([v, k, icon]) => (
          <div className="panel" key={k}>
            <span>
              <Icon name={icon} size={16} />
              {k}
            </span>
            <strong title={v}>{v}</strong>
          </div>
        ))}
      </div>
      <div className="panel quick-probe">
        <div>
          <h2>快速测延迟</h2>
          <p>输入 IP 或域名，查看往返延迟与丢包。</p>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (address.trim()) onProbe(address.trim());
            }}
          >
            <input
              aria-label="快速探测目标"
              value={address}
              onChange={(e) => set(e.target.value)}
              onBlur={(e) => draft !== undefined && set(cleanTarget(e.target.value, "icmp"))}
              placeholder="目标 IP 或域名"
              required
            />
            <button className="button primary" type="submit">
              <Icon name="pulse" size={16} />
              开始探测
            </button>
          </form>
        </div>
        <div className="link-path" aria-label="本机接入路径">
          <i>
            <Icon name="monitor" size={28} />
            <small>本机</small>
          </i>
          <hr />
          <i>
            <Icon name="network" size={28} />
            <small>{nic?.name || "网卡待检测"}</small>
          </i>
          <hr />
          <i>
            <Icon name="radar" size={28} />
            <small>{gw || "网关待检测"}</small>
          </i>
        </div>
      </div>
      <h2 className="section-title">快捷入口</h2>
      <div className="quick-grid">
        {(
          ["blame", "playbook", "discovery", "monitor", "topology", "netcard"] as Mode[]
        ).map((k) => (
          <button key={k} onClick={() => go(k)}>
            <span className="tile-icon">
              <Icon name={routes[k].icon} />
            </span>
            <strong>{k==="blame"?"网页打不开排查（分锅诊断）":k==="playbook"?"一键排障剧本":routes[k].title}</strong>
            <span>{routes[k].sub}</span>
            <b>↗</b>
          </button>
        ))}
      </div>
      <div className="panel recent-panel">
        <header>
          <h2>最近探测</h2>
          <button onClick={() => go("history")}>查看历史 →</button>
        </header>
        {history.length ? (
          history.slice(0, 4).map((h) => (
            <button
              className="recent-row"
              key={h.id}
              onClick={() => load(h.id)}
            >
              <Icon name="history" size={15} />
              <strong>{h.target}</strong>
              <span>{h.kind.toUpperCase()}</span>
              <time>{new Date(h.startedAt).toLocaleString("zh-CN")}</time>
            </button>
          ))
        ) : (
          <p>完成探测后，可在这里回看结果。</p>
        )}
      </div>
    </>
  );
}
