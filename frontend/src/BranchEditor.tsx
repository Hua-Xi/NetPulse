import { TreeMap } from "./TreeMap";
import { useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { useDecision } from "./Dialog";

export const tools: Record<string, string> = {
  health: "五步体检",
  ping_check: "测延迟和包长",
  port_check: "测 TCP 端口",
  http_check: "查网页响应",
  dns_race: "对比 DNS 和 DoH",
  ssl_check: "查证书",
  dhcp_rogue: "找重复 DHCP",
  radar: "查环路和广播风暴",
  arp_guard: "核对网关 MAC",
  scan: "扫内网网段",
  discover: "组播找设备",
  ghost_sample: "多点短时丢包",
  mtr: "逐跳查路由",
  snmp: "查交换机端口",
  snmp_ddm: "查光模块收光",
  mactrace: "定位设备接入口",
  cloud_check: "试连摄像头云平台",
  cctv_check: "读摄像头视频流",
  nvr_check: "查录像机通道",
  printer_check: "查打印服务",
  office_check: "办公网检查",
  wifi_check: "查无线信号和信道",
};
type Params = Record<string, string | number>;
type Route = { next: string; status?: string; match?: string };
type Card = {
  id: string;
  title: string;
  type: string;
  action?: string;
  params?: Params;
  routes?: Route[];
  choices?: { label: string; next: string }[];
  steps?: string[];
  instructions?: string;
  ai_handoff?: boolean;
};
type Draft = { name: string; schema: string; start: string; nodes: Card[] };
const types: Record<string, string> = {
  probe: "自动检查",
  choice: "现场观察",
  ending: "排查结论",
};
function newCard(type: string, index: number, next: string): Card {
  const base = {
    id: "s" + crypto.randomUUID().replaceAll("-", ""),
    type,
    title: types[type] + " " + index,
  };
  if (type === "choice")
    return {
      ...base,
      choices: [
        { label: "是", next },
        { label: "否", next },
      ],
    };
  if (type === "ending") return { ...base, steps: ["核对这次检查的结果。"] };
  return { ...base, action: "health", routes: [{ next }] };
}
const fields: Record<string, [string, string][]> = {
  ping_check: [
    ["target", "目标 IP 或域名"],
    ["size", "包长（字节）"],
  ],
  port_check: [
    ["target", "目标 IP 或域名"],
    ["port", "TCP 端口"],
  ],
  http_check: [
    ["url", "网页 URL"],
    ["expectStatus", "期望状态码"],
    ["match", "期望正文（可留空）"],
  ],
  dns_race: [
    ["target", "查询域名"],
    ["dns", "自选 DNS IP 或 DoH 地址"],
  ],
  ssl_check: [["target", "证书域名"]],
  scan: [["target", "内网 IP 或网段"]],
  ghost_sample: [["target", "采样地址（最多四个，逗号分隔）"]],
  mtr: [["target", "目标 IP 或域名"]],
  snmp: [["target", "交换机 IP"]],
  snmp_ddm: [["target", "交换机 IP"]],
  mactrace: [["target", "设备 MAC 或 IP"]],
  cctv_check: [
    ["url", "不带密码的 RTSP 地址"],
    ["target", "摄像头 IP"],
  ],
  nvr_check: [["target", "录像机 IP"]],
  office_check: [["target", "共享主机"]],
  printer_check: [["target", "打印机 IP（可留空）"]],
};
export function BranchEditor({
  source,
  target,
  index,
  builtin,
  onSaved,
  onClose,
}: {
  source?: { name: string };
  target: string;
  index: number;
  builtin: boolean;
  onSaved: (name: string) => void;
  onClose: () => void;
}) {
  const ask = useDecision();
  const [draft, set] = useState<Draft>(() => {
    if (source) {
      const d = JSON.parse(JSON.stringify(source));
      if (builtin) d.name += "（副本）";
      return d;
    }
    const end = newCard("ending", 2, ""),
      start = newCard("probe", 1, end.id);
    return {
      schema: "netpulse.playbook/2",
      name: "我的现场检查",
      start: start.id,
      nodes: [start, end],
    };
  });
  const [results, setResults] = useState<
    Record<string, { status: string; text: string }>
  >({});
  const [message, say] = useState(""),
    [busy, lock] = useState(false),
    [kind, choose] = useState("probe");
  const [after, setAfter] = useState(draft.start);
  function change(id: string, patch: Partial<Card>) {
    set((d) => ({
      ...d,
      nodes: d.nodes.map((n) => (n.id === id ? { ...n, ...patch } : n)),
    }));
    setResults((r) => {
      const next = { ...r };
      delete next[id];
      return next;
    });
  }
  function insert(selectedKind = kind) {
    const parent =
      draft.nodes.find((n) => n.id === after) ||
      draft.nodes.find((n) => n.type === "probe");
    const next =
      parent?.routes?.at(-1)?.next || parent?.choices?.[0]?.next || "";
    const cardType = selectedKind === "ai" ? "ending" : selectedKind;
    const added = newCard(cardType, draft.nodes.length + 1, next);
    if (selectedKind === "ai") {
      added.ai_handoff = true;
      added.title = "带实测记录去 AI 会诊";
    }
    const nodes = draft.nodes.map((n) => {
      if (n !== parent) return n;
      if (n.type === "probe" && n.routes?.length) {
        // A new ending becomes a conditional outcome, leaving the old fallback reachable.
        const routes = n.routes.slice();
        if (cardType === "ending" && routes.length < 8)
          routes.splice(routes.length - 1, 0, {
            status: "red",
            next: added.id,
          });
        else if (cardType !== "ending")
          routes[routes.length - 1] = { next: added.id };
        return { ...n, routes };
      }
      if (n.type === "choice" && n.choices?.length) {
        const choices = n.choices.slice();
        if (cardType === "ending" && choices.length < 6)
          choices.push({ label: "其他情况", next: added.id });
        else if (cardType !== "ending")
          choices[0] = { ...choices[0], next: added.id };
        return { ...n, choices };
      }
      return n;
    });
    nodes.splice(nodes.findIndex((n) => n.id === parent?.id) + 1, 0, added);
    set({ ...draft, nodes });
    if (cardType !== "ending") setAfter(added.id);
  }
  const move = (i: number, offset: number) =>
    set((d) => {
      const nodes = [...d.nodes];
      [nodes[i], nodes[i + offset]] = [nodes[i + offset], nodes[i]];
      return { ...d, nodes };
    });
  function destination(
    exclude: string,
    value: string,
    update: (id: string) => void,
  ) {
    return (
      <select
        aria-label="跳到哪一步"
        value={value}
        onChange={(e) => update(e.target.value)}
      >
        <option value="">选下一步</option>
        {draft.nodes
          .filter((n) => n.id !== exclude)
          .map((n) => (
            <option key={n.id} value={n.id}>
              {n.title} · {types[n.type]}
            </option>
          ))}
      </select>
    );
  }
  async function run(n: Card) {
    if (
      n.action === "scan" &&
      !(await ask("扫描 " + (n.params?.target || target) + " 的在线设备？"))
    )
      return;
    lock(true);
    try {
      const r = await api.TryBranchCard(JSON.stringify(n), target, index, true);
      setResults((v) => ({
        ...v,
        [n.id]: { status: r.status, text: r.evidence },
      }));
      say(n.title + "：" + r.evidence);
    } catch (e) {
      say(String(e));
    } finally {
      lock(false);
    }
  }
  async function save() {
    lock(true);
    try {
      const name = await api.SaveBranchDraft(
        JSON.stringify({ ...draft, schema: "netpulse.playbook/2" }),
      );
      onSaved(name);
    } catch (e) {
      say(String(e));
    } finally {
      lock(false);
    }
  }
  return (
    <section className="branch-editor">
      <fieldset disabled={busy}>
        <legend>编排检查步骤</legend>
        <div className="branch-palette" aria-label="积木工具栏">
          {[
            ["probe", "◉ 自动检查"],
            ["choice", "◆ 现场观察"],
            ["ending", "✓ 维修结论"],
            ["ai", "✨ AI 会诊"],
          ].map(([kind, label]) => (
            <button
              key={kind}
              data-kind={kind}
              disabled={draft.nodes.length >= 48}
              onClick={() => insert(kind)}
            >
              {label}
            </button>
          ))}
        </div>
        <label>
          剧本名称
          <input
            value={draft.name}
            maxLength={64}
            onChange={(e) => set({ ...draft, name: e.target.value })}
          />
        </label>
        <label>
          从哪一步开始
          <select
            value={draft.start}
            onChange={(e) => set({ ...draft, start: e.target.value })}
          >
            {draft.nodes
              .filter((n) => n.type === "probe")
              .map((n) => (
                <option key={n.id} value={n.id}>
                  {n.title} · 自动检查
                </option>
              ))}
          </select>
        </label>
        {draft.nodes.map((n, i) => {
          const routes = n.routes || [],
            choices = n.choices || [];
          const setRoute = (j: number, patch: Partial<Route>) =>
            change(n.id, {
              routes: routes.map((r, k) => (k === j ? { ...r, ...patch } : r)),
            });
          return (
            <article
              key={n.id}
              className="branch-card"
              data-kind={n.ai_handoff ? "ai" : n.type}
            >
              <strong>
                {n.type === "probe" ? "◉" : n.type === "choice" ? "◆" : "✓"}{" "}
                {i + 1} · {types[n.type]}
              </strong>
              <label>
                卡片标题
                <input
                  value={n.title}
                  onChange={(e) => change(n.id, { title: e.target.value })}
                />
              </label>
              <div className="tree-actions">
                <button disabled={!i} onClick={() => move(i, -1)}>
                  上移
                </button>
                <button
                  disabled={i === draft.nodes.length - 1}
                  onClick={() => move(i, 1)}
                >
                  下移
                </button>
                <button
                  disabled={draft.nodes.length <= 1}
                  onClick={() =>
                    set({
                      ...draft,
                      nodes: draft.nodes.filter((v) => v.id !== n.id),
                      start:
                        draft.start === n.id
                          ? draft.nodes.find(
                              (v) => v.type === "probe" && v.id !== n.id,
                            )?.id || ""
                          : draft.start,
                    })
                  }
                >
                  删除卡片
                </button>
              </div>
              {n.type === "probe" && (
                <>
                  <label>
                    检查工具
                    <select
                      value={n.action}
                      onChange={(e) =>
                        change(n.id, { action: e.target.value, params: {} })
                      }
                    >
                      {Object.entries(tools).map(([id, label]) => (
                        <option key={id} value={id}>
                          {label}
                        </option>
                      ))}
                    </select>
                  </label>
                  {[
                    ...(fields[n.action || ""] || []),
                    ["timeoutSec", "最长等待（秒）"],
                    ["note", "现场备注"],
                  ].map(([key, title]) => {
                    const numeric = [
                      "size",
                      "port",
                      "expectStatus",
                      "timeoutSec",
                    ].includes(key);
                    return (
                      <label key={key}>
                        {title}
                        <input
                          type={numeric ? "number" : "text"}
                          value={n.params?.[key] ?? ""}
                          onChange={(e) => {
                            const params = { ...n.params };
                            if (e.target.value)
                              params[key] = numeric
                                ? Number(e.target.value)
                                : e.target.value;
                            else delete params[key];
                            change(n.id, { params });
                          }}
                        />
                      </label>
                    );
                  })}
                  <button onClick={() => void run(n)}>只试跑这一步</button>
                  {results[n.id] && (
                    <span
                      className="card-result"
                      data-status={results[n.id].status}
                    >
                      {results[n.id].status === "green"
                        ? "● 通过"
                        : results[n.id].status === "red"
                          ? "● 异常"
                          : "● 留意"}{" "}
                      · {results[n.id].text}
                    </span>
                  )}
                  {routes.map((r, j) => (
                    <div className="branch-rule" key={j}>
                      <span className="branch-badge" data-status={r.status}>
                        {j === routes.length - 1
                          ? "以上都不符合时（默认下一步）"
                          : r.status === "red"
                            ? "异常时"
                            : r.status === "green"
                              ? "正常时"
                              : r.status === "yellow"
                                ? "需留意"
                                : "文字匹配"}
                      </span>
                      {j === routes.length - 1 ? (
                        <span>走到</span>
                      ) : (
                        <>
                          <select
                            aria-label="观测状态"
                            value={r.status || ""}
                            onChange={(e) =>
                              setRoute(j, { status: e.target.value })
                            }
                          >
                            <option value="">任意状态</option>
                            <option value="green">绿 · 正常</option>
                            <option value="yellow">黄 · 留意</option>
                            <option value="red">红 · 异常</option>
                          </select>
                          <input
                            aria-label="证据匹配表达式"
                            placeholder="结果包含关键词（可留空）"
                            value={r.match || ""}
                            onChange={(e) =>
                              setRoute(j, { match: e.target.value })
                            }
                          />
                          <button
                            onClick={() =>
                              change(n.id, {
                                routes: routes.filter((_, k) => j !== k),
                              })
                            }
                          >
                            删除规则
                          </button>
                        </>
                      )}
                      {destination(n.id, r.next, (v) =>
                        setRoute(j, { next: v }),
                      )}
                    </div>
                  ))}
                  <button
                    disabled={routes.length >= 8}
                    onClick={() =>
                      change(n.id, {
                        routes: [
                          ...routes.slice(0, -1),
                          { status: "red", next: "" },
                          routes[routes.length - 1],
                        ],
                      })
                    }
                  >
                    添加分支规则
                  </button>
                </>
              )}
              {n.type === "choice" && (
                <>
                  <label>
                    现场怎么做
                    <textarea
                      value={n.instructions || ""}
                      onChange={(e) =>
                        change(n.id, { instructions: e.target.value })
                      }
                    />
                  </label>
                  {choices.map((c, j) => (
                    <div className="branch-rule" key={j}>
                      <input
                        aria-label="选项文字"
                        value={c.label}
                        onChange={(e) =>
                          change(n.id, {
                            choices: choices.map((v, k) =>
                              k === j ? { ...v, label: e.target.value } : v,
                            ),
                          })
                        }
                      />
                      {destination(n.id, c.next, (id) =>
                        change(n.id, {
                          choices: choices.map((v, k) =>
                            k === j ? { ...v, next: id } : v,
                          ),
                        }),
                      )}
                      <button
                        disabled={choices.length <= 2}
                        onClick={() =>
                          change(n.id, {
                            choices: choices.filter((_, k) => k !== j),
                          })
                        }
                      >
                        删除选项
                      </button>
                    </div>
                  ))}
                  <button
                    disabled={choices.length >= 6}
                    onClick={() =>
                      change(n.id, {
                        choices: [...choices, { label: "其他情况", next: "" }],
                      })
                    }
                  >
                    添加现场选项
                  </button>
                </>
              )}
              {n.type === "ending" && (
                <>
                  <label>
                    维修清单（每行一步）
                    <textarea
                      value={n.steps?.join("\n") || ""}
                      onChange={(e) =>
                        change(n.id, { steps: e.target.value.split("\n") })
                      }
                    />
                  </label>
                  <label className="branch-checkbox">
                    <input
                      type="checkbox"
                      checked={!!n.ai_handoff}
                      onChange={(e) =>
                        change(n.id, { ai_handoff: e.target.checked })
                      }
                    />
                    提供 AI 会诊入口
                  </label>
                </>
              )}
            </article>
          );
        })}
        <div className="tree-actions">
          <label>
            插在哪一步后面
            <select value={after} onChange={(e) => setAfter(e.target.value)}>
              {draft.nodes
                .filter((n) => n.type !== "ending")
                .map((n) => (
                  <option key={n.id} value={n.id}>
                    {n.title} · {types[n.type]}
                  </option>
                ))}
            </select>
          </label>
          <select
            aria-label="添加的卡片类型"
            value={kind}
            onChange={(e) => choose(e.target.value)}
          >
            {Object.entries(types).map(([id, label]) => (
              <option key={id} value={id}>
                {label}
              </option>
            ))}
          </select>
          <button disabled={draft.nodes.length >= 48} onClick={() => insert()}>
            + 添加一步
          </button>
          <button className="primary" onClick={() => void save()}>
            保存剧本
          </button>
          <button onClick={onClose}>关闭编辑</button>
        </div>
      </fieldset>
      <p role="status">{message}</p>
      <details>
        <summary>预览当前路线</summary>
        <TreeMap
          tree={draft}
          current=""
          visited={[]}
          busy={false}
          onRewind={() => {}}
        />
      </details>
    </section>
  );
}
