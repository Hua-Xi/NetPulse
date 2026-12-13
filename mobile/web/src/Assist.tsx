import { AIRecentButton, scrubAIText, type HandoffDraft } from "./aiHandoff";
import { normalizeNetworkInput, normalizeCIDRInput, networkTextInput } from "./networkInput";
import {configPrompt,extractSwitchConfig,switchVendors} from "./aiSwitch";
import type {SwitchLink,SwitchProposal} from "./aiSwitch";
import "./assist.css";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { native, request } from "./api";
import { Card, Field, Notice, useJob } from "./ui";
import { loadWall } from "./cctvWall";
import {
  lastWorkflow,
  rememberWorkflow,
  markStep,
  normalizeService,
  validateModel,
  stepsFor,
  summaryFor,
} from "./assistLogic";
import type { StepState, Workflow } from "./assistLogic";
import type { Report } from "./types";

type Mode = "ai" | "playbook" | "recovery" | "handover";
type Props = {
  initialQuestion?: string;
  handoffDraft?: HandoffDraft;
  switchLink?: SwitchLink;
  onSwitchProposal?: (proposal:SwitchProposal)=>void;
  mode: Mode;
  masked: boolean;
  reports: Report[];
  siteId?: string;
  openTool?: (id: string) => void;
};
type Guide = { name: string; steps: string[]; support: string };
type Catalog = { presets: Preset[]; playbooks: Workflow[]; recovery: Guide[] };
type Preset = { name: string; baseUrl: string; model: string };
type Bridge = {
  readManagedSecret?: (kind: string, scope: string) => string;
  writeManagedSecret?: (kind: string, scope: string, value: string) => boolean;
  saveFieldDocument?: (kind: string, base64: string, share: boolean) => unknown;
};
const bridge = () => native() as ReturnType<typeof native> & Bridge;
function readKey(base: string) {
  const b = bridge();
  return base.startsWith("https://") && b.readManagedSecret
    ? b.readManagedSecret("ai", base)
    : "";
}
function saveKey(base: string, value: string) {
  const b = bridge();
  if (!b.writeManagedSecret)
    throw Error("当前环境没有系统密钥库，可只在本次使用密钥。");
  const result = b.writeManagedSecret("ai", base, value);
  if (!result) throw Error("系统密钥库保存失败。");
}

