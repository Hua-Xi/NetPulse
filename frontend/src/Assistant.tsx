import { AIRecentButton, scrubAIText, type HandoffDraft } from "./aiHandoff";
import { createPortal } from "react-dom";
import { pagePacket } from "./evidence";
import { BrowserOpenURL } from "../wailsjs/runtime/runtime";
import { Dialog, useDecision } from "./Dialog";
import { DescribeHeal, HealLatest, RestartAsAdmin } from "../wailsjs/go/main/App";
import { AIRoutes } from "./AIRoutes";
import { useCallback, useEffect, useRef, useState } from "react";
import type { Mode, ProbeConfig } from "./types";
import "./assistant.css";
import { Markdown } from "./Markdown";

type Preset = {
  egressInterface?: string;
  name: string;
  protocol: string;
  baseUrl: string;
  model: string;
  timeout: number;
  maxSteps: number;
  cooldown: number;
  mask: boolean;
  hasKey: boolean;
  voice: string;
  systemPrompt: string;
};
type Settings = { active: string; presets: Preset[] };
type Card = {
  id: number;
  name: string;
  risk: string;
  args: string;
  status: string;
  summary: string;
  durationMs: number;
  page: Mode;
  sessionId: string;
};
type View = {
  turnId: number;
  handoff?: boolean;
  state: string;
  paused: boolean;
  text: string;
  error: string;
  cards: Card[];
  previous: { prompt: string; answer: string }[];
  question: string;
};
type AIBackend = {
  AIInterfaces(): Promise<string[]>;
  AISettings(): Promise<Settings>;
  AISavePreset(p: Preset, key: string, clear: boolean): Promise<void>;
  AISelectPreset(name: string): Promise<void>;
  AIDeletePreset(name: string): Promise<void>;
  AITestPreset(name: string): Promise<void>;
  AIPacket(page: string, id: string, round: number): Promise<string>;
  AITunnelHint(id: string, round: number): Promise<string>;
  AIView(): Promise<View>;
  AIApprove(turn: number, card: number, allow: boolean): Promise<void>;
  AIControl(turn: number, action: string, clue: string): Promise<void>;
  AIStart(t: {
    prompt: string;
    mode: string;
    evidence: string;
    scope: string[];
    allRead: boolean;
    automatic: boolean;
    handoff?: boolean;
  }): Promise<void>;
};
export const assistant = window.go?.main?.App as unknown as
  | AIBackend
  | undefined;
