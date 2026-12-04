import { AskAIButton } from "./aiHandoff";
import { useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { handover } from "../wailsjs/go/models";
import { presentedText } from "./sharePrivacy";

const initial = {
  cameras: 16,
  resolution: "1080p",
  codec: "H.265",
  mbps: 0,
  days: 30,
  raid: "none",
  domes: 2,
  bullets: 14,
  aps: 0,
  budgetW: 240,
};
export function CameraPlanning() {
  const [input, I] = useState(initial),
    [estimate, R] = useState<Awaited<ReturnType<typeof api.SecurityBudget>>>(),
    [msg, M] = useState("");
  function change<K extends keyof typeof initial>(
    k: K,
    v: (typeof initial)[K],
  ) {
    I((i) => ({ ...i, [k]: v }));
    R(undefined);
    M("");
  }
  function num(
    k: "cameras" | "mbps" | "days" | "domes" | "bullets" | "aps" | "budgetW",
    label: string,
    min: number,
    step = 1,
  ) {
    return (
      <label>
        {label}
        <input
          required
          type="number"
          min={min}
          step={step}
          value={input[k]}
          onChange={(e) => change(k, +e.target.value)}
        />
      </label>
    );
  }
  return (
    <details className="final-details">
      <summary>安防三合一算账器 · 带宽、硬盘与供电</summary>
      <form
        className="final-actions"
        onSubmit={async (e) => {
          e.preventDefault();
          try {
            R(await api.SecurityBudget(new handover.Input(input)));
            M("");
          } catch (err) {
            M(String(err));
          }
        }}
      >
        {num("cameras", "摄像头路数", 1)}
        <label>
          分辨率
          <select
            value={input.resolution}
            onChange={(e) => change("resolution", e.target.value)}
          >
            {["1080p", "4MP", "4K"].map((s) => (
              <option key={s}>{s}</option>
            ))}
          </select>
        </label>
        <label>
          编码
          <select
            value={input.codec}
            onChange={(e) => change("codec", e.target.value)}
          >
            <option>H.264</option>
            <option>H.265</option>
          </select>
        </label>
        {num("mbps", "单路 Mbps（0 按规格估算）", 0, 0.01)}
        {num("days", "录像天数", 1)}
        <label>
          磁盘方案
          <select
            value={input.raid}
            onChange={(e) => change("raid", e.target.value)}
          >
            <option value="none">无 RAID</option>
            <option value="raid1">RAID1 镜像</option>
            <option value="raid5">RAID5</option>
          </select>
        </label>
        {num("domes", "PoE 球机（30 W）", 0)}
        {num("bullets", "PoE 枪机（12 W）", 0)}
        {num("aps", "PoE AP（18 W）", 0)}
        {num("budgetW", "交换机供电预算 W", 1, 0.1)}
        <button className="primary">计算用量</button>
      </form>
      <p role="status">{msg}</p>
      {estimate && <AskAIButton moduleName="监控存储与 PoE 算量" summaryText={
        "总码流 "+estimate.videoMbps+" Mbps · 录像空间 "+estimate.storageTB+" TB · 千兆余量 "+estimate.gbMargin+" Mbps"
      }/>}
      {estimate && (
        <div className="evidence-cards">
          <article>
            <h3>上联带宽</h3>
            <b>{estimate.videoMbps} Mbps</b>
            <p className={estimate.gigOver ? "audit-alert" : ""}>
              千兆余量 {estimate.gbMargin} Mbps {estimate.gigOver && "· 已超载"}
            </p>
            <p className={estimate.tenGigOver ? "audit-alert" : ""}>
              万兆余量 {estimate.tenGbMargin} Mbps{" "}
              {estimate.tenGigOver && "· 已超载"}
            </p>
          </article>
          <article>
            <h3>录像空间</h3>
            <b>{estimate.storageTB} TB</b>
            <p>
              选 4 TB 需 {estimate.disks4} 块，8 TB 需 {estimate.disks8} 块，16
              TB 需 {estimate.disks16} 块。
            </p>
            <small>按全天连续录像、十进制 TB 和所选 RAID 计算。</small>
          </article>
          <article>
            <h3>PoE 总用电</h3>
            <b>
              {estimate.poeW} W · {estimate.poePercent}%
            </b>
            <p className={estimate.poeWarning ? "audit-alert" : ""}>
              {estimate.poeWarning
                ? "已达到供电预算的 80%，请预留夜间补光功耗。"
                : "低于供电预算的 80%。"}
            </p>
          </article>
        </div>
      )}
    </details>
  );
}
export function CameraEvidencePanel() {
  const [ip, I] = useState(""),
    [sw, S] = useState(""),
    [idx, N] = useState(""),
    [pse, P] = useState(""),
    [data, D] = useState<Awaited<ReturnType<typeof api.CameraEvidence>>>(),
    [msg, M] = useState("");
  return (
    <details className="final-details">
      <summary>同一台摄像头 · 视频、网络与端口对照</summary>
      <p>
        先在近 5 分钟内做 RTSP、目标 Ping
        和交换机只读体检，再填这台摄像头实际接入的端口。
      </p>
      <form
        className="final-actions"
        onChange={() => D(undefined)}
        onSubmit={async (e) => {
          e.preventDefault();
          try {
            D(
              await api.CameraEvidence(
                ip.trim(),
                sw.trim(),
                idx.trim(),
                pse.trim(),
              ),
            );
            M("");
          } catch (err) {
            M(String(err));
          }
        }}
      >
        <label>
          摄像头 IP
          <input required value={ip} onChange={(e) => I(e.target.value)} />
        </label>
        <label>
          交换机 IP
          <input value={sw} onChange={(e) => S(e.target.value)} />
        </label>
        <label>
          接口 ifIndex
          <input
            value={idx}
            onChange={(e) => N(e.target.value)}
            placeholder="如 7"
          />
        </label>
        <label>
          PoE 组.口
          <input
            value={pse}
            onChange={(e) => P(e.target.value)}
            placeholder="如 1.7"
          />
        </label>
        <button className="primary">查看三段实测</button>
      </form>
      <p role="status">{msg}</p>
      {data && (
        <>
          <div className="evidence-cards">
            {[
              ["视频码流", data.rtsp],
              ["链路抖动", data.ping],
              ["交换机端口", data.port],
            ].map(([k, v]) => (
              <article key={k}>
                <h3>{k}</h3>
                <p>{presentedText(v)}</p>
              </article>
            ))}
          </div>
          <p className="overview-bar">{data.conclusion}</p>
        </>
      )}
    </details>
  );
}
