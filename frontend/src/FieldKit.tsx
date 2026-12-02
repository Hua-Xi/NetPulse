import { CommunityTree } from "./CommunityTree";
import { useEffect, useMemo, useState } from "react";
import qrCode from "qrcode-generator";
import * as api from "../wailsjs/go/main/App";
import { EventsOn } from "../wailsjs/runtime/runtime";
import { useDecision } from "./Dialog";
import { presentedText } from "./sharePrivacy";
import { playbook } from "../wailsjs/go/models";
type Tool = "remote" | "morse" | "selfcheck" | "playbook" | "branchTree";
type Options = Awaited<ReturnType<typeof api.FieldOptions>>;
const actions: Record<string, string> = {
  health: "五步体检",
  discover: "直连网段找设备",
  blame: "分层诊断",
  radar: "二层雷达",
  snmp: "交换机端口体检",
};
export function QR({ url,label="手机遥控配对二维码" }: { url: string;label?: string }) {
  const drawing = useMemo(() => {
    const q = qrCode(0, "M");
    q.addData(url);
    q.make();
    const n = q.getModuleCount(),
      cells = [];
    for (let y = 0; y < n; y++)
      for (let x = 0; x < n; x++)
        if (q.isDark(y, x))
          cells.push("M" + (x + 4) + " " + (y + 4) + "h1v1h-1z");
    return { n: n + 8, d: cells.join("") };
  }, [url]);
  return (
    <svg
      aria-label={label}
      width="180"
      height="180"
      viewBox={`0 0 ${drawing.n} ${drawing.n}`}
      shapeRendering="crispEdges"
    >
      <rect width="100%" height="100%" fill="white" />
      <path fill="black" d={drawing.d} />
    </svg>
  );
}
export function DriverLinks({scanner = false}: {scanner?: boolean}) {
  const [opt, set] = useState<Options>(),
    [files, f] = useState<string[]>([]),
    [msg, m] = useState("");
  const ask = useDecision();
  useEffect(() => {
    api
      .FieldOptions()
      .then(set)
      .catch(() => {});
    api
      .LocalNpcapInstallers()
      .then((v) => f(v || []))
      .catch(() => {});
  }, []);
  if (!opt || (opt.npcap && (!scanner || opt.nmap))) return null;
  return (
    <aside className="driver-links">
      {!opt.npcap && (
        <>
          <span>未装 Npcap · 抓包和二层雷达需要驱动</span>
          <button onClick={() => api.OpenDriverSite("npcap")}>
            前往 Npcap 官网下载
          </button>
          {files.map((n) => (
            <button
              key={n}
              onClick={async () => {
                if (await ask("运行程序旁 tools 目录里的 " + n + "？")) {
                  try {
                    await api.LaunchNpcap(n);
                  } catch (e) {
                    m(String(e));
                  }
                }
              }}
            >
              运行本地安装程序 · {n}
            </button>
          ))}
        </>
      )}
      {scanner && !opt.nmap && (
        <button onClick={() => api.OpenDriverSite("nmap")}>
          前往 Nmap 官网下载
        </button>
      )}
      {msg}
    </aside>
  );
}
export function FieldKit({ mode, masked, openSelfcheck, openHandover, openTreeLink, initialTree = "", initialIndex }: { mode: Tool; masked: boolean; initialTree?:string; initialIndex?:number; openTreeLink?:(name:string)=>void; openSelfcheck?:()=>void; openHandover?:()=>void }) {
  const [options, opts] = useState<Options>(),
    [idx, ix] = useState(0),
    [source, src] = useState(""),
    [target, tgt] = useState(""),
    [secs, sec] = useState(15),
    [msg, m] = useState(""),
    [busy, b] = useState(false);
  const [phone, ph] = useState<Awaited<ReturnType<typeof api.RemoteState>>>(),
    [report, rp] = useState<Awaited<ReturnType<typeof api.ImportSelfcheck>>>(),
    [books, bs] = useState<playbook.Book[]>([]),
    [book, bk] = useState(""),
    [name, nm] = useState(""),
    [steps, st] = useState<string[]>([]),
    [rows, rs] = useState<playbook.Row[]>([]),
    [brief, br] = useState("");
  const [recording, record] = useState(false);
  const adapters = options?.adapters || [];
  const prefixes = (i: number, o = adapters) =>
    (o.find((a) => a.index === i)?.prefixes || [])
      .map((p) => p.split("/")[0])
      .filter((p) => p.includes("."));
  useEffect(() => {
    let live = true;
    api
      .FieldOptions()
      .then((o) => {
        if (!live || !o) return;
        opts(o);
        const available = o.adapters?.filter(a => a.prefixes?.some(p => p.includes("."))) || [];
        const a = initialIndex ? available.find(a => a.index === initialIndex) : available[0];
        if (a) {
          ix(a.index);
          src(prefixes(a.index, o.adapters)[0] || "");
        } else if (initialIndex) {
          ix(0);
          src("");
          m("刚才所选网卡已不可用，请重新选择当前现场网卡。");
        }
      })
      .catch((e) => m(String(e)));
    if (!initialIndex) api
      .CurrentWiFi()
      .then((l) => {
        if (live && l?.gateway) tgt(l.gateway);
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [initialIndex]);
  useEffect(() => {
    if (mode === "morse")
      return () => {
        void api.StopFieldAudit("morse").catch(() => {});
      };
    if (mode === "playbook") {
      api
        .RecipeRecording()
        .then((v) => {
          if (v) {
            record(v.active);
            if (v.steps?.length) st(v.steps);
          }
        })
        .catch((e) => m(String(e)));
      api
        .ListPlaybooks()
        .then((v) => {
          bs(v || []);
          bk(v?.[0]?.name || "");
        })
        .catch((e) => m(String(e)));
      return EventsOn("playbook:step", (row: playbook.Row) =>
        rs((v) => [...v, row]),
      );
    }
    if (mode === "remote") {
      const refresh = () =>
        api
          .RemoteState()
          .then(ph)
          .catch((e) => m(String(e)));
      refresh();
      const id = setInterval(refresh, 1500);
      return () => clearInterval(id);
    }
  }, [mode]);
  const run = async (f: () => Promise<void>) => {
    b(true);
    m("");
    try {
      await f();
    } catch (e) {
      m(String(e));
    } finally {
      b(false);
    }
  };
  const copy = (s: string) =>
    navigator.clipboard
      .writeText(presentedText(s))
      .then(() => m("已复制群聊简报"))
      .catch((e) => m(String(e)));
  const selected = books.find((v) => v.name === book);
  return (
    <section className="panel rel field-kit">
      {mode !== "selfcheck" && (
        <fieldset disabled={busy || !!phone?.url}>
          <label>
            现场网卡
            <select
              aria-label="现场网卡"
              value={idx}
              onChange={(e) => {
                const i = +e.target.value;
                ix(i);
                if (initialIndex) m("");
                src(prefixes(i)[0] || "");
              }}
            >
              {initialIndex && !idx ? <option value={0}>请选择现场网卡</option> : null}
              {adapters.map((a) => (
                <option key={a.index} value={a.index}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          {mode === "remote" && (
            <label>
              监听地址
              <select value={source} onChange={(e) => src(e.target.value)}>
                {prefixes(idx).map((p) => (
                  <option key={p}>{p}</option>
                ))}
              </select>
            </label>
          )}
          <label>
            设备 IP
            <input
              value={target}
              onChange={(e) => tgt(e.target.value)}
              placeholder="输入要检查的设备地址"
            />
          </label>
        </fieldset>
      )}
      {mode === "remote" && (
        <>
          <p>
            电脑和手机连同一个局域网。用手机扫码，再输入电脑上的六位配对码。手机的「画面预览」可看上方设备 IP 在电脑看图墙上的最新抓拍。
          </p>
          <button onClick={openSelfcheck}>远端自检报告</button>
          {phone?.url ? (
            <>
              <button
                onClick={() =>
                  run(async () => {
                    await api.StopRemote();
                    ph(await api.RemoteState());
                  })
                }
              >
                关闭手机遥控
              </button>
              {masked ? (
                <p>外发打码已开启，二维码、地址和配对码已隐藏。</p>
              ) : (
                <div className="pairing">
                  <QR url={phone.url} />
                  <div>
                    <strong>{phone.paired ? "手机已配对" : phone.pin}</strong>
                    <p>{phone.url}</p>
                    <small>配对码五分钟内有效，只能使用一次。</small>
                  </div>
                </div>
              )}
            </>
          ) : (
            <button
              disabled={busy || !source || !target}
              className="primary"
              onClick={() =>
                run(async () => ph(await api.StartRemote(source, target, idx)))
              }
            >
              开启手机遥控
            </button>
          )}
        </>
      )}
      {mode === "morse" && (
        <>
          <p>
            在机柜前找「长亮、停、短亮、停」的端口灯。链路需通畅，端口繁忙时可能看不清。
          </p>
          <label>
            持续秒数
            <input
              type="number"
              min={1}
              max={60}
              value={secs}
              onChange={(e) => sec(+e.target.value)}
            />
          </label>
          <button
            className="primary"
            disabled={busy || !target || !idx}
            onClick={() =>
              run(async () => {
                const r = await api.RunMorse(idx, target, secs);
                m(
                  "寻线结束，发出 " +
                    r.sent +
                    " 包，收到 " +
                    r.replies +
                    " 个回复。",
                );
              })
            }
          >
            开始闪灯寻线
          </button>
          <button disabled={!busy} onClick={() => api.StopFieldAudit("morse")}>
            停止寻线
          </button>
          {busy && <p role="status">正在按节拍发送小包…</p>}
        </>
      )}
      {mode === "selfcheck" && (
        <>
          <p>
            发给同事时附一句：“右键使用 PowerShell 运行，如弹出策略确认请输入 Y。”运行后请对方把同目录生成的 JSON 发回来。
          </p>
          <button
            className="primary"
            onClick={() =>
              run(async () => {
                const p = await api.SaveSelfcheck();
                if (p) m("已保存 " + p);
              })
            }
          >
            导出 10 秒自检脚本
          </button>
          <button
            onClick={() =>
              run(async () => {
                const v = await api.ImportSelfcheck();
                if (v) rp(v);
              })
            }
          >
            导入远端自检 JSON
          </button>
          {report && (
            <>
              <h3>远端自检 · {report.checkedAt}</h3>
              <p>
                活动网卡 {report.adapters < 0 ? "未知" : report.adapters} ·
                Wi-Fi{" "}
                {report.wifiSignal < 0 ? "未测到" : report.wifiSignal + "%"} ·
                系统代理{" "}
                {
                  (
                    { on: "已开启", off: "关闭", unknown: "未知" } as Record<
                      string,
                      string
                    >
                  )[report.proxy]
                }{" "}
                · 路由 {report.routes < 0 ? "未知" : report.routes} 条，默认路由{" "}
                {report.defaultRoutes < 0 ? "未知" : report.defaultRoutes} 条
              </p>
              {(["gateway", "dns", "internet"] as const).map((k, i) => (
                <p key={k}>
                  {["默认网关", "DNS 服务器", "公网"][i]} ·{" "}
                  {report[k].state === "ok"
                    ? report[k].ms + " ms"
                    : report[k].state === "fail"
                      ? "无响应"
                      : "未测到"}
                </p>
              ))}
              <button
                onClick={() =>
                  copy(
                    "远端自检 · " +
                      report.checkedAt +
                      "\n" +
                      (["gateway", "dns", "internet"] as const)
                        .map(
                          (k, i) =>
                            ["网关", "DNS", "公网"][i] +
                            " · " +
                            (report[k].state === "ok"
                              ? report[k].ms + " ms"
                              : report[k].state === "fail"
                                ? "无响应"
                                : "未测到"),
                        )
                        .join("\n"),
                  )
                }
              >
                复制微信群聊简报
              </button>
            </>
          )}
        </>
      )}
      {mode === "branchTree" && <CommunityTree target={target} index={idx} initialTree={initialTree} awaitingAdapter={!!initialIndex && !idx} openLink={openTreeLink} />}
      {mode === "playbook" && (
        <section className="linear-playbooks" aria-label="按固定顺序检查">
          <label>
            选择现场剧本
            <select
              disabled={busy}
              value={book}
              onChange={(e) => bk(e.target.value)}
            >
              {books.map((v) => (
                <option key={v.name}>{v.name}</option>
              ))}
            </select>
          </label>
          <p>{selected?.steps.map((v) => actions[v]).join(" → ")}</p>
          <button
            className="primary"
            disabled={busy || !selected}
            onClick={() =>
              run(async () => {
                if (!selected) return;
                rs([]);
                br("");
                const v = await api.RunPlaybook(selected, target, idx);
                rs(v.rows);
                br(v.brief);
              })
            }
          >
            {busy ? "正在检查…" : "一键执行剧本"}
          </button>
          <button
            disabled={!busy}
            onClick={() => api.StopFieldAudit("playbook")}
          >
            停止
          </button>
          <ol>
            {rows.map((r, i) => (
              <li key={i}>
                {
                  (
                    { green: "🟢", yellow: "🟡", red: "🔴" } as Record<
                      string,
                      string
                    >
                  )[r.status]
                }{" "}
                {r.step} · {r.detail}
              </li>
            ))}
          </ol>
          {brief && <button onClick={() => copy(brief)}>复制验收简报</button>}
          <details>
            <summary>录制或编排自己的剧本</summary>
            <button
              disabled={busy}
              onClick={() =>
                run(async () => {
                  const next = await api.RecordRecipe(!recording);
                  record(next.active);
                  st(next.steps || []);
                  m(
                    next.active
                      ? "录制已开启。现在去其他页面运行检查，完成后回这里保存。"
                      : "录制已结束，可以调整步骤并保存。",
                  );
                })
              }
            >
              {recording ? "结束现场录制" : "开始现场录制"}
            </button>
            <small>只记检查步骤。回放前重新选择设备和网卡。</small>
            <label>
              剧本名
              <input
                maxLength={48}
                value={name}
                onChange={(e) => nm(e.target.value)}
              />
            </label>
            <p>按现场检查顺序添加步骤</p>
            {Object.entries(actions).map(([k, v]) => (
              <button
                disabled={steps.length >= 12}
                key={k}
                onClick={() => st([...steps, k])}
              >
                ＋ {v}
              </button>
            ))}
            <ol>
              {steps.map((s, i) => (
                <li key={i}>
                  {actions[s]}{" "}
                  <button onClick={() => st(steps.filter((_, n) => n !== i))}>
                    移除
                  </button>
                </li>
              ))}
            </ol>
            <button
              disabled={busy || !name.trim() || !steps.length}
              onClick={() =>
                run(async () => {
                  await api.SavePlaybook(
                    new playbook.Book({ name: name.trim(), steps }),
                  );
                  bs(await api.ListPlaybooks());
                  bk(name.trim());
                  m("已保存到当前现场");
                })
              }
            >
              保存剧本
            </button>
          </details>
          <button onClick={openHandover}>整理现场交付包</button>
        </section>
      )}
      {msg && <p role="status">{msg}</p>}
    </section>
  );
}
