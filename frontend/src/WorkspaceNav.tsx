import { HomeAPIPA } from "./HomeAPIPA";
import { QuickHealth } from "./QuickHealth";
import { cleanTarget } from "./targets";
import {DefaultNetwork} from "../wailsjs/go/main/App";
import { useEffect, useState } from "react";
import type { Mode, Environment, HistoryRecord } from "./types";
import { groups, routes, toolGroups, commandHits, type SearchDestination } from "./navigation";
import { Icon } from "./Icon";
import { Dialog } from "./Dialog";
type Nav = (page: Mode, tab?: string) => void;
export function CommandSearch({ go, close }: { go: (page:Mode,tab?:string)=>void; close: () => void }) {
  const [q, query] = useState(""),
    [idx, pick] = useState(0);
  const hits = commandHits(q);
  function enter(hit: SearchDestination) {
    close();
    go(hit.page,hit.tab);
  }
  return (
    <Dialog title="全局快搜" close={close}>
      <input
        data-initial-focus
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
            key={k.page+"-"+(k.tab||"")}
            onClick={() => enter(k)}
          >
            <Icon name={routes[k.page].icon} />
            <b>{k.title}</b>
            <small>{routes[k.page].sub}</small>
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
  const matches = commandHits(q).map(hit => hit.page);
  return (
    <>
      <Overview title="现场工具就绪" detail="选择工具，或按名称、协议搜索" />
      <div className="tool-search">
        <Icon name="search" />
        <input
          value={q}
          onChange={(e) => find(e.target.value)}
          placeholder="搜索工具，例如子网、进程、网卡"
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
                      {routes[k].menuTitle || routes[k].title}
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
const symptoms: {page: Mode; tab?: string; title: string; detail: string; icon: string}[] = [
  {page:"home",title:"上不了网 / 网页打不开",detail:"从网线到网页查五步，看看能修哪一步",icon:"network"},
  {page:"blame",title:"网很卡 / 偶发掉线",detail:"先查哪段慢，也能同时盯住四个位置",icon:"pulse"},
  {page:"printer",title:"打印机脱机 / 共享报错",detail:"看队列堵在哪，按报错找处理办法",icon:"printer"},
  {page:"office",title:"共享无权限 / 办公网玄学",detail:"查共享、网页转圈、锁屏掉线和小黄叹号",icon:"shield"},
  {page:"discovery",title:"找设备 / 摄像头没画面",detail:"查谁连着网，或打开摄像头体检和看图",icon:"radar"},
  {page:"recovery",title:"忘记密码",detail:"选择摄像头或录像机，找回管理员密码",icon:"shield"},
  {page:"branchTree",title:"分支排障树",detail:"根据每一步的结果继续排查，也能编辑流程",icon:"network"},
  {page:"playbook",title:"一键排障剧本",detail:"按步骤检查，记录每一项结果",icon:"history"},
  {page:"home",tab:"watchdiag",title:"一键整网监控诊断",detail:"查看录像机、摄像头与链路状态",icon:"monitor"},
];
export function Home({
  preferredAdapterID, openAPIPATree,
  heal,
  askAgent,
  env,
  go,
  masked,
  onProbe,
  history,
  historyBusy,
  historyError,
  load,
  active,
}: {
  preferredAdapterID?: string;
  openAPIPATree?: (index: number) => void;
  askAgent: (text:string)=>void;
  heal?: import("react").ReactNode;
  env?: Environment;
  go: Nav;
  masked: boolean;
  onProbe: (s: string) => void;
  history: HistoryRecord[];
  historyBusy: boolean;
  historyError: string;
  load: (id: string) => void;
  active: number;
}) {
  const [question, setQuestion]=useState("");
  const [healthRequest,requestHealth]=useState(0);
  const [draft, set] = useState<string>();
  const [local, setLocal] = useState<Awaited<ReturnType<typeof DefaultNetwork>>>();
  useEffect(() => {
    if (env?.preferredLink) return;
    let live = true;
    void DefaultNetwork().then(link => { if (live) setLocal(link); }).catch(() => {});
    return () => { live = false; };
  }, [env?.preferredLink]);
  const nic = env?.preferredLink || local;
  const gw = nic?.gateway && nic.gateway !== nic.source && nic.gateway !== "0.0.0.0" ? nic.gateway : "";
  const address = draft ?? gw;
  return (
    <>
      {openAPIPATree && <HomeAPIPA preferredID={preferredAdapterID} activeIndex={nic?.index} openTree={openAPIPATree}/>}
      <div className="alpha-controls"><h2 className="section-title">你遇到了什么问题？</h2>
        <button onClick={()=>go("netcard")}>工程网卡档案</button>
        <button onClick={()=>go("handover")}><Icon name="folder" size={16}/> 现场交付与整改</button></div>
      <div className="quick-grid symptom-grid">
        {symptoms.map(({page, tab, title, detail, icon}) => <button key={page + (tab || "")} onClick={() => {
          if (page === "home" && !tab) {
            document.querySelector(".quick-health")?.scrollIntoView({block:"start",behavior:matchMedia("(prefers-reduced-motion: reduce)").matches?"auto":"smooth"});
            requestHealth(n=>n+1);
          } else go(page, tab);
        }}><span className="tile-icon"><Icon name={icon}/></span><strong>{title}</strong><span>{detail}</span><b aria-hidden="true">↗</b></button>)}
      </div>
      <form className="home-ai-entry panel" onSubmit={e=>{e.preventDefault();if(question.trim())askAgent(question.trim())}}>
        <Icon name="spark" size={20}/><input aria-label="直接说你遇到的问题" placeholder="直接说你遇到的问题，交给 AI 多步自动排查…" maxLength={2000} required value={question} onChange={e=>setQuestion(e.target.value)}/>
        <button className="primary" disabled={!question.trim()}>交给 AI 查</button>
      </form>
      <QuickHealth request={healthRequest} masked={masked} openHosts={()=>go("hosts")}/>
      {heal}
      <div className="home-summary">
        {[
          [masked ? "本机" : env?.hostname || "待检测", "本机主机", "monitor"],
          [nic?.name || "待检测", "活跃网卡", "network"],
          [
            nic?.speed ? nic.speed + " Mbps" : "—",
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
          <p>{gw ? "默认测当前网关，也可输入设备 IP 或域名。" : "未检测到默认网关。直连设备时，请输入对端 IP。"}</p>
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
            <button className="button primary" type="submit" disabled={!address.trim()}>
              <Icon name="pulse" size={16} />
              开始探测
            </button>
          </form>
        </div>
        <div className="link-path" aria-label="本机接入路径">
          <i>
            <Icon name="monitor" size={28} />
            <small>{masked || !nic?.source ? "本机" : nic.source}</small>
          </i>
          <hr />
          <i>
            <Icon name="network" size={28} />
            <small>{nic?.name || "网卡待检测"}</small>
          </i>
          <hr />
          <i>
            <Icon name="radar" size={28} />
            <small>{gw ? (masked ? "已识别网关" : gw) : "未检测到网关"}</small>
          </i>
        </div>
      </div>
      <div className="panel recent-panel">
        <header>
          <h2>最近探测</h2>
          <button onClick={() => go("history")}>查看历史 →</button>
        </header>
        {historyError ? (
          <p>暂时读不到探测记录，请点「查看历史」重试。</p>
        ) : history.length ? (
          history.slice(0, 4).map((h) => (
            <button
              className="recent-row"
              disabled={historyBusy}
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
          <p>{historyBusy ? "正在读取历史…" : "完成探测后，可在这里回看结果。"}</p>
        )}
      </div>
    </>
  );
}
