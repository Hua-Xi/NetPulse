import { useEffect, useState } from "react";
import { BrowserOpenURL } from "../wailsjs/runtime/runtime";
import * as app from "../wailsjs/go/main/App";
import { mystery, printer } from "../wailsjs/go/models";
import { useDecision } from "./Dialog";
import { usePageEvidence } from "./evidence";
import { presentedText } from "./sharePrivacy";
import { SymptomVerdict, officeText, officeTone, toneLabels, virtualQueue, type Verdict } from "./SymptomVerdict";
import { FieldBox, TaskButtons, useFieldTask } from "./field080";
import "./office-release.css";

type Audit = Awaited<ReturnType<typeof app.PrinterAudit>>;
type Case = Awaited<ReturnType<typeof app.PrinterGuide>>[number];
const errorCodes: [string, string][] = [
  ["0x0000011b", "共享主机更新后连不上，先对照两端版本和报错步骤"],
  ["0x00000709", "打印机名称无效，核对共享名和默认队列"],
  ["0x00000bc4", "没找到打印机，先确认共享主机已开机"],
  ["0x0000052e", "登录失败，核对共享主机认可的账号"],
  ["0x000006ba", "打印服务的远程调用没连上"],
  ["0x0000007c", "请求的信息级别无效，核对两端构建与驱动"],
  ["0x0000007a", "缓冲区不足，记录具体失败步骤及驱动版本"],
  ["0x000003e3", "任务已中止，核对取消作业或重启服务的时间"],
  ["0x00000006", "句柄无效，重新打开队列核对，不等于共享账号冲突"],
];
function Cases({ rows }: { rows: Case[] }) {
  return (
    <div className="print-cases">
      {rows.map((c) => (
        <details key={c.id}>
          <summary>
            {c.title} {(c.codes || []).join(" · ")}
          </summary>
          <p>{c.check}</p>
          <p>{c.action}</p>
          {(c.sources?.length ? c.sources : [c.source])
            .filter((url) => /^https:\/\//.test(url))
            .map((url, i) => (
              <p key={url}>
                <a
                  href={url}
                  onClick={(e) => {
                    if (
                      (
                        window as Window & {
                          runtime?: { BrowserOpenURL?: (url: string) => void };
                        }
                      ).runtime?.BrowserOpenURL
                    ) {
                      e.preventDefault();
                      BrowserOpenURL(url);
                    }
                  }}
                  target="_blank"
                  rel="noreferrer"
                >
                  官方资料 {i + 1}
                </a>
              </p>
            ))}
        </details>
      ))}
    </div>
  );
}
function Receipt({ value }: { value: string }) {
  const [note, say] = useState("");
  return (
    <section>
      <h3>现场回执</h3>
      <p className="receipt-text">{value}</p>
      <button
        type="button"
        onClick={() => {
          void navigator.clipboard
            .writeText(presentedText(value))
            .then(() => say("已复制"))
            .catch(() => say("复制失败，请选中上面的回执复制"));
        }}
      >
        复制微信群聊简报
      </button>{" "}
      <span role="status">{note}</span>
    </section>
  );
}
const pageChecks = [
  ["devicePage", "打印机面板自检页"],
  ["hostPage", "共享主机测试页"],
  ["clientPage", "客户端测试页"],
] as const;
export function PrinterPage({masked=false}:{masked?:boolean}={}) {
  const [role, roleTo] = useState("client"),
    [target, setTarget] = useState(""),
    [queue, select] = useState(""),
    [code, setCode] = useState(""),
    [peerOS, setOS] = useState(""),
    [peerBits, setBits] = useState(""),
    [stage, setStage] = useState("");
  const [pages, setPages] = useState({
    devicePage: "未测",
    hostPage: "未测",
    clientPage: "未测",
  });
  const job = useFieldTask<Audit>("printer"),
    r = job.result,
    ask = useDecision();
  const [q, search] = useState(""),
    [cases, list] = useState<Case[]>([]),
    [guideError, guideFail] = useState("");
  const [fixed, setFixed] = useState(""),
    [status, say] = useState(""),
    [lastCode,saveCode]=useState(""),
    [repairing, lock] = useState(false);
  usePageEvidence(
    "printer",
    r
      ? {
          receipt: r.receipt,
          findings: r.findings,
          ports: r.ports,
          events: r.events,
        }
      : undefined,
  );
  useEffect(() => {
    let active = true;
    const timer = setTimeout(() => {
      void app
        .PrinterGuide(q)
        .then((v) => {
          if (active) {
            list(v || []);
            guideFail("");
          }
        })
        .catch((e) => {
          if (active) {
            list([]);
            guideFail(String(e));
          }
        });
    }, 100);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [q]);
  const read = () =>
    job.run(async () => {
      const result=await app.PrinterAudit(
        new printer.Request({
          role,
          target: role === "direct" ? target.trim() : "",
          queue,
          code: code.trim(),
          peerOS,
          peerBits,
          stage,
          ...pages,
        }),
      );saveCode(code.trim());return result;
    });
  async function repair(action: string, name: string, description: string) {
    if (repairing || job.busy) return;
    const address = action === "rebind_wsd" ? fixed.trim() : "";
    if (
      !(await ask(
        name + " · " + description + (address ? " · 新地址 " + address : ""),
      ))
    )
      return;
    lock(true);
    say("");
    try {
      await app.PrinterRepair(
        new printer.RepairRequest({
          action,
          queue: name,
          ip: address,
          confirmed: true,
        }),
      );
      say("操作已完成，已重新读取本机队列。请再打印一张测试页。");
      await read();
    } catch (e) {
      say(String(e));
    } finally {
      lock(false);
    }
  }
  const stopped=!!r && /stopped|已停止/i.test(r.spooler);
  const waiting=(r?.queues||[]).reduce((n,q)=>n+Math.max(0,q.jobs),0);
  const virtualOnly=!!r?.queues?.length && r.queues.every(virtualQueue);
  const running=/^running$|运行中/i.test(r?.spooler||"");
  const queueKnown=!!r?.queues?.length && r.queues.every(q=>q.jobs>=0);
  const directDown=!!r?.ports?.length && r.ports.every(p=>!p.open);
  const pageFailed=r?.findings?.some(f=>f.includes("自检页失败")||f.includes("主机测试失败"));
  const v:Verdict={
    tone:!r?"idle":stopped||pageFailed?"fail":waiting||virtualOnly||!running||!queueKnown||directDown||lastCode?"warn":"ok",
    title:!r?"先看打印任务卡在哪一步":stopped?"本机打印服务已停止":pageFailed?"测试页没有打出来":directDown?"这台电脑连不上被测打印端口":virtualOnly?"未检测到实体打印机，当前列表仅为系统自带虚拟打印":waiting?"打印队列里还有 "+waiting+" 份任务":!queueKnown?"暂时读不到完整的打印队列":running?"打印服务运行中，未发现卡单":"还不能确定打印服务状态",
    reason:!r?"选好打印机接法后，读取这台电脑的服务和队列。":virtualOnly?"先核对实体机接法；有报错码也可以直接查手册。":waiting?"先看看最早的任务等了多久，再决定是否清队列。":"本机队列只能说明电脑端情况，还要看设备能否打出测试页。",
    checks:!r?"服务、队列均未测":("打印服务"+(stopped?"红":running?"绿":"未读到")+" · "+(queueKnown?"排队 "+waiting+" 份":"队列未读全")+(directDown?" · 网口未通":"")),
    action:!r?"读取打印现场":waiting?"查看积压队列":"查对应的打印现象"
  };
  const renderQueue=(v:Audit["queues"][number])=>(
<section key={v.name} className="office-queue">
                <h4>
                  {masked && v.portType==="共享"?"共享打印机":v.name}
                  {v.isDefault ? " · 默认队列" : ""}
                </h4>
                <p>
                  {[v.driver,v.driverType && !v.driver?.toLowerCase().includes(v.driverType.toLowerCase())?v.driverType:'',v.driverVersion].filter(Boolean).join(' ').replace(/\b(v[34])\s+\1\b/gi,'$1')} ·{" "}
                  <strong className={v.portType === "WSD" ? "office-warn" : ""}>
                    {v.portType} {masked && v.portType==="共享"?"共享主机":presentedText(v.port)}
                  </strong>{" "}
                  {masked && v.ip && !/[.:]/.test(v.ip)?"打印主机":presentedText(v.ip||"")} {v.number || ""} · 积压 {v.jobs >= 0 ? v.jobs : "未知"}{" "}
                  份 · 最老等待{" "}
                  {v.oldestSeconds >= 0 ? v.oldestSeconds : "未知"} 秒
                  {v.snmp != null &&
                    " · 端口状态检查" + (v.snmp ? "已开" : "已关")}
                </p>
                <div className="office-actions">
                  {v.jobs > 0 && (
                    <button
                      disabled={repairing}
                      onClick={() =>
                        void repair(
                          "clear_queue",
                          v.name,
                          "取消这个队列的待打印任务，无法撤销。重启打印服务会短暂影响本机所有队列。",
                        )
                      }
                    >
                      清空这条队列并重启服务
                    </button>
                  )}
                  {role==="direct" && v.portType === "WSD" && (
                    <button
                      disabled={repairing || !fixed.trim()}
                      onClick={() =>
                        void repair(
                          "rebind_wsd",
                          v.name,
                          "改用固定 IP 的 TCP 9100 端口。请核实打印机地址和协议。",
                        )
                      }
                    >
                      改绑固定打印地址
                    </button>
                  )}
                  {v.snmp === true && (
                    <button
                      disabled={repairing}
                      onClick={() =>
                        void repair(
                          "disable_snmp",
                          v.name,
                          "关闭这个端口的 SNMP 状态检测；请先确认面板正常且打印端口能连。",
                        )
                      }
                    >
                      关闭此端口的脱机误报检测
                    </button>
                  )}
                </div>
              </section>
  );
  const reveal=(id:string)=>{const el=document.getElementById(id) as HTMLDetailsElement|null;if(el){el.open=true;el.scrollIntoView({block:"start"})}};
  return (
    <>
      <SymptomVerdict page="打印机与共享急救" os={r?.os} code={lastCode||r?.events?.find(e=>e.code)?.code||""} v={v} disabled={job.busy} act={()=>{if(!r)void read();else reveal(waiting?"printer-details":"print-guide")}}/>
      <details id="print-guide" className="panel rel office-release">
        <summary><strong>25 条常见现象速查</strong></summary>
        <details>
          <summary>9 个常见错误码</summary>
          <ul>
            {errorCodes.map(([hex, meaning]) => (
              <li key={hex}>
                <button type="button" onClick={() => search(hex)}>
                  {hex}
                </button>{" "}
                {meaning}
              </li>
            ))}
          </ul>
        </details>
        <label>
          按现象或错误码搜索
          <input
            value={q}
            onChange={(e) => search(e.target.value)}
            placeholder="例如 财务、脱机、0x00000709"
          />
        </label>
        <small>{cases.length} 条</small>
        {guideError && <p role="alert">{guideError}</p>}
        <Cases rows={cases} />
      </details>
      <section className="panel rel office-release">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            say("");
            void read();
          }}
        >
          <fieldset disabled={job.busy || repairing}>
            <legend>这台电脑怎么连打印机？</legend>
            <div className="office-inputs">
              <label>
                接法
                <select
                  value={role}
                  onChange={(e) => {
                    roleTo(e.target.value);
                    select("");
                  }}
                >
                  <option value="client">客户端 · 用别人共享的打印机</option>
                  <option value="host">共享主机 · 打印机接在这台电脑</option>
                  <option value="direct">网口直连 · 电脑按地址打印</option>
                </select>
              </label>
              {role === "direct" && (
                <label>
                  打印机当前 IP
                  <input
                    value={target}
                    onChange={(e) => setTarget(e.target.value)}
                    placeholder="看打印机面板上的地址"
                  />
                </label>
              )}
              <label>
                队列名称（可选）
                <input
                  value={queue}
                  onChange={(e) => select(e.target.value)}
                  list="local-queues"
                  placeholder="留空检查本机队列"
                />
              </label>
              <datalist id="local-queues">
                {r?.queues?.map((v) => (
                  <option key={v.name} value={v.name} />
                ))}
              </datalist>
              <label>
                完整错误码（可选）
                <input
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  placeholder="例如 0x0000011b"
                />
              </label>
            </div>
            <details>
              <summary>补录另一台电脑和三张测试页（含 Windows 7）</summary>
              <div className="office-inputs">
                <label>
                  对端系统
                  <select
                    value={peerOS}
                    onChange={(e) => setOS(e.target.value)}
                  >
                    {[
                      "",
                      "Windows 7",
                      "Windows 10",
                      "Windows 11",
                      "Windows Server",
                    ].map((v) => (
                      <option key={v} value={v}>
                        {v || "未记录"}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  对端位数
                  <select
                    value={peerBits}
                    onChange={(e) => setBits(e.target.value)}
                  >
                    {["", "32 位", "64 位"].map((v) => (
                      <option key={v} value={v}>
                        {v || "未记录"}
                      </option>
                    ))}
                  </select>
                </label>
                {pageChecks.map(([key, title]) => (
                  <label key={key}>
                    {title}
                    <select
                      value={pages[key]}
                      onChange={(e) =>
                        setPages({ ...pages, [key]: e.target.value })
                      }
                    >
                      {["未测", "通过", "失败"].map((v) => (
                        <option key={v}>{v}</option>
                      ))}
                    </select>
                  </label>
                ))}
                <label>
                  故障出在哪一步
                  <select
                    value={stage}
                    onChange={(e) => setStage(e.target.value)}
                  >
                    {[
                      "",
                      "查找共享打印机",
                      "安装驱动",
                      "连接共享队列",
                      "提交打印",
                      "出纸",
                    ].map((v) => (
                      <option key={v} value={v}>
                        {v || "暂不清楚"}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
            </details>
            <p>只看设备、队列数量和等待时间。网口直连才测试打印端口。</p>
          </fieldset>
          <TaskButtons title="按当前接法重新检查" {...job} job="printer" />
        </form>

        {r && (
          <>
            <details id="printer-details"><summary>展开专业详情（给网管看）</summary>
            <h3>这台电脑</h3>
            <p>
              {r.os} · {r.bits} · 打印服务 {running?"运行中":stopped?"已停止":r.spooler || "未读到"} · 让 Windows
              管理默认打印机
              {r.managedDefault == null
                ? "（未读到）"
                : r.managedDefault
                  ? "（开）"
                  : "（关）"}
            </p>
            {(r.findings || []).map((s, i) => (
              <p key={i}>{s}</p>
            ))}
            {role==="direct" && r.queues?.some(q=>q.portType==="WSD") && <details><summary>把网口打印机改绑到固定地址</summary>
            <label>
              改绑时用的固定 IP
              <input
                value={fixed}
                onChange={(e) => setFixed(e.target.value)}
                placeholder="核对面板地址后填写"
              />
            </label>
            </details>}
            {(r.queues||[]).filter(q=>!virtualQueue(q)).map(renderQueue)}
            {r.queues?.some(virtualQueue) && <details>
              <summary>系统虚拟打印机（{r.queues.filter(virtualQueue).length}）</summary>
              {r.queues.filter(virtualQueue).map(renderQueue)}
            </details>}
            {!r.queues?.length && <p>本次没有读到本机队列。</p>}
            {!!r.ports?.length && (
              <p>
                {r.ports
                  .map((p) => p.number + " " + (p.open ? "能连" : "没连上"))
                  .join(" · ")}
              </p>
            )}
            {!!r.supplies?.length && (
              <ul>
                {r.supplies.map((s, i) => (
                  <li key={i}>{s}</li>
                ))}
              </ul>
            )}
            {!!r.events?.length && (
              <section>
                <h3>近十分钟打印事件</h3>
                {r.events.map((v, i) => (
                  <p key={i}>
                    {v.time} · 事件 {v.id} {v.code}
                  </p>
                ))}
              </section>
            )}
            {!!r.matches?.length && (
              <section>
                <h3>跟本次结果有关的处理办法</h3>
                <Cases rows={r.matches} />
              </section>
            )}
            <Receipt value={r.receipt} /></details>
          </>
        )}
        {status && <p role="status">{status}</p>}
      </section>

    </>
  );
}

export function OfficePage() {
  const [mode, setMode] = useState("all"),
    [target, set] = useState(""),
    [code, errorCode] = useState(""),
    [msg, say] = useState(""),
    [lastCode,saveCode]=useState(""),
    [removing, lock] = useState(false);
  const job =
      useFieldTask<Awaited<ReturnType<typeof app.OfficeCheck>>>("office"),
    r = job.result,
    ask = useDecision();
  usePageEvidence("office", r ? { findings: r.findings } : undefined);
  const read = () =>
    job.run(async () => {
      const result=await app.OfficeCheck(
        new mystery.Request({
          mode,
          target: target.trim(),
          errorCode: code.trim(),
        }),
      );saveCode(code.trim());return result;
    });
  async function remove(path: string) {
    if (
      !(await ask(
        "断开 " +
          path +
          " 的已有连接？正在使用这个共享的文件可能需要重新打开。",
      ))
    )
      return;
    lock(true);
    try {
      await app.DisconnectShare(path, true);
      say("已断开所选共享连接");
      await read();
    } catch (e) {
      say(String(e));
    } finally {
      lock(false);
    }
  }
  const findings=r?.findings||[],counts={ok:0,warn:0,fail:0,idle:0};
  for(const f of findings)counts[officeTone(f)]++;
  const countsText="已查 "+findings.length+" 项："+counts.fail+" 项异常，"+counts.warn+" 项需留意";
  const v:Verdict={tone:!r?"idle":counts.fail?"fail":counts.warn?"warn":"ok",
    title:r?countsText:"共享打不开、锁屏就断网？先查这台电脑",
    reason:!r?"选择你碰到的现象，也可以四项一起查。":counts.fail?"先处理红色的项目，再复测。":counts.warn?"黄色项目需要结合现场核对，先看对应提示。":counts.idle?"部分设置只能提供线索，可展开查看原始结果。":"已完成的检查均通过。",
    checks:r?("正常 "+counts.ok+" · 留意 "+counts.warn+" · 异常 "+counts.fail+" · 提示 "+counts.idle):"办公网各项均未测",action:r?"查看本次检查明细":"开始办公网检查"};
  return (
    <section className="panel rel office-release">
      {!r && <p role="status">未检查 · 选好要查的问题，再点「开始办公网检查」读取这台电脑的实际设置。</p>}
      <SymptomVerdict page="办公网排障" v={v} code={lastCode} disabled={job.busy} act={()=>{if(!r)void read();else{const el=document.getElementById("office-details") as HTMLDetailsElement;if(el){el.open=true;el.scrollIntoView({block:"start"})}}}}/>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          say("");
          void read();
        }}
      >
        <fieldset disabled={job.busy || removing}>
          <legend>先选你碰到的现象</legend>
          <div className="office-inputs">
            <label>
              要查什么
              <select value={mode} onChange={(e) => setMode(e.target.value)}>
                <option value="all">四项一起查</option>
                <option value="smb">共享打不开 / 没权限</option>
                <option value="ipv6">能聊天，开网页却转圈</option>
                <option value="power">合盖或锁屏就断网</option>
                <option value="ncsi">能上网，任务栏却有小黄叹号</option>
              </select>
            </label>
            {["all", "smb", "ipv6"].includes(mode) && (
              <label>
                共享主机或要测的域名
                <input
                  value={target}
                  onChange={(e) => set(e.target.value)}
                  placeholder="例如 文件服务器名或网页域名"
                />
              </label>
            )}
            {["all", "smb"].includes(mode) && (
              <label>
                看到的共享错误码
                <input
                  value={code}
                  onChange={(e) => errorCode(e.target.value)}
                  placeholder="例如 1219"
                />
              </label>
            )}
          </div>
        </fieldset>
        <TaskButtons title="按当前选项重新检查" {...job} job="office" />
      </form>
      {r && (
        <>
          <div className="office-cards">{findings.map((f,i)=><article key={i}><span className="tone-chip" data-tone={officeTone(f)}>{f.level==="unmeasured"?"未测":toneLabels[officeTone(f)]}</span><strong>{officeText(f.title)}</strong><small>{officeText(f.detail) || "这项设置没有返回数值。"}</small></article>)}</div>
          <details id="office-details"><summary>展开专业详情（给网管看）</summary>
          <p>本轮用时 {r.elapsedMs} 毫秒</p>
          {findings.map((f,i)=><p key={i}><b>{officeText(f.title)}</b> · {officeText(f.detail)}</p>)}
          {!!r.sessions?.length && (
            <section>
              <h3>已连接的共享</h3>
              {r.sessions.map((s) => (
                <p key={s.path}>
                  {s.path}{" "}
                  <button
                    disabled={removing}
                    onClick={() => void remove(s.path)}
                  >
                    断开这一条连接
                  </button>
                </p>
              ))}
            </section>
          )}
        </details></>
      )}
      {msg && <p role="status">{msg}</p>}
    </section>
  );
}
export function TimelinePanel() {
  const [offset, set] = useState(0),
    [reload, refresh] = useState(0),
    [err, say] = useState(""),
    [busy, lock] = useState(true);
  const [rows, list] = useState<Awaited<ReturnType<typeof app.AssetTimeline>>>(
      [],
    ),
    [next, more] = useState(false);
  useEffect(() => {
    let live = true;
    lock(true);
    list([]);
    say("");
    more(false);
    void app
      .AssetTimeline(offset)
      .then((v) => {
        if (live) {
          list((v || []).slice(0, 12));
          more((v || []).length > 12);
        }
      })
      .catch((e) => {
        if (live) say(String(e));
      })
      .finally(() => {
        if (live) lock(false);
      });
    return () => {
      live = false;
    };
  }, [offset, reload]);
  return (
    <FieldBox title="局域网变化时光机">
      <p>按扫描时间倒序，只比较同一来源、同一范围的两次记录。</p>
      <div className="office-actions">
        <button
          onClick={() => {
            set(0);
            refresh((v) => v + 1);
          }}
        >
          刷新时间轴
        </button>
        <button disabled={busy || !offset} onClick={() => set(offset - 12)}>
          上一页
        </button>
        <button disabled={busy || !next} onClick={() => set(offset + 12)}>
          下一页
        </button>
      </div>
      {err ? (
        <p role="alert">{err}</p>
      ) : busy ? (
        <p>正在读现场快照…</p>
      ) : !rows.length ? (
        <p>当前现场还没有扫描快照。</p>
      ) : (
        rows.map((v) => (
          <section key={v.id} className="office-queue">
            <h3>{new Date(v.time).toLocaleString("zh-CN")}</h3>
            <p>
              {v.scope} · {v.note || (v.changes || []).length + " 项变化"}
            </p>
            {(v.changes || []).map((c, i) => (
              <p key={i} className={c.alert ? "office-warn" : ""}>
                <strong>{c.kind}</strong> · {c.ip} · {c.detail}
              </p>
            ))}
          </section>
        ))
      )}
    </FieldBox>
  );
}
export function DHCPPanel() {
  const [opts, list] = useState<
      Awaited<ReturnType<typeof app.FieldOptions>>["adapters"]
    >([]),
    [ix, set] = useState(0),
    [err, say] = useState("");
  useEffect(() => {
    let live = true;
    app
      .FieldOptions()
      .then((o) => {
        if (live) {
          list(o.adapters || []);
          set(o.adapters?.[0]?.index || 0);
        }
      })
      .catch((e) => {
        if (live) say(String(e));
      });
    return () => {
      live = false;
    };
  }, []);
  const job =
      useFieldTask<Awaited<ReturnType<typeof app.UDPDiscover>>>("dhcp-udp"),
    r = job.result;
  return (
    <FieldBox title="免驱动查多台 DHCP">
      <p>
        在所选网卡发送一次地址申请广播，等 5 秒看谁回应。本机不会接收新租约。
      </p>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (ix) void job.run(() => app.UDPDiscover(ix));
        }}
      >
        <label>
          发包网卡
          <select
            value={ix}
            disabled={job.busy}
            onChange={(e) => set(+e.target.value)}
          >
            {(opts || []).map((a) => (
              <option key={a.index} value={a.index}>
                {a.name}
              </option>
            ))}
          </select>
        </label>
        {ix > 0 ? (
          <TaskButtons title="开始免驱动探测" {...job} job="dhcp-udp" />
        ) : (
          <span>{err || "没有可用网卡"}</span>
        )}
      </form>
      {r && (
        <>
          <p role="status">{r.detail}</p>
          {r.alerts?.map((v) => (
            <p className="office-warn" key={v}>
              {v}
            </p>
          ))}
          {r.offers?.map((o) => (
            <p key={o.server}>
              {o.server} · 提供地址 {o.address} · 掩码 {o.subnet || "未提供"} ·
              网关 {o.gateway || "未提供"}
            </p>
          ))}
        </>
      )}
    </FieldBox>
  );
}
