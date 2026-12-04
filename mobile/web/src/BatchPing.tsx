import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput } from "./networkInput";
import { useEffect, useState } from "react";
import { message, request } from "./api";
import { Card, Field, Notice, useJob } from "./ui";

type Row = {
  ip: string; status: string; current: number; average: number;
  received: number; lost: number; lossRate: number; lastLoss: number;
};
type Status = { running: boolean; rows: Row[] };

export default function BatchPing({ input, onInput, masked }: {
  input: string; onInput: (input: string) => void; masked: boolean;
}) {
  const [status, setStatus] = useState<Status>({ running: false, rows: [] });
  const [error, setError] = useState("");
  const job = useJob();
  useEffect(() => {
    let mounted = true;
    let next = 0;
    async function poll() {
      try {
        const value = await request<Status>("batch-ping/status");
        if (mounted) { setStatus(value); setError(""); }
      } catch (e) {
        if (mounted) setError(message(e));
      }
      if (mounted) next = window.setTimeout(poll, 1000);
    }
    void poll();
    return () => { mounted = false; window.clearTimeout(next); };
  }, []);
  function act(start: boolean) {
    void job.run(async () => {
      await request("batch-ping/" + (start ? "start" : "stop"), start ? { ips: input } : {});
      setStatus(await request<Status>("batch-ping/status"));
    });
  }
  return (
    <Card title="批量长 Ping">
      {!masked && <Field label="IP 地址或连续段">
        <textarea rows={4} maxLength={4096} value={input} disabled={status.running}
          placeholder="192.168.2.10-30" onChange={(e) => onInput(normalizeNetworkInput(e.target.value))} />
      </Field>}
      <small data-task-controls="batch">最多 24 台，每 2 秒探测一次，最长 30 分钟。</small>
      <div className="buttons">
        {!masked && <button className="primary" disabled={job.busy || status.running || !input.trim()}
          onClick={() => act(true)}>开始长 Ping</button>}
        <button disabled={job.busy || !status.running} onClick={() => act(false)}>停止</button>
      </div>
      <Notice>{job.error || error ? (masked ? "操作未完成。" : job.error || error) : ""}</Notice>
      {!!status.rows.length && !status.running && <AskAIButton moduleName="批量长 Ping" summaryText={status.rows.map((r,i)=>
        "目标 "+(i+1)+" · "+r.received+" 次回应 · 丢包 "+r.lost+" 次 · 平均 "+r.average+" ms").join("\n")}/>}
      {status.rows.map((row, index) => (
        <div className={"entry" + (row.lost ? " batch-loss" : "")} key={row.ip}>
          <b>{masked ? "设备 " + (index + 1) : row.ip}</b>
          <p>
            当前 {row.status === "online" ? row.current + " ms" : row.status === "lost" ? "无回包" : row.status === "unavailable" ? "暂无法探测" : "—"}
            {" · "}平均 {row.received ? row.average + " ms" : "—"}
          </p>
          <small>丢包 {row.lost} 次 · {row.lost + row.received ? row.lossRate + "%" : "—"} · 最近掉线 {row.lastLoss ? new Date(row.lastLoss).toLocaleTimeString() : "—"}</small>
        </div>
      ))}
    </Card>
  );
}
