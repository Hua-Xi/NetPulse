import { useEffect, useRef, useState } from "react";
import {
  CableEcho,
  SaveCableNote,
  StopFieldAudit,
} from "../wailsjs/go/main/App";
import "./field-audits.css";
import {announce} from "./speech";
type Event = {
  observed: string;
  online: boolean;
  initial: boolean;
  ip: string;
};
type Sound = "both" | "alarm" | "off";
export function CableLocator({ seed }: { seed: string }) {
  const [ip, setIP] = useState(seed),
    [interval, pace] = useState(350),
    [sound, setSound] = useState<Sound>("both"),
    [running, show] = useState(false),
    [status, update] = useState<Awaited<ReturnType<typeof CableEcho>>>(),
    [events, setEvents] = useState<Event[]>([]),
    [note, edit] = useState(""),
    [selected, select] = useState<Event>(),
    [message, notify] = useState("");
  const token = useRef(0),
    timer = useRef<number>(),
    audio = useRef<AudioContext>(),
    mode = useRef(sound),
    active = useRef(false),
    alarm = useRef<number>();
  mode.current = sound;
  function tone(freq: number, duration: number) {
    const a = audio.current;
    if (!a || a.state !== "running") return;
    const o = a.createOscillator(),
      g = a.createGain();
    o.frequency.value = freq;
    g.gain.setValueAtTime(0.0001, a.currentTime);
    g.gain.exponentialRampToValueAtTime(0.09, a.currentTime + 0.01);
    g.gain.exponentialRampToValueAtTime(0.0001, a.currentTime + duration);
    o.connect(g);
    g.connect(a.destination);
    o.start();
    o.stop(a.currentTime + duration + 0.01);
    o.onended = () => {
      o.disconnect();
      g.disconnect();
    };
  }
  function stop() {
    token.current++;
    window.clearTimeout(timer.current);
    window.clearInterval(alarm.current);
    if (active.current) void StopFieldAudit("cable").catch(() => {});
    active.current = false;
    show(false);
    const a = audio.current;
    audio.current = undefined;
    if (a) void a.close().catch(() => {});
  }
  useEffect(
    () => () => {
      stop();
    },
    [],
  );
  useEffect(() => {
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape" && active.current) stop();
    };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, []);
  function start() {
    if (active.current) return;
    const target = ip.trim();
    if (!target) return;
    try {
      audio.current = new AudioContext();
      void audio.current
        .resume()
        .catch(() => notify("音频未启用，可继续观察红绿灯"));
    } catch {
      notify("当前环境不支持音频");
    }
    active.current = true;
    const id = ++token.current;
    show(true);
    update(undefined);
    setEvents([]);
    edit("");
    select(undefined);
    let last: boolean | undefined;
    const ring = () => {
      if (mode.current !== "off") tone(820, 0.22);
    };
    async function tick() {
      if (id !== token.current) return;
      const started = performance.now();
      try {
        const v = await CableEcho(target, interval);
        if (id !== token.current) return;
        update(v);
        if (v.online !== last) {
          const ev = {
            observed: v.observed,
            online: v.online,
            initial: last === undefined,
            ip: target,
          };
          setEvents((prev) => [ev, ...prev].slice(0, 500));
          window.clearInterval(alarm.current);
          if (!v.online) {
            ring();
            alarm.current = window.setInterval(ring, 650);
          }
          if (!v.online || last!==undefined) announce(v.online?"cableUp":"cableDown");
          last = v.online;
        }
        if (v.online && mode.current === "both") tone(320, 0.065);
        timer.current = window.setTimeout(
          tick,
          Math.max(0, interval - (performance.now() - started)),
        );
      } catch (e) {
        if (id === token.current) {
          stop();
          notify(String(e));
        }
      }
    }
    void tick();
  }
  return (
    <section
      className={
        "rel panel cable-view" +
        (running ? " cable-active" : "") +
        (running && status && !status.online ? " cable-down" : "")
      }
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          start();
        }}
      >
        <fieldset disabled={running}>
          <label>
            目标 IP
            <input
              required
              value={ip}
              onChange={(e) => setIP(e.target.value)}
            />
          </label>
          <label>
            节拍
            <select value={interval} onChange={(e) => pace(+e.target.value)}>
              {[250, 350, 500, 1000].map((n) => (
                <option key={n} value={n}>
                  {n} ms
                </option>
              ))}
            </select>
          </label>
          <button>开始寻线</button>
        </fieldset>
        <label>
          声音
          <select
            aria-label="声音"
            value={sound}
            onChange={(e) => setSound(e.target.value as Sound)}
          >
            <option value="both">正常短滴 / 断线报警</option>
            <option value="alarm">仅断线响</option>
            <option value="off">静音</option>
          </select>
        </label>
        {running && (
          <button type="button" onClick={stop}>
            停止寻线
          </button>
        )}
      </form>
      <div className="cable-indicator" role="status">
        {running
          ? status
            ? status.online
              ? "● 链路可达"
              : "● 目标失联"
            : "正在探测…"
          : "寻线已停止"}
      </div>
      {status && (
        <p>
          {ip} · {status.online ? status.ms + " ms" : "ICMP 未应答"} ·{" "}
          {status.observed}
        </p>
      )}
      {events.length > 0 && (
        <>
          <h3>断线与恢复记录</h3>
          <ul>
            {events.map((v) => (
              <li key={v.observed}>
                <time>{v.observed}</time> ·{" "}
                {v.initial
                  ? v.online
                    ? "首次接通"
                    : "首次未通"
                  : v.online
                    ? "恢复"
                    : "断线"}{" "}
                {!v.online && (
                  <button
                    onClick={() => {
                      select(v);
                      edit("");
                    }}
                  >
                    标记对应端口
                  </button>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
      {selected && (
        <div>
          <label>
            已确认对应端口备注
            <input
              maxLength={100}
              value={note}
              onChange={(e) => edit(e.target.value)}
            />
          </label>
          <button
            disabled={!note.trim()}
            onClick={() =>
              void SaveCableNote(
                selected.ip,
                note.trim() + " · " + selected.observed,
              )
                .then(() => {
                  notify("已保存到当前现场 IPAM");
                  select(undefined);
                })
                .catch((e) => notify(String(e)))
            }
          >
            写入 IPAM 备注
          </button>
        </div>
      )}
      {message && <p role="status">{message}</p>}
    </section>
  );
}
