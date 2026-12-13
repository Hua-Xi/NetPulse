import { AskAIButton } from "./aiHandoff";
import { useEffect, useRef, useState } from "react";
import { Calculator, Cable, FileUp } from "lucide-react";
import { native, request, message } from "./api";
import { decodeSor } from "./field";
import { Card, Field, Metric, Notice, useJob } from "./ui";
import type { Log } from "./ui";
import type { Estimate, Power, Spec, Trace } from "./types";

// Ignore late calculations even if the user switches back to the original value.
function useCalculation() {
  const job = useJob();
  const revision = useRef(0);
  const [error, setError] = useState("");
  const invalidate = () => { revision.current++; setError(""); };
  useEffect(() => () => { revision.current++; }, []);
  function evaluate<T>(read: () => Promise<T>, accept: (value:T) => void) {
    const ticket = revision.current;
    setError("");
    return job.run(async () => {
      try {
        const value = await read();
        if (ticket === revision.current) accept(value);
      } catch (e) {
        if (ticket === revision.current) setError(message(e));
      }
    });
  }
  return { ...job, error: error || job.error, invalidate, evaluate };
}

export function Budget({ log, masked }: { log: Log; masked: boolean }) {
  const [inputs, setInputs] = useState({
    cameras: "16",
    mbps: "4",
    days: "30",
    diskCount: "4",
    diskTB: "8",
    domes: "0",
    bullets: "16",
    aps: "0",
    budgetW: "240",
  });
  const [raid, setRaid] = useState("raid5"),
    [r, setR] = useState<Estimate | null>(null);
  const job = useCalculation();
  const labels: Record<keyof typeof inputs, string> = {
    cameras: "摄像机路数",
    mbps: "单路码率（Mbps）",
    days: "计划录像天数",
    diskCount: "硬盘块数",
    diskTB: "单盘容量（TB）",
    domes: "球机数 · 30 W",
    bullets: "枪机数 · 12 W",
    aps: "AP 数 · 18 W",
    budgetW: "PoE 额定预算（W）",
  };
  return (
    <Card title="安防三合一算账" extra={<Calculator />}>
      <form
        onChange={job.invalidate}
        onSubmit={(e) => {
          e.preventDefault();
          setR(null);
          const values: Record<string, number | string> = { raid };
          for (const k of Object.keys(labels) as (keyof typeof inputs)[])
            values[k] = Number(inputs[k]);
          void job.evaluate(() => request<Estimate>("estimate", values), result => {
            setR(result);
            const summary =
              result.videoMbps +
              " Mbps · 约 " +
              result.retentionDays +
              " 天 · PoE " +
              result.poeW +
              " W";
            log("安防算账", summary, summary);
          });
        }}
      >
        <div className="fields">
          {(Object.keys(labels) as (keyof typeof inputs)[]).map((k) => (
            <Field key={k} label={labels[k]}>
              <input
                type="number"
                step={["mbps", "diskTB", "budgetW"].includes(k) ? "any" : 1}
                min={
                  ["domes", "bullets", "aps"].includes(k)
                    ? 0
                    : ["cameras", "days", "diskCount"].includes(k)
                      ? 1
                      : 0.001
                }
                required
                value={inputs[k]}
                onChange={(e) => {
                  setInputs({ ...inputs, [k]: e.target.value });
                  setR(null);
                }}
              />
            </Field>
          ))}
          <Field label="磁盘阵列">
            <select
              value={raid}
              onChange={(e) => {
                setRaid(e.target.value);
                setR(null);
              }}
            >
              <option value="none">无 RAID</option>
              <option value="raid1">RAID 1</option>
              <option value="raid5">RAID 5</option>
            </select>
          </Field>
        </div>
        <button className="primary" disabled={job.busy}>
          计算带宽、录像与供电
        </button>
      </form>
      <Notice>{job.error && masked ? "计算失败，请检查输入。" : job.error}</Notice>
      {r && (
        <div className="result">
          <h3>算账结果</h3>
          <AskAIButton moduleName="监控存储与 PoE 算量" summaryText={"总码率 "+r.videoMbps+" Mbps · 预计录像 "+r.retentionDays+" 天 · PoE "+r.poeW+" W"}
            suggestedQuestion="请复核带宽、录像容量和 PoE 预算，并列施工核对项。"/>
          <div className="fields">
            <Metric label="摄像总码率" value={r.videoMbps + " Mbps"} />
            <Metric label="录像保留" value={r.retentionDays + " 天"} />
            <Metric label="千兆上联余量" value={r.gbMargin + " Mbps"} />
            <Metric label="万兆上联余量" value={r.tenGbMargin + " Mbps"} />
            <Metric label="录像净需求" value={r.storageTB + " TB"} />
            <Metric label="PoE 用量" value={r.poeW + " W"} />
          </div>
          <p>
            {r.poeWarning ? "注意供电余量 · " : ""}PoE 已使用 {r.poePercent}%
          </p>
        </div>
      )}
    </Card>
  );
}