function Assistant({ masked, reports, initialQuestion, handoffDraft, switchLink, onSwitchProposal }: Props) {
  const [presets, setPresets] = useState<Preset[]>([]),
    [base, setBase] = useState(""),
    [model, setModel] = useState(""),
    [name, setName] = useState("");
  const [key, setKey] = useState(""),
    [question, setQuestion] = useState(initialQuestion || ""),
    [inventory, setInventory] = useState(false),
    [topology, setTopology] = useState(false),
    [diagnostics, setDiagnostics] = useState(false),
    [switchLogs, setSwitchLogs] = useState(false),
    [ghost, setGhost] = useState(false),
    [watchdiag, setWatchDiag] = useState(false);
  const [configure, setConfigure] = useState(false);
  const [handoff, setHandoff] = useState(handoffDraft);
  function useHandoff(entry: HandoffDraft) {
    setHandoff(entry);
    setQuestion(masked ? entry.masked : entry.plain);
    setConfigure(false);
    setNote("");
  }
  useEffect(()=>{ if (handoffDraft) useHandoff(handoffDraft); }, [handoffDraft]);
  useEffect(()=>{
    if (masked && handoff) setQuestion(current=>scrubAIText(current,true,handoff.privateValues));
  }, [masked,handoff]);
  const [preview, setPreview] = useState(""),
    [answer, setAnswer] = useState(""),
    [note, setNote] = useState(""),
    [loadError, setLoadError] = useState("");
  const reviewRevision = useRef(0);
  const job = useJob(),
    xhr = useRef<XMLHttpRequest | null>(null);
  useEffect(() => {
    let alive = true;
    request<{ presets: Preset[] }>("assist/catalog")
      .then((r) => {
        if (!alive) return;
        setPresets(r.presets);
        let chosen = r.presets[0];
        try {
          const saved = JSON.parse(
            native().getPreference?.("ai-service") || "null",
          );
          if (
            saved &&
            typeof saved.baseUrl === "string" &&
            typeof saved.model === "string"
          )
            chosen = {
              baseUrl: normalizeService(saved.baseUrl),
              model: saved.model,
              name:
                r.presets.find((v) => v.baseUrl === saved.baseUrl)?.name ||
                "自定义",
            };
        } catch {
          /* Default to the first preset on invalid preferences. */
        }
        if (chosen) {
          setName(chosen.name);
          setBase(chosen.baseUrl);
          setModel(chosen.model);
        }
      })
      .catch(() => {
        if (alive) setLoadError("无法读取模型列表，请重新打开此页。");
      });
    return () => {
      alive = false;
      xhr.current?.abort();
    };
  }, []);
  // Invalidate the preview in the same commit as the changed opt-in.
  useLayoutEffect(() => {
    reviewRevision.current++;
    setPreview("");
    setAnswer("");
    return () => { reviewRevision.current++; };
  }, [
    base,
    model,
    key,
    question,
    inventory,
    topology,
    diagnostics,
    switchLogs,
    ghost,
    watchdiag,
    !!handoff,
    reports,
    masked,
    configure,
    switchLink,
  ]);
  function select(name: string) {
    const p = presets.find((v) => v.name === name);
    setName(name);
    setBase(p?.baseUrl || "");
    setModel(p?.model || "");
    setKey("");
    setNote("");
  }
  const prepare = () =>
    job.run(async () => {
      const scope = normalizeService(base);
      validateModel(model);
      if (key && (scope.includes(key) || model.includes(key)))
        throw Error("请只在 API Key 栏输入密钥。");
      const entered = key ? question.split(key).join("[密钥]") : question;
      const safeQuestion = masked || handoff ? scrubAIText(entered, masked, handoff?.privateValues) : entered;
      const includeAttachments = !masked && !handoff;
      const review = reviewRevision.current;
      const r = await request<{ reviewed: string }>("assist/preview", {
        question: includeAttachments&&configure&&switchLink ? configPrompt(switchLink.vendor)+"\n现场需求："+safeQuestion : safeQuestion,
        inventory: includeAttachments && inventory,
        topology: includeAttachments && topology,
        ghost: includeAttachments && ghost,
        watchdiag: includeAttachments && watchdiag,
        reports: (includeAttachments ? reports : [])
          .filter((r) => (r.title === "交换机日志" ? switchLogs : diagnostics))
          .slice(-8)
          .map((r) => ({ title: r.title, summary: r.publicText, at: r.at })),
      });
      if (review !== reviewRevision.current) return;
      setPreview(r.reviewed);
      setAnswer("");
      setNote("");
    });
  const send = () =>
    job.run(async () => {
      const scope = normalizeService(base),
        credential = key || readKey(scope);
      if (
        credential &&
        (scope.includes(credential) || model.includes(credential))
      )
        throw Error("请只在 API Key 栏输入密钥。");
      const review = reviewRevision.current;
      const r = await request<{ answer: string }>(
        "assist/ask",
        {
          baseUrl: scope,
          model,
          key: credential,
          reviewed: preview,
          confirmed: true,
        },
        (x) => {
          xhr.current = x;
        },
      );
      if (review !== reviewRevision.current) return;
      setAnswer(r.answer);
      setPreview("");
      if(!masked&&!handoff&&configure&&switchLink&&onSwitchProposal){
        const raw=extractSwitchConfig(r.answer);
        if(raw)onSwitchProposal({raw,vendor:switchLink.vendor,connection:switchLink.connection});
        else setNote("回答没有唯一的配置命令块，未进入下发确认。");
      }
    });
  if (masked && !handoff)
    return (
      <Card title="AI 问答">
        <p>外发打码已开启。可带入一份经脱敏的测量结果。</p>
        <AIRecentButton onPick={useHandoff}/>
      </Card>
    );
  return (
    <Card title="AI 问答">
      <p>选择服务并填写自己的 API Key。先预览，再决定是否发送。</p>
      <fieldset disabled={job.busy} className="assist-fields">
        {!masked&&!handoff&&switchLink&&onSwitchProposal&&<label className="assist-check">
          <input type="checkbox" checked={configure} onChange={e=>setConfigure(e.target.checked)}/>
          为当前{switchVendors[switchLink.vendor]}交换机生成待批配置（{switchLink.kind==="ssh"?"SSH":"USB 串口"}）
        </label>}

        <Field label="服务预设">
          <select value={name} onChange={(e) => select(e.target.value)}>
            {presets.map((p) => (
              <option key={p.name}>{p.name}</option>
            ))}
            <option>自定义</option>
          </select>
        </Field>
        <Field label="服务 Base URL">
          <input
            {...networkTextInput}
            value={base}
            type="text"
            onChange={(e) => {
              setBase(e.target.value);
              setName("自定义");
              setKey("");
              setNote("");
            }}
          />
        </Field>
        <Field label="模型名称">
          <input value={model} onChange={(e) => setModel(e.target.value)} />
        </Field>
        <Field label="API Key（留空使用已保存密钥）">
          <input
            type="password"
            autoComplete="off"
            value={key}
            onChange={(e) => setKey(e.target.value)}
          />
        </Field>
        <div className="cctv-wrap">
          <button
            onClick={() =>
              job.run(async () => {
                const scope = normalizeService(base);
                if (key && (scope.includes(key) || model.includes(key)))
                  throw Error("请只在 API Key 栏输入密钥。");
                validateModel(model);
                if (key) {
                  if (!scope.startsWith("https://"))
                    throw Error("保存密钥请使用 HTTPS。");
                  saveKey(scope, key);
                  setKey("");
                }
                const preferences = native() as {
                  setPreference?(key: string, value: string): boolean | void;
                };
                if (
                  !preferences.setPreference ||
                  preferences.setPreference(
                    "ai-service",
                    JSON.stringify({ baseUrl: scope, model }),
                  ) === false
                )
                  throw Error("服务设置未能保存到本机。");
                setNote("服务配置已保存。");
              })
            }
          >
            保存配置
          </button>
          <button
            onClick={() =>
              job.run(async () => {
                saveKey(normalizeService(base), "");
                setKey("");
                setNote("本服务的已存密钥已清除。");
              })
            }
          >
            清除已存密钥
          </button>
        </div>
        <div className="cctv-wrap"><AIRecentButton onPick={useHandoff}/></div>
        {handoff && <><p>本次仅带入结果摘要。未配置 AI Key 时，请先填写上方设置。</p>
          <button type="button" onClick={()=>{setHandoff(undefined);setQuestion("");setNote("");}}>清空并退出摘要</button></>}
        <Field label="想问什么">
          <textarea
            value={question}
            maxLength={2400}
            onChange={(e) => setQuestion(e.target.value)}
          />
        </Field>
        {!masked && !handoff && <><p>可附带的现场信息</p>
        {(
          [
            [inventory, setInventory, "资产数量"],
            [topology, setTopology, "拓扑数量"],
            [diagnostics, setDiagnostics, "最近检查的脱敏摘要"],
            [switchLogs, setSwitchLogs, "交换机日志结论"],
            [ghost, setGhost, "幽灵丢包统计"],
            [watchdiag, setWatchDiag, "最近的内网测速、分段丢包和 NVR 诊断"],
          ] as const
        ).map(([v, fn, label]) => (
          <label key={label} className="assist-check">
            <input
              type="checkbox"
              checked={v}
              onChange={(e) => fn(e.target.checked)}
            />
            {label}
          </label>
        ))}
        </>}
        <button disabled={!question.trim()} onClick={prepare}>
          预览发送内容
        </button>
        {preview && (
          <div>
            <h3>将发送给 {name}</h3>
            <p className="assist-text">
              {base} · {model}
            </p>
            <pre className="brief">{preview}</pre>
            <button className="primary" onClick={send}>
              确认并发送
            </button>
          </div>
        )}
      </fieldset>
      {job.busy && <p role="status">正在处理…</p>}
      {answer && (
        <div>
          <h3>回答</h3>
          <p className="assist-text">{answer}</p>
        </div>
      )}
      <Notice>{job.error || loadError || note}</Notice>
    </Card>
  );
}

