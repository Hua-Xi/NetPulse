import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import { useEffect, useMemo, useRef, useState } from "react";
import { message, native, request } from "./api";
import { Card, Field, Notice, useJob } from "./ui";
import type { Network } from "./types";
import { jumpEvent, reading, roles, series } from "./measureModel";
import type { Capture, FileInfo, Frame } from "./measureModel";
import useMeasures from "./useMeasures";
import "./measure.css";

const colors = ["#39a77e", "#4a8ac2", "#cb9632", "#bf6e8c"];
function Points({
  frame,
  targets,
  masked,
}: {
  frame: Frame;
  targets?: string[];
  masked: boolean;
}) {
  return (
    <ul className="measure-points">
      {frame.points.map((p, i) =>
        targets && !targets[i] ? null : (
          <li key={i}>
            <span>
              {roles[i]}
              {!masked && targets?.[i] ? " · " + targets[i] : ""}
            </span>
            <strong>{reading(p)}</strong>
          </li>
        ),
      )}
    </ul>
  );
}
function Replay({ report, masked }: { report: Capture; masked: boolean }) {
  const [cursor, setCursor] = useState(0);
  const fs = report.frames,
    at = Math.min(cursor, fs.length - 1),
    frame = fs[at];
  const duration = Math.max(fs[fs.length - 1].elapsedMs, 1);
  const x = 4 + (292 * frame.elapsedMs) / duration;
  const wave = useMemo(() => {
    const top = fs.reduce(
      (highest, f) =>
        f.points.reduce(
          (v, p) => (p.ok && !p.unknown ? Math.max(v, p.rtt) : v),
          highest,
        ),
      report.config.thresholdMs,
    );
    const paths = report.config.targets.map((t, i) =>
      t ? series(fs, i, top) : "",
    );
    const ticks = new Set(
      fs
        .filter((f) => f.event)
        .map((f) => Math.round(4 + (292 * f.elapsedMs) / duration)),
    );
    const events = Array.from(ticks, (px) => "M" + px + " 95v4").join(" ");
    return { top, paths, events };
  }, [report, duration, fs]);
  return (
    <>
      <p>
        {fs.length} 轮采样 · 第 {at + 1} 轮 ·{" "}
        {new Date(frame.at).toLocaleString()}
      </p>
      <svg
        className="measure-wave"
        viewBox="0 0 300 100"
        role="img"
        aria-label={"延迟波形，纵轴范围 0 到 " + wave.top.toFixed(0) + " 毫秒"}
      >
        {wave.paths.map((path, i) =>
          path ? (
            <path
              key={i}
              fill="none"
              stroke={colors[i]}
              strokeWidth="1.6"
              d={path}
            />
          ) : null,
        )}
        <path d={wave.events} fill="none" stroke="#c14f43" />
        <line
          x1={x}
          x2={x}
          y1="3"
          y2="98"
          stroke="currentColor"
          strokeDasharray="2 2"
        />
      </svg>
      <input
        className="measure-playhead"
        type="range"
        aria-label="回放时间轴"
        min="0"
        max={fs.length - 1}
        value={at}
        onChange={(e) => setCursor(Number(e.target.value))}
      />
      <div className="measure-actions">
        <button
          disabled={jumpEvent(fs, at, -1) === at}
          onClick={() => setCursor(jumpEvent(fs, at, -1))}
        >
          上一个异常
        </button>
        <button
          disabled={jumpEvent(fs, at, 1) === at}
          onClick={() => setCursor(jumpEvent(fs, at, 1))}
        >
          下一个异常
        </button>
      </div>
      <p>{frame.event || "本轮没有异常提示。"}</p>
      <Points frame={frame} targets={report.config.targets} masked={masked} />
    </>
  );
}