const providers = [
  ["DeepSeek","https://platform.deepseek.com/","https://api.deepseek.com/v1","deepseek-chat"],
  ["智谱 GLM","https://open.bigmodel.cn/","https://open.bigmodel.cn/api/paas/v4","glm-4-flash"],
  ["硅基流动","https://cloud.siliconflow.cn/","https://api.siliconflow.cn/v1","deepseek-ai/DeepSeek-V3"],
  ["Lacanien 中转站","https://lacanien.com/","https://lacanien.com/v1","deepseek-chat"],
] as const;
const blank: Preset = {
  name: "",
  protocol: "openai",
  baseUrl: "",
  model: "",
  timeout: 60,
  maxSteps: 8,
  cooldown: 300,
  mask: true,
  hasKey: false,
  voice: "buddy",
  systemPrompt: "",
};
const factoryPreset: Preset = {...blank,name:providers[0][0],baseUrl:providers[0][2],model:providers[0][3]};
function localService(base:string) {
  try {return ["127.0.0.1","localhost","[::1]"].includes(new URL(base).hostname)} catch {return false}
}
const empty: Settings = { active: "", presets: [] };
const stateLabel: Record<string, string> = {
  idle: "待命",
  thinking: "正在分析",
  approval: "等待确认",
  measuring: "正在测量",
  done: "已完成",
  failed: "未完成",
  stopped: "已停止",
  pending: "等待确认",
  running: "执行中",
  completed: "已完成",
  declined: "未批准",
  blocked: "已拦截",
  proposal: "待人工确认方案",
  interrupted: "已中断",
};
function PresetEditor({
  settings,
  refresh,
  report, saved,
}: {
  settings: Settings;
  refresh: () => Promise<void>;
  report: (s: string) => void;
  saved?: () => void;
}) {
  const [p, set] = useState<Preset>(
    settings.presets.find((v) => v.name === settings.active) || settings.presets[0] || factoryPreset,
  );
  const [key, setKey] = useState(""),
    [clear, setClear] = useState(false),
    [busy, setBusy] = useState(false),
    [deleting, setDeleting] = useState(false);
  const [interfaces, setInterfaces] = useState<string[]>([]);
  useEffect(() => {
    let active = true;
    assistant?.AIInterfaces?.().then(names => { if (active && Array.isArray(names)) setInterfaces(names); }).catch(() => {});
    return () => { active = false; };
  }, []);
  const edit = (v: Preset) => {
    set(v);
    setKey("");
    setClear(false);
    setDeleting(false);
  };
  function field<K extends keyof Preset>(k: K, v: Preset[K]) {
    set((old) => ({ ...old, [k]: v }));
  }
  const act = async (f: () => Promise<void>) => {
    setBusy(true);
    try {
      await f();
      await refresh();
    } catch (e) {
      report(String(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="ai-editor">
      <h3>AI 接口设置</h3>
      <fieldset className="ai-provider-list"><legend>选择平台</legend>
      {providers.map(([name,site,baseUrl,model])=><div key={name}>
        <button type="button" disabled={busy} aria-pressed={p.baseUrl===baseUrl} onClick={()=>{
          const existing=settings.presets.find(v=>v.name===name);
          edit({...blank,...(existing?.baseUrl===baseUrl?existing:{}),name,baseUrl,model,protocol:"openai"});
          if(existing && existing.baseUrl!==baseUrl)setClear(true);
        }}>{name}</button><a href={site} onClick={e=>{if((window as Window & {runtime?:{BrowserOpenURL?:(url:string)=>void}}).runtime?.BrowserOpenURL){e.preventDefault();BrowserOpenURL(site)}}} target="_blank" rel="noreferrer" aria-label={name+" 官网"}>前往官网 ↗</a>
      </div>)}</fieldset>
      <label className="api-key-field">
        <span>API Key</span>
        <input
          type="password"
          data-initial-focus
          autoComplete="new-password"
          spellCheck={false}
          value={key}
          placeholder={p.hasKey ? "已安全保存，留空保留" : "粘贴这个平台的 API Key"}
          onChange={(e) => setKey(e.target.value)}
        />
      </label>
      <details className="api-advanced"><summary>高级接口参数</summary>
      <label>AI 出口网卡
        <select aria-label="AI 出口网卡" value={p.egressInterface || ""} onChange={e => field("egressInterface", e.target.value)}>
          <option value="">自动选择能连上此接口的网卡</option>
          {p.egressInterface && !interfaces.includes(p.egressInterface) && <option value={p.egressInterface}>{p.egressInterface}（当前未连接）</option>}
          {interfaces.map(name => <option key={name} value={name}>{name}</option>)}
        </select>
        <small>网线查内网、热点上外网时，可以给 AI 指定热点网卡。</small>
      </label>
      <label>
        已有预设
        <select
          value={settings.presets.some((x) => x.name === p.name) ? p.name : ""}
          onChange={(e) =>
            edit(
              settings.presets.find((v) => v.name === e.target.value) || blank,
            )
          }
        >
          <option value="">新增预设</option>
          {settings.presets.map((v) => (
            <option key={v.name}>{v.name}</option>
          ))}
        </select>
      </label>
      <label>
        预设名
        <input
          maxLength={64}
          value={p.name}
          onChange={(e) => field("name", e.target.value)}
        />
      </label>
      <label>
        协议
        <select
          value={p.protocol}
          onChange={(e) => field("protocol", e.target.value)}
        >
          <option value="openai">OpenAI 兼容</option>
          <option value="gemini">Google Gemini 原生</option>
        </select>
      </label>
      <label>
        Base URL
        <input
          value={p.baseUrl}
          placeholder={
            p.protocol === "gemini"
              ? "https://generativelanguage.googleapis.com/v1beta"
              : "https://api.openai.com/v1"
          }
          onChange={(e) => field("baseUrl", e.target.value)}
        />
      </label>
      <label>
        模型标识
        <input
          value={p.model}
          placeholder="服务商提供的模型名"
          onChange={(e) => field("model", e.target.value)}
        />
      </label>
      {p.hasKey && (
        <label className="ai-check">
          <input
            type="checkbox"
            checked={clear}
            onChange={(e) => setClear(e.target.checked)}
          />
          保存时清除原 Key
        </label>
      )}
      <label>
        回复话风
        <select
          value={p.voice || "buddy"}
          onChange={(e) => field("voice", e.target.value)}
        >
          <option value="buddy">大肥鱼口语搭子</option>
          <option value="report">极简专业报告</option>
        </select>
      </label>
      <label>
        自定义系统提示词
        <textarea
          rows={3}
          maxLength={2500}
          value={p.systemPrompt || ""}
          onChange={(e) => field("systemPrompt", e.target.value)}
          placeholder="例如：先给结论，再列两条实测依据"
        />
      </label>
      <div className="ai-fields">
        {(
          [
            ["timeout", "超时 / 秒", 180],
            ["maxSteps", "工具步数", 15],
            ["cooldown", "冷却 / 秒", 86400],
          ] as const
        ).map(([k, l, max]) => (
          <label key={k}>
            {l}
            <input
              type="number"
              min={1}
              max={max}
              value={p[k]}
              onChange={(e) => field(k, Number(e.target.value))}
            />
          </label>
        ))}
      </div>
      <label className="ai-check">
        <input
          type="checkbox"
          checked={p.mask}
          onChange={(e) => field("mask", e.target.checked)}
        />
        发送前隐藏内网 IP，显示时还原
      </label>
      </details>
      <div className="ai-actions">
        <button
          className="ai-primary"
          disabled={busy || !assistant || (!key.trim() && !p.hasKey && !localService(p.baseUrl))}
          onClick={() =>
            void act(async () => {
              await assistant!.AISavePreset(p, key, clear);
              setKey("");
              setClear(false);
              await assistant!.AISelectPreset(p.name.trim());
              edit({
                ...p,
                name: p.name.trim(),
                hasKey: !!key || (!clear && p.hasKey),
              });
              report("预设已保存并启用");
              saved?.();
            })
          }
        >
          保存并启用
        </button>
        {settings.presets.some(x=>x.name===p.name) && <button
          disabled={busy}
          onClick={() =>
            void act(async () => {
              await assistant!.AITestPreset(p.name);
              report("已保存的预设通过测试，模型已响应");
            })
          }
        >
          测试连通性
        </button>}
        {!!settings.presets.length && <button onClick={() => edit(blank)}>新增预设</button>}
        {settings.presets.some((v) => v.name === p.name) && (
          <button
            disabled={busy}
            onClick={() => {
              if (!deleting) {
                setDeleting(true);
                return;
              }
              void act(async () => {
                await assistant!.AIDeletePreset(p.name);
                edit(blank);
                report("预设已删除");
              });
            }}
          >
            {deleting ? "确认删除" : "删除"}
          </button>
        )}
      </div>
    </section>
  );
}
type Props = {
  host?: HTMLElement | null;
  full?: boolean;
  draft?: { text: string; seq: number; home?:boolean; handoff?:HandoffDraft };
  masked?: boolean;
  page: Mode;
  id: string;
  round: number;
  target: string;
  open: boolean;
  setOpen: (b: boolean) => void;
  trigger: number;
  jump: (p: Mode, id?: string) => void;
  fill: (
    p: Mode,
    target: string,
    protocol: ProbeConfig["protocol"],
    port?: number,
  ) => void;
};
export function Assistant({
  full = false,
  draft,
  masked = false,
  host,
  page,
  id,
  round,
  target,
  open,
  setOpen,
  trigger,
  jump,
  fill,
}: Props) {
  const [settings, setSettings] = useState<Settings>(empty),
    [edit, setEdit] = useState(false),
    [mode, setMode] = useState("teach"),
    [all, setAll] = useState(false),
    [prompt, setPrompt] = useState(""),
    [scope, setScope] = useState(""),
    [cross, setCross] = useState(false);
  const [view, setView] = useState<View>(),
    [note, setNote] = useState(""),
    [sending, setSending] = useState(false),
    [auto, setAuto] = useState(false);
  const [handoff, setHandoff] = useState<HandoffDraft>();
  const isolated = !!handoff || masked;
  const maskNow = useRef(masked);
  maskNow.current = masked;
  function useHandoff(entry: HandoffDraft) {
    setHandoff(entry);
    setPrompt(masked ? entry.masked : entry.plain);
    setCross(false);
    setScope("");
    setMode("teach");
    setAll(false);
    setAuto(false);
    setQuickHint(false);
    setNote("");
  }
  useEffect(() => {
    if (draft?.handoff) useHandoff(draft.handoff);
    else if (draft) { setHandoff(undefined); setPrompt(draft.text); }
  }, [draft]);
  useEffect(() => {
    if (masked) {
      setAuto(false);
      setAll(false);
      setScope("");
      setCross(false);
      if (handoff) setPrompt(current => scrubAIText(current, true, handoff.privateValues));
    }
  }, [masked, handoff]);
  const [quickHint,setQuickHint]=useState(false);
  const promptBox = useRef<HTMLTextAreaElement>(null);
  const [keyGuide,guide]=useState(false);
  const [guideNote,guideMessage]=useState("");
  const consumed=useRef(0);
  const pending=useRef<{text:string;seq:number}>();
  const decide=useDecision();
  const seenTrigger = useRef(0),
    mounted = useRef(true),
    lock = useRef(false);
  const refresh = useCallback(async () => {
    if (assistant) setSettings(await assistant.AISettings());
  }, []);
  useEffect(() => {
    mounted.current = true;
    void refresh().catch((e) => setNote(String(e)));
    return () => {
      mounted.current = false;
    };
  }, [refresh]);
  const active = ["approval", "thinking", "measuring"].includes(
    view?.state || "",
  );
  useEffect(() => {
    if (!assistant || (!open && !active)) return;
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const v = await assistant!.AIView();
        if (live) setView(v);
      } catch (e) {
        if (live) setNote(String(e));
      } finally {
        if (live) timer = setTimeout(poll, 240);
      }
    };
    void poll();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [open, active]);
  function useQuickPhrase(action: string) {
    const details = quickHint ? "" : prompt.trim();
    const instruction = action + "。请引用本次会话的实测证据，标明尚未核实的部分。";
    const template = instruction + "\n\n故障现象：";
    setPrompt(details ? instruction + "\n\n" + details : template + "\n影响范围：\n已经做过的检查：");
    setQuickHint(!details);
    requestAnimationFrame(() => {
      promptBox.current?.focus();
      if (!details) promptBox.current?.setSelectionRange(template.length, template.length);
    });
  }
  async function start(question: string, attach: boolean, automatic = false) {
    if (!assistant || lock.current) return;
    lock.current = true;
    setSending(true);
    setNote("");
    try {
      if (!settings.active) {
        setEdit(true);
        setNote("请先启用一个 API 预设，也可复制本页诊断包离线分析。");
        return;
      }
      const evidence = attach && !isolated
        ? await pagePacket(
            automatic ? "monitor" : page,
            automatic ? "" : id,
            automatic ? 0 : round,
            assistant,
          )
        : "";
      const protect = masked || maskNow.current;
      const summaryOnly = !!handoff || protect;
      const targets = summaryOnly ? [] : scope.split(/[\s,，]+/).filter(Boolean);
      if (!summaryOnly && attach && target && !automatic) targets.push(target);
      if (summaryOnly && automatic) return;
      await assistant.AIStart({
        prompt: summaryOnly ? scrubAIText(question, protect, handoff?.privateValues) : question.trim(),
        evidence: summaryOnly ? "" : evidence,
        scope: automatic ? [] : targets,
        mode: summaryOnly ? "teach" : mode,
        allRead: !summaryOnly && !automatic && mode === "agent" && all,
        handoff: summaryOnly,
        automatic,
      });
      setView(await assistant.AIView());
      setPrompt("");
      setAll(false);
      setOpen(true);
    } catch (e) {
      setNote(String(e));
    } finally {
      lock.current = false;
      if (mounted.current) setSending(false);
    }
  }
  async function launchHome(request:{text:string;seq:number}) {
    if (!assistant || lock.current) return;
    lock.current=true;
    setSending(true);
    try {
      const [fresh,current]=await Promise.all([assistant.AISettings(),assistant.AIView()]);
      if(pending.current?.seq!==request.seq)return;
      setSettings(fresh);
      if(["approval","thinking","measuring"].includes(current.state)){
        setNote("上一轮还在排查。点下方「补充或转向」即可把新问题交给它。");
        pending.current=undefined;
        return;
      }
      const preset=fresh.presets.find(p=>p.name===fresh.active);
      if(!preset || (!preset.hasKey && !localService(preset.baseUrl))){
        guideMessage("");guide(true);return;
      }
      guide(false);
      const evidence = masked || maskNow.current ? "" : await assistant.AIPacket("environment","",0);
      if(pending.current?.seq!==request.seq)return;
      const protect = masked || maskNow.current;
      await assistant.AIStart({
        prompt: protect ? scrubAIText(request.text,true) : request.text,
        evidence: protect ? "" : evidence,
        mode: protect ? "teach" : "agent", scope:[], automatic:false,
        allRead: !protect && all, handoff:protect
      });
      pending.current=undefined;setView(await assistant.AIView());setPrompt("");setNote("");
    } catch(e){setNote(String(e));} finally {lock.current=false;setSending(false)}
  }
  useEffect(()=>{
    if(!full || !draft?.home || consumed.current===draft.seq)return;
    consumed.current=draft.seq;pending.current=draft;setMode("agent");setEdit(false);
    void launchHome(draft);
  },[draft,full]);
  useEffect(()=>{if(!full){pending.current=undefined;guide(false)}},[full]);
  useEffect(() => {
    if (trigger === seenTrigger.current) return;
    seenTrigger.current = trigger;
    setOpen(true);
    if (active) {
      setNote("当前轮正在运行。可停止后分析新页面，或补充线索。");
      return;
    }
    void start("分析本页实测结果，引用测量值，并给出下一步排查方法。", true);
  }, [trigger]);
  useEffect(() => {
    if (!auto || isolated) return;
    const onEvent = () => {
      if (!active && !lock.current && settings.active)
        void start("分析最新监控告警，给出证据和下一步。", true, true);
    };
    window.addEventListener("netpulse-monitor-alert", onEvent);
    return () => window.removeEventListener("netpulse-monitor-alert", onEvent);
  }, [auto, active, settings.active, mode, isolated]);
  async function control(action: string) {
    if (!view || !assistant) return;
    try {
      if (action === "steer" && isolated) {
        setNote("请先结束当前任务，再单独发送本次摘要。");
        return;
      }
      await assistant.AIControl(view.turnId, action, action === "steer" ? prompt : "");
      if (action === "steer") setPrompt("");
      setView(await assistant.AIView());
    } catch (e) {
      setNote(String(e));
    }
  }
  async function approve(c: Card, ok: boolean) {
    if (!view || !assistant) return;
    try {
      if(ok && c.risk==="mutating" && c.name.startsWith("heal_")){
        const args=JSON.parse(c.args);
        const p=await DescribeHeal(args.interface,args.planId,c.name);
        if(p.needsAdmin && !(await HealLatest()).report?.evidence.admin){if(await decide("需要管理员权限。重开网卡管家后，请重新检查并核对方案。"))await RestartAsAdmin();return}
        if(!await decide(p.title+"。"+p.detail+(p.guarded?" 系统会先备份，30 秒内未确认就会还原。":"")+" 允许本次修复？"))return;
      }
      await assistant.AIApprove(view.turnId, c.id, ok);
      setView(await assistant.AIView());
    } catch (e) {
      setNote(String(e));
    }
  }
  if (!open) return null;
  const content = (
    <aside
      className={full ? "ai-drawer ai-full" : "ai-drawer"}
      aria-label="AI 诊断助手"
    >
      <header>
        <div>
          <h2>{full ? "当前会话" : "诊断助手"}</h2>
        </div>
        {!full && (
          <button
            title="收起诊断助手"
            aria-label="收起诊断助手"
            onClick={() => setOpen(false)}
          >
            ×
          </button>
        )}
      </header>
      <div className="ai-scroll">
        <div className="ai-model">
          <select
            aria-label="启用的 AI 预设"
            value={settings.active}
            onChange={async (e) => {
              try {
                await assistant!.AISelectPreset(e.target.value);
                await refresh();
              } catch (err) {
                setNote(String(err));
              }
            }}
          >
            <option disabled value="">
              尚未配置 API
            </option>
            {settings.presets.map((p) => (
              <option key={p.name}>{p.name}</option>
            ))}
          </select>
          <button aria-expanded={edit} onClick={() => setEdit(!edit)}>
            配置中心
          </button>
        </div>
        {note && (
          <p role="status" className="ai-note">
            {note}
          </p>
        )}
        {keyGuide && <Dialog title="选平台，贴 Key，就能开始排查" close={()=>{pending.current=undefined;guide(false);setNote("问题已保留，可以稍后配置接口。")}}>
          <PresetEditor settings={settings} refresh={refresh} report={guideMessage} saved={()=>{if(pending.current)void launchHome(pending.current)}}/>
          {guideNote && <p role="status">{guideNote}</p>}
        </Dialog>}
        {edit && !keyGuide && (
          <PresetEditor
            settings={settings}
            refresh={refresh}
            report={setNote}
          />
        )}
        {isolated ? <div className="ai-note">
          <span>{masked ? "外发打码中，只发送脱敏问题。" : "仅分析本次摘要。"}不附带历史对话和现场资料，不执行工具。</span>
          {handoff && <button type="button" disabled={active || sending} onClick={()=>{
            setHandoff(undefined);setPrompt("");setNote("");setQuickHint(false);
          }}>清空并退出摘要</button>}
        </div> : <>
        <div className="ai-tabs">
          {[
            ["teach", "教学带路"],
            ["agent", "自主排障"],
          ].map(([k, name]) => (
            <button
              key={k}
              aria-pressed={mode === k}
              disabled={active}
              onClick={() => setMode(k)}
            >
              {name}
            </button>
          ))}
        </div>
        <p className="ai-muted">
          {mode === "teach"
            ? "每次聚焦一步，确认后执行测量。"
            : "根据现场实测连续排查，在每张工具卡中查看依据。"}
        </p>
        <details>
          <summary>本轮授权与告警分析</summary>
          <label>
            自动测量目标
            <input
              value={scope}
              placeholder="IP、完整 URL 或 IP:端口，以空格分隔"
              onChange={(e) => setScope(e.target.value)}
            />
          </label>
          {mode === "agent" && (
            <label className="ai-check">
              <input
                type="checkbox"
                checked={all}
                onChange={(e) => setAll(e.target.checked)}
              />
              本轮全部同意只读工具
            </label>
          )}
          <label className="ai-check">
            <input
              type="checkbox"
              checked={auto}
              onChange={(e) => setAuto(e.target.checked)}
            />
            监控页出现新告警时自动分析
          </label>
        </details>
        </>}
        {!isolated && view?.previous?.map((h, i) => (
          <details key={i}>
            <summary>{h.prompt}</summary>
            <Markdown text={h.answer} />
            <AIRoutes
              text={h.answer}
              jump={(p) => {
                jump(p);
                setOpen(false);
              }}
            />
          </details>
        ))}
        {view?.turnId && (active || !!view.handoff === isolated) ? (
          <section className="ai-response">
            <small>{view.paused ? "已暂停" : stateLabel[view.state]}</small>
            <h3>{view.question}</h3>
            {view.cards.map((c) => {
              let args: {device?:string; commands?:string; vendor?:string; target?: string; protocol?: string; port?: number } =
                {};
              try {
                args = JSON.parse(c.args);
              } catch {}
              const protocol =
                c.name === "run_tcping"
                  ? "tcp"
                  : c.name === "run_http_ping"
                    ? "http"
                    : c.name === "run_udp_dns_ping"
                      ? args.protocol === "udp"
                        ? "udp"
                        : "dns"
                      : "icmp";
              return (
                <article className={"ai-card risk-" + c.risk} key={c.id}>
                  <b>{c.name==="run_switch_command"?"交换机配置下发":c.name}</b>
                  <small>
                    {c.name==="run_switch_command"?(c.status==="pending"?"等待批准":stateLabel[c.status]):c.risk+" · "+stateLabel[c.status]}
                    {c.status === "completed"
                      ? " · " + c.durationMs + " ms"
                      : ""}
                  </small>
                  {c.name==="run_switch_command"?<><strong>向 {args.device} 下发配置 · {args.vendor}</strong><ol className="switch-command-lines">{String(args.commands||"").split("\n").map((line,i)=><li key={i}><code>{line}</code></li>)}</ol></>:<pre>{c.args}</pre>}
                  {c.summary && (
                    <details open={c.status === "proposal"}>
                      <summary>结果摘要</summary>
                      <pre>{c.summary}</pre>
                    </details>
                  )}
                  <div className="ai-actions">
                    {c.status === "pending" && (
                      <>
                        <button
                          className="ai-primary"
                          disabled={view.paused}
                          onClick={() => void approve(c, true)}
                        >
                          {c.name.startsWith("heal_")?"允许修复":"同意执行这一步"}
                        </button>
                        <button
                          disabled={view.paused}
                          onClick={() => void approve(c, false)}
                        >
                          拒绝
                        </button>
                      </>
                    )}
                    {c.page && (
                      <button
                        disabled={c.name.startsWith("run_") && !c.sessionId}
                        onClick={() => {
                          jump(c.page, c.sessionId);
                          setOpen(false);
                        }}
                      >
                        {c.status === "proposal"
                          ? "去网卡管家核对"
                          : "查看功能页"}
                      </button>
                    )}
                    {args.target &&
                      ["ping", "mtr", "mtu", "size", "sweep"].includes(
                        c.page,
                      ) && (
                        <button
                          onClick={() => {
                            fill(c.page, args.target!, protocol, args.port);
                            setOpen(false);
                          }}
                        >
                          填好表单
                        </button>
                      )}
                  </div>
                </article>
              );
            })}
            {view.text && (
              <>
                <Markdown text={view.text} />
                <AIRoutes
                  text={view.text}
                  jump={(p) => {
                    jump(p);
                    setOpen(false);
                  }}
                />
              </>
            )}
            {view.error && (
              <p role="alert" className="ai-note">
                {view.error}
              </p>
            )}
            {active && (
              <div className="ai-actions">
                <button
                  onClick={() => void control(view.paused ? "resume" : "pause")}
                >
                  {view.paused ? "继续" : "暂停"}
                </button>
                <button onClick={() => void control("stop")}>停止本轮</button>
              </div>
            )}
          </section>
        ) : null}
      </div>
      <footer>
        {isolated ? <p className="ai-muted">{masked ? "仅发送脱敏文字" : "仅发送本次摘要"}，不附带现场记录。</p> :
        <label className="ai-check">
          <input
            type="checkbox"
            checked={cross}
            onChange={(e) => setCross(e.target.checked)}
          />
          随问题附上本页实测数据
        </label>}
        <div className="prompt-chips">
          <AIRecentButton onPick={useHandoff}/>
          {[
            "翻译成发给客户/领导的汇报话术",
            "生成电信/联通/移动报障举证话术",
          ].map((q) => (
            <button
              key={q}
              type="button"
              onClick={() => useQuickPhrase(q)}
            >
              {q}
            </button>
          ))}
        </div>
        {handoff && !settings.active && <p className="ai-note" role="status">已带入结果。请在配置中心填写 API Key 后发送。</p>}
        {quickHint && <p className="ai-note" role="status">请补充故障现象（未配 AI Key 时可先去设置配置）</p>}
        <textarea
          ref={promptBox}
          aria-label="现场问题或补充线索"
          maxLength={8192}
          rows={3}
          value={prompt}
          placeholder={
            active ? "补充新线索或更改排查方向…" : "描述故障、目标和发生时间…"
          }
          onChange={(e) => {setPrompt(e.target.value);setQuickHint(false);}}
        />
        <div className="ai-actions">
          <button
            className="ai-primary"
            disabled={!prompt.trim() || sending || !assistant || (active && isolated)}
            onClick={() =>
              active ? void control("steer") : void start(prompt, cross)
            }
          >
            {active ? (isolated ? "等待当前任务结束" : "补充或转向") : "发送问题"}
          </button>
        </div>
      </footer>
    </aside>
  );
  return full && host ? createPortal(content, host) : content;
}