function Playbook({
  siteId,
  openTool,
  workflows,
}: { workflows: Workflow[] } & Props) {
  const sid = siteId || "session",
    [book, choose] = useState(() => lastWorkflow(sid)),
    [rows, setRows] = useState(() =>
      stepsFor(sid, book, workflows[book].steps.length),
    ),
    [note, setNote] = useState("");
  useEffect(() => {
    setRows(stepsFor(sid, book, workflows[book].steps.length));
    setNote("");
  }, [sid, book]);
  const job = useJob();
  return (
    <Card title="故障排查剧本">
      <Field label="出了什么问题">
        <select
          value={book}
          onChange={(e) => {
            const v = Number(e.target.value);
            rememberWorkflow(sid, v);
            choose(v);
          }}
        >
          {workflows.map((g, i) => (
            <option value={i} key={g.name}>
              {g.name}
            </option>
          ))}
        </select>
      </Field>
      {workflows[book].steps.map((step, i) => (
        <div className="entry" key={book + "." + i}>
          <p>
            {i + 1}. {step.text}
          </p>
          <div className="cctv-wrap">
            {step.tool && openTool && (
              <button onClick={() => openTool(step.tool)}>打开检查工具</button>
            )}
            <Field label="本步结果">
              <select
                value={rows[i] || ""}
                onChange={(e) =>
                  setRows(
                    markStep(
                      sid,
                      book,
                      i,
                      e.target.value as StepState,
                      workflows[book].steps.length,
                    ),
                  )
                }
              >
                <option value="">未检查</option>
                <option>通过</option>
                <option>异常</option>
                <option>略过</option>
              </select>
            </Field>
          </div>
        </div>
      ))}
      <button
        onClick={() =>
          job.run(async () => {
            native().copyText(
              workflows[book].name + "\n" + summaryFor(workflows[book], rows),
            );
            setNote("排查记录已复制。");
          })
        }
      >
        复制排查记录
      </button>
      <Notice>{job.error || note}</Notice>
    </Card>
  );
}
function Recovery({ recovery }: { recovery: Guide[] }) {
  const [id, setId] = useState(0),
    [authorized, setAuthorized] = useState(false),
    [note, setNote] = useState("");
  const g = recovery[id],
    job = useJob();
  return (
    <Card title="设备恢复指引">
      <Field label="设备或问题">
        <select
          value={id}
          onChange={(e) => {
            setId(Number(e.target.value));
            setAuthorized(false);
            setNote("");
          }}
        >
          {recovery.map((v, i) => (
            <option key={v.name} value={i}>
              {v.name}
            </option>
          ))}
        </select>
      </Field>
      <label className="assist-check">
        <input
          type="checkbox"
          checked={authorized}
          onChange={(e) => setAuthorized(e.target.checked)}
        />
        我有该设备的管理授权
      </label>
      {authorized && (
        <>
          <ol>
            {g.steps.map((t) => (
              <li key={t}>{t}</li>
            ))}
          </ol>
          {g.support && (
            <>
              <p className="assist-text">{g.support}</p>
              <button
                onClick={() =>
                  job.run(async () => {
                    native().copyText(g.support);
                    setNote("官方支持地址已复制。");
                  })
                }
              >
                复制官方支持地址
              </button>
            </>
          )}
          <p>涉及清空配置、录像或重启业务时，先停下并联系现场负责人。</p>
        </>
      )}
      <Notice>{job.error || note}</Notice>
    </Card>
  );
}
function Handover({ masked, reports, siteId }: Props) {
  const [cidr, setCIDR] = useState(""),
    [note, setNote] = useState(""),
    job = useJob();
  useEffect(() => {
    const done = (ev: Event) => {
      try {
        const raw = (ev as CustomEvent).detail;
        const v = typeof raw === "string" ? JSON.parse(raw) : raw;
        setNote(
          v.cancelled
            ? "已取消。"
            : v.ok
              ? "报告已交给系统处理。"
              : "文件处理失败，请重新选择位置。",
        );
      } catch {
        setNote("未能读取系统保存结果。");
      }
    };
    window.addEventListener("netpulse-document", done);
    return () => window.removeEventListener("netpulse-document", done);
  }, []);
  const save = (share: boolean) =>
    job.run(async () => {
      const n = bridge();
      if (!n.saveFieldDocument) throw Error("当前环境没有系统文件保存功能。");
      if (!siteId) throw Error("正在读取现场，请稍后重试。");
      const slots = loadWall(siteId, n).slots;
      const cameras = slots.map((s, i) => ({
        position: (s.position ?? i) + 1,
        host: new URL(s.device.url).hostname.replace(/^\[|\]$/g, ""),
        vendor: s.device.vendor,
        channel: s.device.channel,
      }));
      const measurements = reports
        .filter((r) => r.title === "光功率" || r.title === "OTDR 曲线")
        .map((r) => ({ title: r.title, summary: r.publicText, at: r.at }));
      const out = await request<{ base64: string }>("assist/xlsx", {
        siteId,
        masked,
        share,
        cidr: normalizeCIDRInput(cidr),
        cameras,
        measurements,
      });
      setNote("请在系统窗口中选择目标。");
      n.saveFieldDocument("xlsx", out.base64, share);
    });
  return (
    <Card title="Excel 现场报告">
      <p>
        包含设备与
        IPAM、监控点位、光纤损耗、拓扑摘要。有整改记录时增加「整改与复测」表，分享只保留编号和状态。光纤数据取自当前网卡本次检查。
      </p>
      <Field label="IPAM 网段（选填，IPv4 /24）">
        <input
          {...networkTextInput}
          type={masked ? "password" : "text"}
          value={cidr}
          onChange={(e) => setCIDR(normalizeNetworkInput(e.target.value))}
          placeholder={masked ? "输入网段" : "例如 192.168.1.0/24"}
        />
      </Field>
      <div className="cctv-wrap">
        <button disabled={job.busy} onClick={() => save(false)}>
          {masked ? "保存脱敏 XLSX" : "保存 XLSX"}
        </button>
        <button disabled={job.busy} onClick={() => save(true)}>
          分享脱敏 XLSX
        </button>
      </div>
      <Notice>{job.error || note}</Notice>
    </Card>
  );
}
function Guides(props: Props) {
  const [catalog, setCatalog] = useState<Catalog | null>(null),
    [error, setError] = useState("");
  useEffect(() => {
    let alive = true;
    request<Catalog>("assist/catalog")
      .then((r) => {
        if (alive) setCatalog(r);
      })
      .catch(() => {
        if (alive) setError("无法读取本机指引，请重新打开。");
      });
    return () => {
      alive = false;
    };
  }, []);
  if (!catalog) return <Notice>{error || "正在读取本机指引…"}</Notice>;
  return props.mode === "playbook" ? (
    <Playbook {...props} workflows={catalog.playbooks} />
  ) : (
    <Recovery recovery={catalog.recovery} />
  );
}
export default function Assist(props: Props) {
  switch (props.mode) {
    case "ai":
      return <Assistant key={props.siteId} {...props} />;
    case "playbook":
    case "recovery":
      return <Guides key={props.mode} {...props} />;
    case "handover":
      return <Handover {...props} />;
  }
}
