import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { fiber, main } from "../wailsjs/go/models";
import { ScopeCursor } from "./ScopeCursor";
import { ShareActions } from "./ShareActions";
import type { ResultReport } from "./shareReport";
import { maskAddresses } from "./sharePrivacy";
import { usePageEvidence } from "./evidence";
import "./v060.css";

const fmt = (n: number | undefined, unit: string) =>
  n == null ? "未记录" : n + " " + unit;
function TracePlot({ t }: { t: fiber.Trace }) {
  const data = t.points || [];
  if (!data.length) return <p>文件中没有采样点。</p>;
  const width = 840,
    left = 62,
    right = 20,
    top = 22,
    bottom = 206,
    span = Math.max(
      1,
      ...data.map((p) => p.m),
      ...(t.events || []).map((e) => e.m),
    );
  const db = data.map((p) => p.db),
    hi = Math.max(...db),
    lo = Math.min(...db);
  const x = (m: number) => left + ((width - right - left) * m) / span,
    y = (n: number) =>
      bottom - ((bottom - top) * (n - lo)) / Math.max(0.01, hi - lo);
  return (
    <svg
      className="fiber-trace"
      viewBox="0 0 840 242"
      aria-label="OTDR 距离与光信号曲线"
    >
      {[0, 1, 2, 3, 4].map((k) => {
        const v = lo + ((hi - lo) * k) / 4;
        return (
          <g key={k}>
            <line
              x1={left}
              x2={width - right}
              y1={y(v)}
              y2={y(v)}
              stroke="var(--line)"
              strokeDasharray="4 5"
            />
            <text x={left - 6} y={y(v) + 4} textAnchor="end">
              {v.toFixed(1)} dB
            </text>
            <text x={x((span * k) / 4)} y={bottom + 23} textAnchor="middle">
              {Math.round((span * k) / 4)} m
            </text>
          </g>
        );
      })}
      <polyline
        points={data.map((p) => x(p.m) + "," + y(p.db)).join(" ")}
        fill="none"
        stroke="var(--accent)"
        strokeWidth={2}
      />
      {(t.events || []).map((e, i) => (
        <g key={i} stroke={e.warning ? "var(--danger)" : "var(--warning)"}>
          <line
            x1={x(e.m)}
            x2={x(e.m)}
            y1={top}
            y2={bottom}
            strokeDasharray="3 5"
          />
          <circle cx={x(e.m)} cy={top + 4} r={3} />
        </g>
      ))}
      <ScopeCursor
        points={data.map((p) => ({
          x: x(p.m),
          value: p.db,
          heading: p.m + " m",
        }))}
        unit="dB"
        values={[]}
        {...{ width, left, right, top, bottom, y }}
      />
    </svg>
  );
}
function cableRows(
  list: main.CableEvidence[],
  safe: (v: string) => string,
): string[][] {
  return list.flatMap((r) => {
    const endpoint = [safe(r.device), r.port].filter(Boolean).join(" · ");
    return [
      ...(r.optics || []).map((o) => [
        r.source + " · " + r.at,
        endpoint + " " + o.index,
        o.direction + " " + fmt(o.dbm, "dBm") + (o.weak ? " · 弱光" : ""),
      ]),
      ...(r.pairs || []).map((p) => [
        r.source + " · " + r.at,
        endpoint + " 线对 " + p.pair,
        p.state + " · " + fmt(p.meters, "m"),
      ]),
    ];
  });
}
export function FiberPage({
  analyze,
  masked,
  notify,
}: {
  analyze: () => void;
  masked: boolean;
  notify: (s: string, err?: boolean) => void;
}) {
  const [specs, setSpecs] = useState<fiber.Spec[]>([]),
    [id, pick] = useState("1g-sm-10"),
    [rx, setRx] = useState(""),
    [tx, setTx] = useState(""),
    [km, setKm] = useState(""),
    [joints, setJoints] = useState("0"),
    [splices, setSplices] = useState("0");
  const [eventPage,setEventPage]=useState(0);
  const powerRevision = useRef(0);
  function resetPower() {
    powerRevision.current++;
    setPower(undefined);
    setMeasured(undefined);
    sayPower("");
  }
  const [powerError, sayPower] = useState("");
  const [power, setPower] = useState<fiber.PowerResult>(),
    [measured, setMeasured] = useState<fiber.PowerInput>(),
    [trace, setTrace] = useState<fiber.Trace>(),
    [rows, setRows] = useState<main.CableEvidence[]>([]),
    [selected, select] = useState<string[]>([]),
    [at, stamp] = useState(""),
    [error, say] = useState(""),
    [busy, wait] = useState(false);
  useEffect(() => {
    let live = true;
    Promise.all([api.FiberSpecs(), api.FiberEvidence()])
      .then(([s, r]) => {
        if (live) {
          setSpecs(s || []);
          setRows(r || []);
        }
      })
      .catch((e) => {
        if (live) say(String(e));
      });
    return () => {
      live = false;
    };
  }, []);
  async function act(fn: () => Promise<void>) {
    wait(true);
    say("");
    try {
      await fn();
    } catch (e) {
      say(String(e));
    } finally {
      wait(false);
    }
  }
  const safe = (s: string) => (masked ? maskAddresses(s) : s),
    chosen = rows.filter((r) => selected.includes(r.at)),
    extra = cableRows(chosen, safe);
  const eventRows = (trace?.events || []).map((e) => [
    "事件 " + e.number,
    e.m + " m",
    e.kind +
      " · 损耗 " +
      e.lossDB +
      " dB · 反射 " +
      e.reflectionDB +
      " dB" +
      (e.warning ? " · 超标" : ""),
  ]);
  const powerRows =
    power && measured
      ? [
          [
            "光功率计",
            specs.find((s) => s.id === measured.specId)?.name ||
              measured.specId,
            "收光 " +
              fmt(measured.rxDBm, "dBm") +
              " · 余量 " +
              fmt(power.marginDB, "dB"),
          ],
          ...(
            [
              ["实测损耗", power.lossDB],
              ["预计损耗", power.expectedDB],
              ["与预计相差", power.deviationDB],
            ] as const
          )
            .filter(([, n]) => n != null)
            .map(([k, n]) => ["光功率计", k, fmt(n, "dB")]),
        ]
      : [];
  const traceBrief = trace
    ? [
        "波长 " + fmt(trace.wavelengthNM, "nm"),
        "纤长 " + fmt(trace.lengthKnown ? trace.lengthM : undefined, "m"),
        "总损耗 " + fmt(trace.totalLossDB, "dB"),
        "平均衰耗 " + fmt(trace.averageDBKm, "dB/km"),
      ].join(" · ")
    : "";
  const sheet: ResultReport = {
    title: "光纤与线缆体检",
    scope: [
      ...(measured
        ? [specs.find((s) => s.id === measured.specId)?.name || id]
        : []),
      ...(trace ? [safe(trace.instrument) || "OTDR"] : []),
      ...chosen.map((r) => safe(r.device)),
    ].join(" / "),
    at: at || chosen[0]?.at || "",
    status:
      power?.grade === "weak" ||
      power?.grade === "overload" ||
      power?.grade === "marginal" ||
      trace?.events?.some((e) => e.warning)
        ? "attention"
        : "neutral",
    conclusion: power?.conclusion || traceBrief || "已选交换机测量记录",
    evidence: [
      traceBrief,
      extra.length ? "交换机读数 " + extra.length + " 条" : "",
      ...(trace?.warnings || []),
    ]
      .filter(Boolean)
      .join("；"),
    next: "结合端口和测量时间核对同一条线。",
    columns: ["测量来源", "位置 / 项目", "结果"],
    rows: [
      ...powerRows,
      ...(trace ? [["OTDR", safe(trace.instrument), traceBrief]] : []),
      ...eventRows,
      ...extra,
    ],
    wave: [],
  };
  usePageEvidence("fiber", {
    power: power ? { input: measured, result: power } : undefined,
    trace: trace
      ? {
          ...{
            version: trace.version,
            wavelengthNM: trace.wavelengthNM,
            pulseNS: trace.pulseNS,
            index: trace.index,
            lengthM: trace.lengthKnown ? trace.lengthM : null,
            totalLossDB: trace.totalLossDB,
            averageDBKm: trace.averageDBKm,
            warnings: trace.warnings,
          },
          eventColumns: [
            "编号",
            "距离 m",
            "类型",
            "损耗 dB",
            "反射 dB",
            "超标",
          ],
          events: (trace.events || []).map((e) => [
            e.number,
            e.m,
            e.kind,
            e.lossDB,
            e.reflectionDB,
            e.warning,
          ]),
        }
      : undefined,
    switchMeasurements: extra,
  });
  const got = !!(power || trace || chosen.length);
  return (
    <div className="fiber-suite">
      <section className="panel">
        <h2>光功率计算器</h2>
        <form
          className="fiber-form"
          onChange={resetPower}
          onSubmit={(e) => {
            e.preventDefault();
            resetPower();
            const ticket = powerRevision.current;
            void act(async () => {
              const input = new fiber.PowerInput({
                specId: id,
                rxDBm: Number(rx),
                txDBm: tx.trim() ? Number(tx) : undefined,
                lengthKm: km.trim() ? Number(km) : undefined,
                connectors: Number(joints),
                splices: Number(splices),
              });
              try {
                const p = await api.FiberCalculate(input);
                if (ticket !== powerRevision.current) return;
                setPower(p);
                setMeasured(input);
                stamp(new Date().toLocaleString());
              } catch (e) {
                if (ticket === powerRevision.current) sayPower(String(e));
              }
            });
          }}
        >
          <label className="fiber-spec-field">
            光模块规格
            <select value={id} onChange={(e) => pick(e.target.value)}>
              {specs.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </label>
          {(
            [
              ["实测收光 Rx (dBm)", rx, setRx],
              ["发光 Tx (dBm，可选)", tx, setTx],
              ["光纤长度 (km，可选)", km, setKm],
              ["法兰数", joints, setJoints],
              ["熔接点数", splices, setSplices],
            ] as const
          ).map(([label, v, set], i) => (
            <label key={label}>
              {label}
              <input
                type="number"
                required={i === 0}
                step={i > 2 ? 1 : "any"}
                min={i >= 2 ? 0 : undefined}
                value={v}
                onChange={(e) => set(e.target.value)}
              />
            </label>
          ))}
          <button className="button primary" disabled={busy}>
            计算光衰
          </button>
        </form>
        {powerError && <p role="alert">{safe(powerError)}</p>}
        {power && (
          <div className="fiber-reading" data-grade={power.grade}>
            <strong>{power.conclusion}</strong>
            {powerRows.map(([, k, v]) => (
              <div key={k}>
                {k} · {v}
              </div>
            ))}
            <small>{power.note}</small>
          </div>
        )}
      </section>
      <section className="panel">
        <header>
          <h2>OTDR 光纤曲线</h2>
          <button
            disabled={busy}
            onClick={() =>
              act(async () => {
                const t = await api.FiberOpenTrace();
                if (t) {
                  setTrace(t);setEventPage(0);
                  stamp(new Date().toLocaleString());
                }
              })
            }
          >
            打开 .sor 文件
          </button>
        </header>
        {trace ? (
          <>
            <p>{traceBrief}</p>
            <small>
              {safe(trace.instrument)} · 脉冲 {trace.pulseNS} ns · 折射率{" "}
              {trace.index} · SOR {trace.version}
            </small>
            <TracePlot t={trace} />
            {(trace.warnings || []).map((w) => (
              <p className="fiber-warn" key={w}>
                {w}
              </p>
            ))}
            {eventRows.length > 0 && (
              <div className="fiber-table">
                <table>
                  <thead>
                    <tr>
                      <th>编号</th>
                      <th>距离</th>
                      <th>事件与读数</th>
                    </tr>
                  </thead>
                  <tbody>
                    {eventRows.slice(eventPage*80,(eventPage+1)*80).map((row, i) => (
                      <tr
                        key={i}
                        className={trace.events[eventPage*80+i].warning ? "fiber-warn" : ""}
                      >
                        {row.map((cell, j) => (
                          <td key={j}>{cell}</td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
                {eventRows.length>80 && <div><button disabled={!eventPage} onClick={()=>setEventPage(v=>v-1)}>上一页事件</button> {eventPage+1} / {Math.ceil(eventRows.length/80)} <button disabled={(eventPage+1)*80>=eventRows.length} onClick={()=>setEventPage(v=>v+1)}>下一页事件</button></div>}
              </div>
            )}
          </>
        ) : (
          <p>打开仪表导出的 SOR 记录，移动鼠标可读出每个位置的光信号。</p>
        )}
      </section>
      <section className="panel">
        <header>
          <h2>本现场的交换机记录</h2>
          <button
            disabled={busy}
            onClick={() =>
              act(async () => setRows((await api.FiberEvidence()) || []))
            }
          >
            刷新记录
          </button>
        </header>
        {!rows.length ? (
          <p>
            在交换机体检读取光功率，或在交换机终端读出 TDR
            结果后，可在这里勾选同一条线的记录。
          </p>
        ) : (
          rows.map((r) => (
            <label className="fiber-evidence" key={r.at}>
              <input
                type="checkbox"
                checked={selected.includes(r.at)}
                onChange={(e) =>
                  select(
                    e.target.checked
                      ? [...selected, r.at]
                      : selected.filter((s) => s !== r.at),
                  )
                }
              />
              <span>
                {r.at} · {safe(r.device)} {r.port} · {r.source}
                <br />
                {cableRows([r], safe)
                  .map((x) => x[2])
                  .join(" / ")}
              </span>
            </label>
          ))
        )}
      </section>
      {error && <p role="alert">{safe(error)}</p>}
      {got && (
        <div className="fiber-actions">
          <button className="primary" onClick={analyze}>
            送给 AI 研判
          </button>
          <ShareActions
            mode="fiber"
            title={sheet.title}
            masked={masked}
            scanID=""
            notify={notify}
            provided={sheet}
          />
        </div>
      )}
    </div>
  );
}
