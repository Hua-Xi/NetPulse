import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, normalizeCIDRInput, parseSplitPrefix, networkTextInput } from "./networkInput";
import { useEffect, useMemo, useRef, useState } from "react";
import qrCode from "qrcode-generator";
import { message, native, request } from "./api";
import Confirmation from "./Confirmation";
import type { Adapter } from "./types";
import { Card, Field, Notice, useJob } from "./ui";
import "./fieldtools.css";

type Mode = "subnet" | "oui" | "wol" | "ports" | "diff" | "morse";
type Props = { adapter?: Adapter; masked: boolean; mode?: "tools" | "share" };
type Status = {
  share: {
    running: boolean;
    name: string;
    size: number;
    url: string;
    expires?: string;
  };
  morse: boolean;
};
const titles: Record<Mode, string> = {
  subnet: "子网和掩码",
  oui: "MAC 与厂商",
  wol: "局域网唤醒",
  ports: "单台设备端口",
  diff: "配置比对",
  morse: "端口灯指示",
};
const path = "fieldtools/";
type Subnet = {
  prefix: string;
  mask: string;
  addresses: string;
  last: string;
  parts: string[];
};
type Formats = {
  standard: string;
  huawei: string;
  cisco: string;
  plain: string;
  vendor: string;
};
type Diff = {
  added: number;
  removed: number;
  lines: { kind: string; text?: string; old: number; new: number }[];
  warnings: { line: number; message: string }[];
};
type Port = { port: number; service: string; protocol: string; state: string };

function ShareQR({ url }: { url: string }) {
  const src = useMemo(() => {
    const q = qrCode(0, "M");
    q.addData(url);
    q.make();
    return q.createDataURL(4, 16);
  }, [url]);
  return (
    <img className="field-share-qr" src={src} alt="局域网文件下载二维码" />
  );
}

export function DownloadLink({
  masked,
  url,
  onCopy,
}: {
  masked: boolean;
  url: string;
  onCopy: () => void;
}) {
  if (masked) return <p>下载链接和二维码已隐藏。</p>;
  return (
    <>
      <ShareQR url={url} />
      <p className="field-result">{url}</p>
      <button onClick={onCopy}>复制下载链接</button>
    </>
  );
}

