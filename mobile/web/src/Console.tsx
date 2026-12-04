import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import {switchVendors,vendorFamily} from "./aiSwitch";
import type {SwitchLink,SwitchProposal} from "./aiSwitch";
import { useEffect, useRef, useState } from "react";
import { message, native, request } from "./api";
import { vendors } from "./field";
import { Card, Field, Notice, useJob } from "./ui";
import { cleanConsoleText, mergeConsoleText, vaultKey } from "./consoleLogic";

const platforms: Record<string, string> = {
  ...vendors,
  "h3c-v5": "H3C Comware V5",
  "h3c-v7": "H3C Comware V7",
};
type Kind = "usb" | "ssh" | "telnet";
type DevicePort = { id: string; label: string };
type Live = { kind: Kind; id: string; target: string };
type Reply = {
  session?: string;
  ticket?: string;
  confirm?: boolean;
  fingerprint?: string;
  text?: string;
  closed?: boolean;
  cursor?: number;
  vendor?: string;
  truncated?: boolean;
  command?: string;
  result?: string;
  lines?: string[];
};
type NativeMethods = {
  serialList(token: string): string;
  serialOpen(token: string, id: string, baud: number): string;
  serialPoll(token: string): string;
  serialWrite(token: string, line: string, ticket: string): string;
  serialClose(token: string): string;
  credentialLoad(token: string, key: string): string;
  credentialSave(token: string, key: string, password: string): string;
  credentialDelete(token: string, key: string): string;
};
function bridge<T>(call: (driver: NativeMethods, token: string) => string): T {
  const driver = native();
  const token: string = JSON.parse(driver.getConnection()).token;
  const result = JSON.parse(
    call(driver as typeof driver & NativeMethods, token),
  );
  if (result.error) throw Error(result.error);
  return result;
}
async function disconnect(live: Live) {
  if (live.kind === "usb") bridge((d, t) => d.serialClose(t));
  else await request("switch/close", { session: live.id });
}
function switchCall(op: string, args: object): Promise<Reply> {
  return request("switch/" + op, args);
}
type Confirmation = {
  title: string;
  detail: string;
  accept: () => Promise<void>;
};
function Confirm({
  pending,
  cancel,
  accept,
  busy,
}: {
  pending: Confirmation;
  cancel: () => void;
  accept: () => void;
  busy: boolean;
}) {
  const cancelButton = useRef<HTMLButtonElement>(null),
    ok = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const active = document.activeElement;
    cancelButton.current?.focus();
    return () => {
      if (active instanceof HTMLElement) active.focus();
    };
  }, []);
  return (
    <div
      style={{
        position: "fixed",
        top: 0,
        right: 0,
        bottom: 0,
        left: 0,
        background: "rgba(0,0,0,.72)",
        zIndex: 100,
        display: "flex",
        justifyContent: "center",
        alignItems: "center",
        padding: 16,
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !busy) cancel();
        if (e.key === "Tab") {
          e.preventDefault();
          (document.activeElement === cancelButton.current
            ? ok
            : cancelButton
          ).current?.focus();
        }
      }}
    >
      <section
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="terminal-confirm-title"
        style={{
          background: "#192728",
          color: "#e9f1e9",
          border: "1px solid #78948b",
          padding: 18,
          borderRadius: 12,
          width: "100%",
          maxWidth: "26rem",
          maxHeight: "80vh",
          overflow: "auto",
        }}
      >
        <h2 id="terminal-confirm-title">{pending.title}</h2>
        <pre>{pending.detail}</pre>
        <div className="buttons">
          <button ref={cancelButton} disabled={busy} onClick={cancel}>
            取消
          </button>
          <button ref={ok} disabled={busy} onClick={accept}>
            确认继续
          </button>
        </div>
      </section>
    </div>
  );
}
export default function Console({ masked, initialTarget = "", proposal, takeProposal, onLink }: { masked: boolean; initialTarget?: string;proposal?:SwitchProposal;takeProposal?:()=>void;onLink?:(link?:SwitchLink)=>void }) {
  const [kind, setKind] = useState<Kind>(initialTarget ? "ssh" : "usb"),
    [host, setHost] = useState(initialTarget),
    [port, setPort] = useState("22"),
    [user, setUser] = useState("");
  const [password, setPassword] = useState(""),
    [save, setSave] = useState(false);
  const [ports, setPorts] = useState<DevicePort[]>([]),
    [device, setDevice] = useState(""),
    [baud, setBaud] = useState(9600);
  const [live, setLive] = useState<Live | null>(null),
    liveRef = useRef<Live | null>(null),
    mounted = useRef(false);
  const [text, setText] = useState(""),
    [line, setLine] = useState(""),
    [secret, setSecret] = useState(false);
  const [vendor, setVendor] = useState(""),
    [portName, setPortName] = useState(""),
    [resultCmd, setResultCmd] = useState("");
  const [status, setStatus] = useState(""),
    [ready, setReady] = useState(false),
    [pending, setPending] = useState<Confirmation | null>(null);
  const job = useJob();
  const configReply = useRef<string|null>(null);
  const raw = useRef(""),
    output = useRef<HTMLPreElement>(null);
  useEffect(()=>{
    if(initialTarget&&!liveRef.current){setKind("ssh");setHost(initialTarget);}
  },[initialTarget]);
  useEffect(()=>{
    const family=vendorFamily(vendor);
    onLink?.(live&&ready&&!masked&&(live.kind==="usb"||live.kind==="ssh")&&switchVendors[family]?
      {kind:live.kind,vendor:family,target:live.target,connection:live.id}:undefined);
  },[live,ready,masked,vendor,onLink]);
  useEffect(()=>{
    if(!proposal||masked)return;
    takeProposal?.();
    void job.run(()=>prepareAIConfig(proposal));
  },[proposal,masked]);
  function deactivate() {
    const old = liveRef.current;
    liveRef.current = null;
    setLive(null);
    setReady(false);
    setPending(null);
    setPassword("");
    setLine("");
    setSecret(false);
    setSave(false);
    return old;
  }
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      const old = liveRef.current;
      liveRef.current = null;
      if (old) void disconnect(old).catch(() => {});
    };
  }, []);
  // Clear sensitive state even if the parent keeps the terminal mounted.
  const generation = useRef(0);
  useEffect(() => {
    if (!masked) return;
    generation.current++;
    const old = deactivate();
    setText("");
    raw.current = "";
    setHost("");
    setUser("");
    setPortName("");
    setStatus("");
    if (old) void disconnect(old).catch(() => {});
  }, [masked]);
  useEffect(() => {
    const p = output.current;
    if (p) p.scrollTop = p.scrollHeight;
  }, [text]);
  useEffect(() => {
    if (!live) return;
    let stopped = false,
      timer = 0,
      cursor = 0,
      detected = "";
    async function poll() {
      if (stopped || !live) return;
      try {
        let chunk = "",
          closed = false;
        if (live.kind === "usb") {
          const p = bridge<{ state: string; text: string; error?: string }>(
            (d, t) => d.serialPoll(t),
          );
          chunk = p.text || "";
          closed = p.state === "closed" || p.state === "error";
          if (!stopped) {
            setReady(p.state === "open");
            setStatus(
              p.state === "pending"
                ? "请在系统弹窗中允许使用 USB 设备"
                : p.state === "open"
                  ? "USB 串口已连接"
                  : "串口已断开",
            );
          }
        } else {
          const p = await switchCall("poll", { session: live.id, cursor });
          if (stopped) return;
          cursor = p.cursor || 0;
          chunk =
            (p.truncated ? "\n[较早的输出已省略]\n" : "") + (p.text || "");
          closed = !!p.closed;
          if (p.vendor && detected !== p.vendor) {
            detected = p.vendor;
            setVendor(p.vendor);
          }
        }
        if (stopped) return;
        if (chunk) {
          raw.current = mergeConsoleText(raw.current, chunk);
          if(configReply.current!==null)configReply.current=mergeConsoleText(configReply.current,chunk);
          const clean = cleanConsoleText(raw.current);
          setText(clean);
          if (/(?:password|密码|passcode)\s*[:：]\s*$/i.test(clean.slice(-128)))
            setSecret(true);
          if (live.kind === "usb" && (!detected || detected === "h3c")) {
            const p = await switchCall("detect", {
              sample: raw.current.slice(-8192),
            });
            if (stopped) return;
            if (p.vendor && p.vendor !== detected) {
              detected = p.vendor;
              setVendor(p.vendor);
            }
          }
        }
        if (closed) {
          setStatus("设备已断开，终端输出保留在本页");
          deactivate();
          void disconnect(live).catch(() => {});
          return;
        }
        timer = window.setTimeout(poll, 450);
      } catch (err) {
        if (stopped) return;
        setStatus(message(err));
        deactivate();
        void disconnect(live).catch(() => {});
      }
    }
    void poll();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [live]);
  function start(s: Live, epoch: number) {
    if (!mounted.current || generation.current !== epoch) {
      void disconnect(s).catch(() => {});
      return false;
    }
    liveRef.current = s;
    setLive(s);
    raw.current = "";
    setText("");
    setVendor("");
    setLine("");
    setResultCmd("");
    setReady(s.kind !== "usb");
    setStatus(s.kind === "usb" ? "正在打开串口" : "终端已连接");
    return true;
  }
  async function openNetwork(epoch: number, ticket = "", fingerprint = "") {
    const key = vaultKey(host, Number(port), user);
    const res = await switchCall("open", {
      kind,
      host: host.trim(),
      port: Number(port),
      user,
      password: kind === "ssh" ? password : "",
      ticket,
      fingerprint,
    });
    if (res.confirm) {
      if (!mounted.current || generation.current !== epoch) return;
      setPending({
        title: "核对 SSH 主机指纹",
        detail:
          host +
          ":" +
          port +
          "\n" +
          res.fingerprint +
          "\n请与设备管理员提供的 SHA256 指纹核对。",
        accept: () => openNetwork(epoch, res.ticket, res.fingerprint),
      });
      return;
    }
    if (!res.session) throw Error("未取得终端会话");
    if (
      !start({ kind, id: res.session, target: host.trim() + ":" + port }, epoch)
    )
      return;
    setPassword("");
    if (save && kind === "ssh")
      bridge((d, t) => d.credentialSave(t, key, password));
  }
  async function open() {
    const epoch = generation.current;
    if (kind !== "usb") {
      await openNetwork(epoch);
      return;
    }
    if (!device) throw Error("请先搜索并选择串口");
    bridge((d, t) => d.serialOpen(t, device, baud));
    start(
      {
        kind,
        id: "usb:" + device + ":" + Date.now(),
        target: ports.find((p) => p.id === device)?.label || device,
      },
      epoch,
    );
  }
  async function send(command: string, hidden = false, ticket = "") {
    const current = liveRef.current;
    if (!current || !ready) throw Error("请先连接设备");
    const p =
      current.kind === "usb"
        ? bridge<Reply>((d, t) => d.serialWrite(t, command, ticket))
        : await switchCall("write", {
            session: current.id,
            line: command,
            ticket,
          });
    if (liveRef.current !== current) return;
    if (p.confirm) {
      setPending({
        title: "确认向设备发送",
        detail:
          current.target +
          "\n" +
          (hidden ? "（已隐藏输入）" : command || "（回车）") +
          "\n写操作或交互应答可能改变配置、断开链路。",
        accept: () => send(command, hidden, p.ticket),
      });
      return;
    }
    setLine("");
    setSecret(false);
  }
  async function prepareAIConfig(proposed:SwitchProposal){
    const current=liveRef.current;
    if(!current||!ready||current.kind==="telnet"||current.id!==proposed.connection)throw Error("请连接 USB 串口或 SSH 后再下发。");
    const ensureReady=async()=>{
      if(liveRef.current!==current)throw Error("终端连接已更换，配置已停止。");
      const sample=raw.current.slice(-8192);
      const detected=await switchCall("detect",{sample});
      const prompt=cleanConsoleText(sample).trim().split("\n").slice(-1)[0]?.trim()||"";
      if(vendorFamily(detected.vendor||"")!==proposed.vendor||!(/^(?:<[\w.:-]+>|[\w.:-]+#)$/.test(prompt))){
        throw Error("请在当前终端读取厂商信息，并返回初始命令提示符。");
      }
    };
    await ensureReady();
    const verified=await switchCall("ai-plan",{vendor:proposed.vendor,config:proposed.raw});
    const lines=verified.lines;
    if(!lines?.length)throw Error("没有可下发的配置命令。");
    setPending({
      title:"交换机配置下发 · 等待批准",
      detail:switchVendors[proposed.vendor]+" · "+current.target+"\n"+lines.map((line,i)=>(i+1)+". "+line).join("\n"),
      accept:async()=>{
        await ensureReady();
        setStatus("正在等待交换机逐行回执…");
        try{
          for(const line of lines){
            if(liveRef.current!==current)throw Error("终端连接已断开，配置已停止。");
            configReply.current="";
            const dispatch=(ticket="")=>current.kind==="usb"?
              Promise.resolve(bridge<Reply>((d,t)=>d.serialWrite(t,line,ticket))):
              switchCall("write",{session:current.id,line,ticket});
            const first=await dispatch();
            if(first.confirm){
              if(!first.ticket)throw Error("没有收到命令票据。");
              if(liveRef.current!==current)throw Error("终端连接已更换，配置已停止。");
              const sent=await dispatch(first.ticket);
              if(sent.confirm)throw Error("命令确认失效，配置已停止。");
            }
            const deadline=Date.now()+6000;
            let completed=false;
            while(Date.now()<deadline){
              if(liveRef.current!==current)throw Error("设备已断开，配置已停止。");
              const reply=cleanConsoleText(configReply.current||"").trim();
              if(/(?:^|\n)\s*(?:%\s*(?:invalid|incomplete|ambiguous|error|unrecognized|unknown)|error:|unrecognized command|invalid input)/i.test(reply))
                throw Error("设备拒绝命令，后续配置已停止，请查看终端回显。");
              if(/\[\s*[yn]\s*[/|]\s*[ny]\s*\]|\(\s*[yn]\s*[/|]\s*[ny]\s*\)|continue\s*[?:]|password\s*:/i.test(reply))
                throw Error("设备要求再次交互，后续配置已停止。");
              const prompt=reply.split("\n").slice(-1)[0]?.trim()||"";
              if(/^(?:<[\w.:-]+>|\[[^\]\r\n]{1,120}\]|[\w.:-]+(?:\([^)]+\))?#)$/.test(prompt)){
                completed=true;break;
              }
              await new Promise(resolve=>window.setTimeout(resolve,120));
            }
            if(!completed)throw Error("未等到设备提示符，后续配置已停止。");
          }
          setStatus("配置下发完成，请核对终端回显。");
        }finally{configReply.current=null;}
      }
    });
  }
  async function tdr() {
    const plan = await switchCall("tdr", {
      vendor,
      portName,
      sample: text.slice(-512),
    });
    if (!plan.command) throw Error("当前机型没有可执行的测距命令");
    setResultCmd(plan.result || "");
    await send(plan.command);
  }
  if (masked)
    return (
      <Card title="交换机终端">
        <Notice>外发打码已隐藏设备地址、凭据和终端内容。</Notice>
      </Card>
    );
  return (
    <Card title="交换机终端">
      {!live ? (
        <>
          <Field label="连接方式">
            <select
              value={kind}
              onChange={(e) => {
                const v = e.target.value as Kind;
                setKind(v);
                setPort(v === "telnet" ? "23" : "22");
                setPassword("");
                setStatus("");
              }}
            >
              <option value="usb">USB-OTG Console</option>
              <option value="ssh">SSH</option>
              <option value="telnet">Telnet</option>
            </select>
          </Field>
          {kind === "usb" ? (
            <>
              <button
                disabled={job.busy}
                onClick={() =>
                  job.run(async () => {
                    const list = bridge<{ ports: DevicePort[] }>((d, t) =>
                      d.serialList(t),
                    ).ports;
                    setPorts(list);
                    setDevice(list[0]?.id || "");
                    setStatus(
                      list.length ? "" : "未找到串口，请检查 OTG 连接与供电",
                    );
                  })
                }
              >
                搜索 USB 串口
              </button>
              <Field label="USB 串口">
                <select
                  value={device}
                  onChange={(e) => setDevice(e.target.value)}
                >
                  <option value="">请选择</option>
                  {ports.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="波特率 · 8N1">
                <select
                  value={baud}
                  onChange={(e) => setBaud(Number(e.target.value))}
                >
                  <option>9600</option>
                  <option>115200</option>
                </select>
              </Field>
            </>
          ) : (
            <>
              <Field label="设备地址">
                <input
                  {...networkTextInput}
                  value={host}
                  autoComplete="off"
                  onChange={(e) => {
                    setHost(normalizeNetworkInput(e.target.value));
                    setPassword("");
                  }}
                />
              </Field>
              <Field label="端口">
                <input
                  inputMode="numeric"
                  value={port}
                  onChange={(e) => {
                    setPort(normalizeNetworkInput(e.target.value));
                    setPassword("");
                  }}
                />
              </Field>
              {kind === "ssh" ? (
                <>
                  <Field label="用户名">
                    <input
                      autoCapitalize="none"
                      autoComplete="off"
                      value={user}
                      onChange={(e) => {
                        setUser(e.target.value);
                        setPassword("");
                      }}
                    />
                  </Field>
                  <Field label="密码">
                    <input
                      type="password"
                      autoComplete="off"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                    />
                  </Field>
                  <label className="check">
                    <input
                      type="checkbox"
                      checked={save}
                      onChange={(e) => setSave(e.target.checked)}
                    />
                    成功连接后加密保存在本机
                  </label>
                  <div className="buttons">
                    <button
                      disabled={job.busy || !host || !user}
                      onClick={() =>
                        job.run(async () => {
                          const r = bridge<{ value: string }>((d, t) =>
                            d.credentialLoad(t, vaultKey(host, +port, user)),
                          );
                          if (!r.value) throw Error("本机没有这个账号的密码");
                          setPassword(r.value);
                          setStatus("已读取本机密码");
                        })
                      }
                    >
                      读取已存密码
                    </button>
                    <button
                      disabled={job.busy || !host || !user}
                      onClick={() =>
                        job.run(async () => {
                          bridge((d, t) =>
                            d.credentialDelete(t, vaultKey(host, +port, user)),
                          );
                          setPassword("");
                          setSave(false);
                          setStatus("已清除这个账号的本机密码");
                        })
                      }
                    >
                      清除已存密码
                    </button>
                  </div>
                </>
              ) : (
                <p>
                  Telnet
                  明文传输。请在可信的维护网络使用，并在设备提示后输入账号。
                </p>
              )}
            </>
          )}
          <button
            className="primary"
            disabled={
              job.busy ||
              !!pending ||
              (kind === "usb" ? !device : !host || (kind === "ssh" && !user))
            }
            onClick={() => job.run(open)}
          >
            连接设备
          </button>
        </>
      ) : (
        <>
          <div className="buttons">
            <span>
              {live.kind.toUpperCase()} · {live.target}
            </span>
            <button
              disabled={job.busy}
              onClick={() =>
                job.run(async () => {
                  const old = deactivate();
                  if (old) await disconnect(old);
                  setStatus("已断开");
                })
              }
            >
              断开
            </button>
          </div>
        </>
      )}
      <Notice>{status}</Notice>
      <Notice>{job.error}</Notice>
      {(live || text) && (
        <pre
          ref={output}
          aria-label="设备终端输出"
          style={{
            maxHeight: "36vh",
            minHeight: 80,
            overflow: "auto",
            overflowWrap: "break-word",
            wordBreak: "break-all",
          }}
        >
          {text}
        </pre>
      )}
      {live && (
        <>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!job.busy && ready) void job.run(() => send(line, secret));
            }}
          >
            <Field label="命令或登录应答">
              <input
                type={secret ? "password" : "text"}
                autoCapitalize="none"
                autoComplete="off"
                spellCheck={false}
                value={line}
                onChange={(e) => setLine(e.target.value)}
                maxLength={1024}
              />
            </Field>
            <label className="check">
              <input
                type="checkbox"
                checked={secret}
                onChange={(e) => setSecret(e.target.checked)}
              />
              隐藏本次输入
            </label>
            <button disabled={job.busy || !ready || !!pending} type="submit">
              发送一行
            </button>
          </form>
          <div className="buttons">
            {["show version", "display version"].map((cmd) => (
              <button
                key={cmd}
                disabled={job.busy || !ready}
                onClick={() => job.run(() => send(cmd))}
              >
                {cmd}
              </button>
            ))}
          </div>
          <Field label="设备平台（连接后根据回显识别，可手选）">
            <select
              value={vendor}
              onChange={(e) => {
                setVendor(e.target.value);
                setResultCmd("");
              }}
            >
              <option value="">待识别</option>
              {Object.keys(platforms).map((k) => (
                <option key={k} value={k}>
                  {platforms[k]}
                </option>
              ))}
            </select>
          </Field>
          <Field label="测距电口">
            <input
              placeholder="GigabitEthernet1/0/1"
              value={portName}
              onChange={(e) => {
                setPortName(e.target.value);
                setResultCmd("");
              }}
            />
          </Field>
          <p>
            TDR 可能短暂断链，请在维护窗口测试。华为、H3C 需先进入目标电口视图。
          </p>
          <div className="buttons">
            <button
              disabled={!ready || !portName || !vendor || job.busy}
              onClick={() => job.run(tdr)}
            >
              开始 TDR 测距
            </button>
            {resultCmd && (
              <button
                disabled={!ready || job.busy}
                onClick={() => job.run(() => send(resultCmd))}
              >
                读取测距结果
              </button>
            )}
          </div>
        </>
      )}
      {pending && (
        <Confirm
          pending={pending}
          busy={job.busy}
          cancel={() => setPending(null)}
          accept={() =>
            job.run(async () => {
              setPending(null);
              await pending.accept();
            })
          }
        />
      )}
    </Card>
  );
}