export default function Blackbox({ masked }: { masked: boolean }) {
  const { status, problem, refresh } = useMeasures(),
    job = useJob();
  const [targets, setTargets] = useState(["", "", "", ""]),
    [interval, setIntervalMS] = useState(2000),
    [duration, setDuration] = useState(60),
    [threshold, setThreshold] = useState(100);
  const [files, setFiles] = useState<FileInfo[]>([]),
    [report, setReport] = useState<Capture | null>(null),
    [id, setID] = useState(""),
    [confirm, setConfirm] = useState(""),
    [note, setNote] = useState(""),
    [fileErr, setFileErr] = useState("");
  const [saving, setSaving] = useState(false),
    waiting = useRef(false),
    restored = useRef<number>(),
    privacy = useRef(masked);
  privacy.current = masked;
  async function loadFiles() {
    setFiles(await request<FileInfo[]>("measure/records"));
    setFileErr("");
  }
  useEffect(() => {
    let alive = true;
    void request<FileInfo[]>("measure/records")
      .then((v) => {
        if (alive) setFiles(v);
      })
      .catch((e) => {
        if (alive) setFileErr(message(e));
      });
    void request<Network>("interfaces")
      .then((n) => {
        const g = n.interfaces.find((x) => x.gateway);
        if (g && alive && !restored.current)
          setTargets((ts) => [ts[0] || g.gateway, ...ts.slice(1)]);
      })
      .catch(() => {});
    const event = (ev: Event) => {
      if (!waiting.current) return;
      waiting.current = false;
      setSaving(false);
      try {
        const value = JSON.parse((ev as CustomEvent<string>).detail);
        setNote(
          value.cancelled
            ? "已取消。"
            : value.ok
              ? "文件已交给系统。"
              : "文件操作失败，请重试。",
        );
      } catch {
        setNote("系统未返回文件操作结果。");
      }
    };
    window.addEventListener("netpulse-document", event);
    return () => {
      alive = false;
      waiting.current = false;
      window.removeEventListener("netpulse-document", event);
    };
  }, []);
  const task = status?.ghost,
    active = !!task?.running;
  useEffect(() => {
    const cfg = task?.config;
    if (!cfg || !task?.startedAt || restored.current === task.startedAt) return;
    restored.current = task.startedAt;
    setTargets(roles.map((_, i) => cfg.targets[i] || ""));
    setIntervalMS(cfg.intervalMs);
    setDuration(cfg.durationSec);
    setThreshold(cfg.thresholdMs);
  }, [task?.startedAt, task?.config]);
  useEffect(() => {
    if (!status?.savedId) return;
    let alive = true;
    request<FileInfo[]>("measure/records")
      .then((list) => {
        if (alive) {
          setFiles(list);
          setFileErr("");
        }
      })
      .catch((e) => {
        if (alive) setFileErr(message(e));
      });
    return () => {
      alive = false;
    };
  }, [status?.savedId]);
  const start = () =>
    job.run(async () => {
      await request("measure/ghost-start", {
        targets: targets.map((t) => t.trim()),
        intervalMs: interval,
        durationSec: duration,
        thresholdMs: threshold,
      });
      setReport(null);
      setConfirm("");
      setNote("");
      await refresh();
    });
  const stop = () =>
    job.run(async () => {
      await request("measure/ghost-stop", {});
      await refresh();
    });
  const save = () =>
    job.run(async () => {
      await request("measure/save", {});
      await loadFiles();
      await refresh();
      setNote("采样已保存到本机。");
    });
  const play = (chosen: string) =>
    job.run(async () => {
      const r = await request<Capture>("measure/replay", {
        id: chosen,
        masked: false,
      });
      if (!r.frames.length) throw Error("记录中没有采样");
      setReport(r);
      setID(chosen);
      setConfirm("");
      setNote("");
    });
  const exportFile = (share: boolean) =>
    job.run(async () => {
      if (waiting.current) return;
      const mode = privacy.current;
      const file = await request<{ base64: string }>("measure/html", {
        id,
        masked: mode,
      });
      if (privacy.current !== mode) {
        setNote("打码状态已变化，请重新导出。");
        return;
      }
      const bridge = native() as ReturnType<typeof native> & {
        saveFieldDocument?: (
          kind: string,
          base64: string,
          share: boolean,
        ) => void;
      };
      if (!bridge.saveFieldDocument)
        throw Error("当前安卓壳未提供文件保存功能。");
      waiting.current = true;
      setSaving(true);
      setNote("");
      try {
        bridge.saveFieldDocument("html", file.base64, share);
      } catch (e) {
        waiting.current = false;
        setSaving(false);
        throw e;
      }
    });
  const remove = (chosen: string) =>
    job.run(async () => {
      await request("measure/remove", { id: chosen });
      setConfirm("");
      if (chosen === id) setReport(null);
      await loadFiles();
      await refresh();
    });
  return (
    <div data-task-controls="ghost" className="measure-page">
      <Card title="四点连续采样">
        {masked ? (
          <Notice>外发打码已隐藏目标地址。</Notice>
        ) : (
          <>
            <div className="measure-params">
              {roles.map((role, i) => (
                <Field key={role} label={role}>
                  <input
                    {...networkTextInput}
                    disabled={active}
                    value={targets[i]}
                    placeholder="IP 或主机名"
                    onChange={(e) => {
                      const v = normalizeNetworkInput(e.target.value);
                      setTargets((old) => old.map((t, j) => (j === i ? v : t)));
                    }}
                  />
                </Field>
              ))}
            </div>
            <div className="measure-params">
              <Field label="采样间隔（毫秒）">
                <input
                  disabled={active}
                  type="number"
                  min={500}
                  max={60000}
                  value={interval}
                  onChange={(e) => setIntervalMS(Number(e.target.value))}
                />
              </Field>
              <Field label="持续时间（秒）">
                <input
                  disabled={active}
                  type="number"
                  min={1}
                  max={1800}
                  value={duration}
                  onChange={(e) => setDuration(Number(e.target.value))}
                />
              </Field>
              <Field label="高延迟阈值（毫秒）">
                <input
                  disabled={active}
                  type="number"
                  min={1}
                  max={60000}
                  value={threshold}
                  onChange={(e) => setThreshold(Number(e.target.value))}
                />
              </Field>
            </div>
            {!active && (
              <button
                disabled={job.busy || !targets.some((t) => t.trim())}
                onClick={start}
              >
                开始采样
              </button>
            )}
          </>
        )}
        {active && (
          <button disabled={job.busy} onClick={stop}>
            停止采样
          </button>
        )}
        <p>
          四个位置同时测量。手机无法发送 ICMP 时尝试 TCP。完成或停止后自动保存有效采样。
        </p>
        {task?.startedAt && (
          <>
            <p>
              {active ? "采集中" : task.cancelled ? "已停止" : "采样结束"} ·
              已有 {task.count || 0} 轮
            </p>
            {task.latest && (
              <>
                <Points
                  frame={task.latest}
                  targets={task.config?.targets}
                  masked={masked}
                />
                <Notice>{task.latest.event}</Notice>
              </>
            )}
            {!active && !!task.count && (
              <div className="measure-actions">
                <button disabled={job.busy} onClick={() => play("")}>
                  回放本次
                </button>
                <button disabled={job.busy || !!status?.savedId} onClick={save}>
                  {status?.savedId ? "已保存" : "保存本次采样"}
                </button>
              </div>
            )}
            {!active && !!task.count && !status?.savedId && (
              <small>
                {status?.saveError
                  ? masked
                    ? "自动保存失败，请释放空间后重试。"
                    : "自动保存失败：" +
                      status.saveError +
                      "。可点“保存本次采样”重试。"
                  : "采样可保存到当前现场。"}
              </small>
            )}
            <Notice>
              {task.error && (masked ? "采样遇到问题。" : task.error)}
            </Notice>
          </>
        )}
        <Notice>
          {(problem || job.error || fileErr) &&
            (masked ? "操作未完成。" : job.error || problem || fileErr)}
        </Notice>
        <Notice>{note}</Notice>
      </Card>
      <Card title="已保存的记录">
        {!files.length && <p>本机暂无已保存的采样。</p>}
        {files.map((f) => (
          <div className="measure-record" key={f.id}>
            <p>
              {new Date(f.savedAt).toLocaleString()} ·{" "}
              {(f.bytes / 1024).toFixed(0)} KiB
            </p>
            {confirm === f.id ? (
              <div className="measure-actions">
                <button onClick={() => setConfirm("")}>保留</button>
                <button disabled={job.busy} onClick={() => remove(f.id)}>
                  确认删除记录
                </button>
              </div>
            ) : (
              <div className="measure-actions">
                <button disabled={job.busy} onClick={() => play(f.id)}>
                  打开回放
                </button>
                <button onClick={() => setConfirm(f.id)}>删除</button>
              </div>
            )}
          </div>
        ))}
      </Card>
      {report && (
        <Card title="采样回放">
          <AskAIButton moduleName="幽灵丢包与黑匣子" summaryText={"已保存 "+report.frames.length+" 轮采样，用于对照本机、网关及上游各点。"} />
          <Replay
            key={id + ":" + report.frames[0].at}
            report={report}
            masked={masked}
          />
          <div className="measure-actions">
            <button
              disabled={job.busy || saving}
              onClick={() => exportFile(false)}
            >
              保存离线 HTML
            </button>
            <button
              disabled={job.busy || saving}
              onClick={() => exportFile(true)}
            >
              系统分享 HTML
            </button>
          </div>
        </Card>
      )}
    </div>
  );
}