function useStatus() {
  const [status, set] = useState<Status | null>(null),
    [error, setError] = useState("");
  const active = useRef(false),
    seq = useRef(0);
  const refresh = async () => {
    const id = ++seq.current;
    try {
      const data = await request<Status>(path + "status");
      if (active.current && seq.current === id) {
        set(data);
        setError("");
      }
    } catch (e) {
      if (active.current && seq.current === id) setError(message(e));
    }
  };
  useEffect(() => {
    active.current = true;
    void refresh();
    const timer = window.setInterval(refresh, 3000);
    return () => {
      active.current = false;
      seq.current++;
      clearInterval(timer);
    };
  }, []);
  return { status, error, refresh };
}
function Share({ adapter, masked }: Props) {
  const { status, error, refresh } = useStatus(),
    job = useJob();
  const [minutes, setMinutes] = useState("10"),
    [port, setPort] = useState("8080"),
    [code, setCode] = useState(""),
    [singleUse, setSingleUse] = useState(false),
    [notice, setNotice] = useState(""),
    [pending, setPending] = useState(false);
  const share = status?.share;
  useEffect(() => {
    const changed = (event: Event) => {
      try {
        const raw = (event as CustomEvent).detail;
        const data = typeof raw === "string" ? JSON.parse(raw) : raw;
        setNotice(
          data?.cancelled ? "已取消选择文件。" :
            data?.ok ? "已读取所选文件。" : "读取文件失败，请重新选择。",
        );
      } catch {
        setNotice("");
      }
      void refresh();
    };
    window.addEventListener("netpulse-share-file", changed);
    return () => window.removeEventListener("netpulse-share-file", changed);
  }, []);
  useEffect(() => {
    if (masked) setPending(false);
  }, [masked]);
  function start() {
    setPending(false);
    void job.run(async () => {
      if (!adapter) throw Error("请先在现场诊断里选择局域网网卡。");
      if (!/^\d+$/.test(port)) throw Error("端口请输入整数，填 0 自动分配。");
      await request(path + "share/start", {
        adapter: adapter.name,
        source: adapter.ip,
        port: Number(port),
        minutes: Number(minutes),
        code: code.trim(),
        singleUse,
        authorized: true,
      });
      setNotice("分享已开启。同一局域网的设备可扫码下载。");
      await refresh();
    });
  }
  return (
    <Card title="发给没装 App 的设备（网页扫码下载）">
      <p>只分享你选择的一份文件，最多 32 MiB。接收设备需连接同一局域网。</p>
      {share?.name && (
        <p>
          {masked ? "已选文件" : share.name} · {(share.size / 1024).toFixed(1)}{" "}
          KiB
        </p>
      )}
      {!share?.running && !masked && (
        <>
          <button
            onClick={() => {
              const bridge = native();
              if (bridge.pickShareFile) bridge.pickShareFile();
              else setNotice("当前安装包缺少系统文件选择器接口。");
            }}
          >
            选择文件
          </button>
          <Field label="监听端口">
            <input
              inputMode="numeric"
              value={port}
              onChange={(e) => setPort(normalizeNetworkInput(e.target.value))}
            />
          </Field>
          <small>填 0 自动分配，手动可选 1024–65535。</small>
          <Field label="自定义短路径（选填）"><input maxLength={17} value={code} placeholder="例如 /fw，留空生成四位短码" onChange={e => setCode(e.target.value)} /></Field>
          <Field label="有效时长">
            <select
              value={minutes}
              onChange={(e) => setMinutes(e.target.value)}
            >
              {[1, 5, 10, 30].map((n) => (
                <option key={n} value={n}>
                  {n} 分钟
                </option>
              ))}
            </select>
          </Field>
          <label className="check"><input type="checkbox" checked={singleUse} onChange={e=>setSingleUse(e.target.checked)}/>仅首次下载有效</label>
          <button
            className="primary"
            disabled={!share?.name || job.busy || !adapter}
            onClick={() => setPending(true)}
          >
            开启分享
          </button>
          {!adapter && <p>请先连接 Wi-Fi 或工程宝网线。</p>}
        </>
      )}
      {pending && !masked && (
        <Confirmation
          title="确认文件分享"
          cancel={() => setPending(false)}
          submit={start}
        >
          <p>
            在 {adapter?.ip} 分享「{share?.name}」{minutes}{" "}
            分钟。{singleUse ? "仅第一条下载请求有效。" : "同网段设备在停服前可重复下载。"}
          </p>
        </Confirmation>
      )}
      {share?.running && (
        <>
          <p>
            分享中 ·{" "}
            {share.expires && new Date(share.expires).toLocaleTimeString()} 到期
          </p>
          <DownloadLink
            masked={masked}
            url={share.url}
            onCopy={() => {
              try {
                native().copyText(share.url);
                setNotice("下载链接已复制。");
              } catch {
                setNotice("复制失败。");
              }
            }}
          />
        </>
      )}
      {share?.name && (
        <button
          disabled={job.busy}
          onClick={() =>
            void job.run(async () => {
              await request(path + "share/stop", {});
              setNotice(share.running ? "分享已停止。" : "已移除所选文件。");
              await refresh();
            })
          }
        >
          {share.running ? "停止分享" : "移除文件"}
        </button>
      )}
      <Notice>
        {masked && job.error
          ? "操作未完成，请检查连接。"
          : job.error || error || notice}
      </Notice>
    </Card>
  );
}