export function Fiber({ log, masked }: { log: Log; masked: boolean }) {
  const [specs, setSpecs] = useState<Spec[]>([]),
    [profile, setProfile] = useState("1g-sm-10"),
    [args, setArgs] = useState({
      rxDBm: "-12",
      txDBm: "",
      lengthKm: "",
      connectors: "0",
      splices: "0",
    });
  const [p, setP] = useState<Power | null>(null),
    [trace, setTrace] = useState<Trace | null>(null);
  const job = useCalculation(),
    sor = useJob();
  useEffect(() => {
    void job.run(async () => setSpecs(await request<Spec[]>("specs")));
  }, []);
  useEffect(() => {
    const read = (ev: Event) => {
      void sor.run(async () => {
        setTrace(null);
        const result = await request<Trace>(
          "sor",
          decodeSor((ev as CustomEvent<string>).detail),
        );
        setTrace(result);
        const summary = (result.lengthKnown ? result.lengthM + " m" : "距离未知") + (result.totalLossDB != null ? " · 总损耗 " + result.totalLossDB + " dB" : "");
        log("OTDR 曲线", summary, summary);
      });
    };
    window.addEventListener("netpulse-sor", read);
    return () => window.removeEventListener("netpulse-sor", read);
  }, [log]);
  const labels: Record<keyof typeof args, string> = {
    rxDBm: "收光功率（dBm）",
    txDBm: "发光功率（dBm，选填）",
    lengthKm: "光缆距离（km，选填）",
    connectors: "法兰对数",
    splices: "熔接点数",
  };
  return (
    <>
      <Card title="光功率与光衰" extra={<Cable />}>
        <form
          onChange={job.invalidate}
          onSubmit={(e) => {
            e.preventDefault();
            setP(null);
            const data: Record<string, string | number> = { specId: profile };
            (Object.keys(args) as (keyof typeof args)[]).forEach((k) => {
              if (args[k] !== "") data[k] = Number(args[k]);
            });
            void job.evaluate(() => request<Power>("power", data), v => {
              setP(v);
              const summary = v.conclusion + " · 余量 " + v.marginDB + " dB" + (v.lossDB != null ? " · 实测损耗 " + v.lossDB + " dB" : "");
              log("光功率", summary, summary);
            });
          }}
        >
          <Field label="接收端规格">
            <select
              value={profile}
              onChange={(e) => {
                setProfile(e.target.value);
                setP(null);
              }}
            >
              {specs.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </Field>
          <div className="fields">
            {(Object.keys(args) as (keyof typeof args)[]).map((k) => (
              <Field label={labels[k]} key={k}>
                <input
                  type="number"
                  step={k === "connectors" || k === "splices" ? 1 : "any"}
                  required={k !== "txDBm" && k !== "lengthKm"}
                  value={args[k]}
                  onChange={(e) => {
                    setArgs({ ...args, [k]: e.target.value });
                    setP(null);
                  }}
                />
              </Field>
            ))}
          </div>
          <button className="primary" disabled={job.busy || !specs.length}>
            计算收光余量
          </button>
        </form>
        <Notice>{job.error && masked ? "计算失败，请检查输入。" : job.error}</Notice>
        {p && (
          <div className="result">
            <b>{p.conclusion}</b>
            <p>
              接收余量 {p.marginDB} dB
              {p.lossDB != null ? " · 实测损耗 " + p.lossDB + " dB" : ""}
              {p.expectedDB != null
                ? " · 理论损耗 " + p.expectedDB + " dB"
                : ""}
              {p.deviationDB != null
                ? " · 损耗偏差 " + p.deviationDB + " dB"
                : ""}
            </p>
            <small>{p.note}</small>
          </div>
        )}
      </Card>
      <Card title="OTDR 曲线查看" extra={<small>SR-4731</small>}>
        <button
          disabled={sor.busy}
          onClick={() => sor.run(async () => native().openSor())}
        >
          <FileUp size={18} />
          {sor.busy ? "正在解析…" : "选择 .sor 测量文件"}
        </button>
        <small className="muted">支持 v1 / v2，最大 16 MiB。</small>
        <Notice>{sor.error && masked ? "读取失败，请检查测量文件。" : sor.error}</Notice>
        {trace && <TraceView trace={trace} masked={masked} />}
      </Card>
    </>
  );
}
function TraceView({ trace: t, masked }: { trace: Trace; masked: boolean }) {
  const points = t.points || [];
  const hi = Math.max(...points.map((p) => p.db)),
    lo = Math.min(...points.map((p) => p.db)),
    end = Math.max(1, ...points.map((p) => p.m));
  const line = points
    .map(
      (p) =>
        (p.m / end) * 300 +
        "," +
        (107 - ((p.db - lo) / (hi - lo || 1)) * 100),
    )
    .join(" ");
  return (
    <div className="result">
      <b>
        {t.wavelengthNM} nm · {t.version}
      </b>
      {points.length > 0 && (
        <>
          <svg
            className="curve"
            viewBox="0 0 300 110"
            preserveAspectRatio="none"
            role="img"
            aria-label="OTDR 测量曲线"
          >
            <polyline
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              points={line}
            />
          </svg>
          <small>
            纵轴 {lo.toFixed(1)}–{hi.toFixed(1)} dB · 横轴{" "}
            0–{points[points.length - 1].m.toFixed(1)} m
          </small>
        </>
      )}
      {t.lengthKnown && <p>光纤末端 {t.lengthM} m</p>}
      {t.totalLossDB != null && <p>总损耗 {t.totalLossDB} dB</p>}
      {(t.warnings || []).map((w, i) => (
        <Notice key={i}>{masked ? "测量文件包含提示，请在现场模式查看详情。" : w}</Notice>
      ))}
      {(t.events || []).map((e) => (
        <div className="record" key={e.number}>
          <b>{e.kind}</b>
          <code>
            {e.m} m · {e.lossDB} dB
          </code>
        </div>
      ))}
    </div>
  );
}