function Toolbox({ adapter, masked }: Props) {
  const [mode, setMode] = useState<Mode>("subnet"),
    [cidr, setCidr] = useState(""),
    [bits, setBits] = useState(""),
    [mac, setMac] = useState(""),
    [target, setTarget] = useState(""),
    [seconds, setSeconds] = useState("8"),
    [before, setBefore] = useState(""),
    [after, setAfter] = useState(""),
    [result, setResult] = useState<{
      general: string[];
      safe: string[];
    } | null>(null),
    [running, setRunning] = useState(false);
  const job = useJob(),
    { status, refresh } = useStatus();
  const live = useRef(true),
    subnetRevision = useRef(0),
    xhr = useRef<XMLHttpRequest | null>(null);
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
      xhr.current?.abort();
    };
  }, []);
  const online = mode === "ports" || mode === "wol" || mode === "morse";
  const canRun =
    (!online || !!adapter) &&
    (mode === "diff"
      ? !!(before || after)
      : mode === "oui" || mode === "wol"
        ? !!mac.trim()
        : online
          ? !!target.trim()
          : !!cidr.trim());
  function changeSubnetInput(setValue: (value: string) => void, value: string) {
    subnetRevision.current++;
    setResult(null);
    setValue(normalizeNetworkInput(value));
  }
  function run() {
    const revision = subnetRevision.current;
    setResult(null);
    void job.run(async () => {
      const local = {
        source: adapter?.ip,
        adapter: adapter?.name,
        authorized: true,
      };
      const send = <T,>(body: unknown) =>
        request<T>(path + mode, body, (v) => {
          xhr.current = v;
        });
      let rows: string[] = [],
        safe: string[] = [];
      if (mode === "subnet") {
        const r = await send<Subnet>({ cidr: normalizeCIDRInput(cidr), bits: parseSplitPrefix(bits) });
        safe = ["地址总数 · " + r.addresses, "子网数 · " + r.parts.length];
        rows = [
          "网络 · " + r.prefix,
          "掩码 · " + r.mask,
          "末地址 · " + r.last,
          ...safe,
          ...r.parts,
        ];
      } else if (mode === "oui") {
        const r = await send<Formats>({ mac });
        safe = ["登记厂商 · " + r.vendor];
        rows = [
          ...safe,
          "标准 · " + r.standard,
          "华为 · " + r.huawei,
          "Cisco · " + r.cisco,
          "紧凑 · " + r.plain,
        ];
      } else if (mode === "ports") {
        const r = await send<Port[]>({ ...local, target: target.trim() });
        rows = safe = r.map(
          (v) =>
            v.service + " · " + v.protocol + "/" + v.port + " · " + v.state,
        );
      } else if (mode === "wol") {
        rows = safe = [
          (await send<{ message: string }>({ ...local, mac })).message,
        ];
      } else if (mode === "diff") {
        const r = await send<Diff>({ before, after });
        setBefore("");
        setAfter("");
        safe = [
          "新增 " + r.added + " 行，删除 " + r.removed + " 行",
          ...r.warnings.map((w) => "新配置第 " + w.line + " 行 · " + w.message),
        ];
        rows = [
          ...safe,
          ...r.lines
            .filter((l) => l.kind === "add" || l.kind === "delete")
            .map(
              (l) =>
                (l.kind === "add" ? "+ 新 " + l.new : "− 旧 " + l.old) +
                " · " +
                l.text,
            ),
        ];
      } else {
        setRunning(true);
        try {
          const r = await send<{ sent: number }>({
            ...local,
            target: target.trim(),
            seconds: Number(seconds),
          });
          rows = safe = ["已结束，发出 " + r.sent + " 个单跳 ICMP 指示包。"];
        } finally {
          if (live.current) {
            setRunning(false);
            void refresh();
          }
        }
      }
      if (live.current && revision === subnetRevision.current)
        setResult({ general: rows, safe });
    });
  }
  return (
    <Card title="现场工具箱">
      <Field label="选择工具">
        <select
          disabled={job.busy}
          value={mode}
          onChange={(e) => {
            setMode(e.target.value as Mode);
            setResult(null);
            setBefore("");
            setAfter("");
          }}
        >
          {(Object.keys(titles) as Mode[]).map((k) => (
            <option key={k} value={k}>
              {titles[k]}
            </option>
          ))}
        </select>
      </Field>
      {mode === "subnet" && (
        <>
          <Field label="IP / 前缀或掩码">
            <input
              {...networkTextInput}
              type={masked ? "password" : "text"}
              placeholder={masked ? "输入地址与前缀" : "192.168.1.20/24"}
              value={cidr}
              onChange={(e) => changeSubnetInput(setCidr, e.target.value)}
            />
          </Field>
          <Field label="细分前缀长度（选填）">
            <input
              inputMode="numeric"
              value={bits}
              onChange={(e) => changeSubnetInput(setBits, e.target.value)}
            />
          </Field>
        </>
      )}
      {(mode === "oui" || mode === "wol") && (
        <Field label="设备 MAC">
          <input
            type={masked ? "password" : "text"}
            autoComplete="off"
            value={mac}
            onChange={(e) => setMac(normalizeNetworkInput(e.target.value))}
          />
        </Field>
      )}
      {online && (
        <p>
          {adapter
            ? masked
              ? "所选网卡已打码"
              : "所选网卡 · " + adapter.name + " " + adapter.ip
            : "请先连接局域网，再到现场诊断选择网卡。"}
        </p>
      )}
      {(mode === "ports" || mode === "morse") && (
        <Field label="单台设备 IPv4">
          <input
            {...networkTextInput}
            type={masked ? "password" : "text"}
            value={target}
            onChange={(e) => setTarget(normalizeNetworkInput(e.target.value))}
          />
        </Field>
      )}
      {mode === "ports" && (
        <p>
          检查这台设备的网页、终端、文件共享、远程桌面和摄像机端口，同时查询 SNMP 与 ONVIF 发现服务。
        </p>
      )}
      {mode === "morse" && (
        <>
          <Field label="指示时长">
            <select
              value={seconds}
              onChange={(e) => setSeconds(e.target.value)}
            >
              {[3, 8, 15].map((n) => (
                <option key={n} value={n}>
                  {n} 秒
                </option>
              ))}
            </select>
          </Field>
          <p>
            观察交换机端口灯的一长一短节奏，每秒最多 4
            包。设备流量可能遮住闪烁。
          </p>
        </>
      )}
      {mode === "diff" && (
        <>
          <p>
            粘贴时遮住输入，比较后清空。结果只展示已知安全命令或行号。每份最多
            48 KiB。
          </p>
          {(["原配置", "新配置"] as const).map((label, i) => (
            <Field label={label} key={label}>
              <textarea
                className="field-secret"
                autoComplete="off"
                spellCheck={false}
                value={i ? after : before}
                onChange={(e) => (i ? setAfter : setBefore)(e.target.value)}
              />
            </Field>
          ))}
        </>
      )}
      <button className="primary" disabled={!canRun || job.busy} onClick={run}>
        {job.busy
          ? "进行中…"
          : mode === "diff"
            ? "比较配置"
            : mode === "wol"
              ? "发送唤醒包"
              : mode === "ports"
                ? "检查端口"
                : mode === "morse"
                  ? "开始寻灯"
                  : mode === "oui"
                    ? "查厂商"
                    : "计算子网"}
      </button>
      {(running || status?.morse) && (
        <button data-task-controls="morse"
          onClick={() => {
            void request(path + "morse/stop", {})
              .then(refresh)
              .catch(() => {});
          }}
        >
          停止寻灯
        </button>
      )}
      <Notice>
        {masked && job.error ? "操作未完成，请检查输入和网卡。" : job.error}
      </Notice>
      {result && <>
        <pre className="brief field-result">
          {(masked ? result.safe : result.general).join("\n")}
        </pre>
        {mode!=="diff" && <AskAIButton moduleName={titles[mode]} summaryText={result.safe.join("\n")}/>}
      </>}
    </Card>
  );
}
export default function FieldTools(props: Props) {
  return props.mode === "share" ? <Share {...props} /> : <Toolbox {...props} />;
}
