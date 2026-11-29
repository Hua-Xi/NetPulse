import type { Environment } from "./types";
import { Icon } from "./Icon";
import { Empty } from "./ProbeWidgets";
import { time } from "./format";
export function EnvironmentView({
  environment: e,
  loading,
}: {
  environment?: Environment;
  loading: boolean;
}) {
  return (
    <>
      <div className="env-summary">
        <section className="panel env-overview">
          <span className="overview-icon">
            <Icon name="shield" size={32} />
          </span>
          <div>
            <span className="eyebrow">LOCAL ENVIRONMENT</span>
            <h2>
              {loading
                ? "正在检查本机环境…"
                : e
                  ? "基础能力检查完成"
                  : "等待桌面环境检查"}
            </h2>
            <p>
              {e
                ? `${e.hostname} · ${e.os} / ${e.arch} · ${e.admin ? "管理员权限" : "普通用户权限"}`
                : "连接桌面后端后即可查看真实环境信息。"}
            </p>
          </div>
          <span className="check-time">{e ? time(e.checkedAt) : "—"}</span>
        </section>
      </div>
      <div className="capability-grid">
        {(
          [
            { key: "icmp", label: "原生 ICMP", icon: "pulse" },
            { key: "tcp", label: "TCP 连接", icon: "network" },
            { key: "http", label: "HTTP / HTTPS", icon: "bolt" },
            { key: "mtr", label: "MTR 路由", icon: "route" },
          ] as const
        ).map((c) => (
          <section className="panel capability-card" key={c.key}>
            <Icon name={c.icon} size={22} />
            <div>
              <strong>{c.label}</strong>
              <span className={e?.capabilities?.[c.key] ? "text-green" : "dim"}>
                {e
                  ? e.capabilities?.[c.key]
                    ? "可用"
                    : "当前不可用"
                  : "待检查"}
              </span>
            </div>
            <span
              className={`status-dot ${e?.capabilities?.[c.key] ? "green" : "muted"}`}
            />
          </section>
        ))}
      </div>
      <section className="panel checks-panel">
        <div className="panel-topline">
          <div className="panel-title">能力与依赖</div>
          <span className="subtle">可选组件缺失时自动降级</span>
        </div>
        {(e?.checks || []).map((c, i) => (
          <div className="check-row" key={i}>
            <span className={`check-state ${c.status}`}>
              <Icon name={c.status === "ok" ? "check" : "info"} size={16} />
            </span>
            <strong>{c.name}</strong>
            <span>{c.detail}</span>
            <span className={`check-badge ${c.status}`}>
              {c.status === "ok"
                ? "就绪"
                : c.status === "warn"
                  ? "提示"
                  : "信息"}
            </span>
          </div>
        ))}
        {!e && (
          <Empty
            icon="shield"
            title="暂无环境结果"
            text="体检只读取本机信息，不会更改网络配置。"
          />
        )}
      </section>
      <section className="panel interfaces-panel">
        <div className="panel-topline">
          <div className="panel-title">
            本机网络接口{" "}
            <span className="count-chip">{e?.interfaces?.length || 0}</span>
          </div>
          <span className="subtle">只读展示</span>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>接口</th>
                <th>IP 地址</th>
                <th>MAC 地址</th>
                <th>默认网关</th>
                <th>链路速率</th>
                <th>MTU</th>
                <th>状态</th>
              </tr>
            </thead>
            <tbody>
              {(e?.interfaces || []).map((n) => (
                <tr key={n.index}>
                  <td>
                    <strong>{n.name}</strong>
                    <small className="interface-index">接口 #{n.index}</small>
                  </td>
                  <td className="mono">
                    {(n.addresses || []).map((a, i) => (
                      <div key={i}>{a}</div>
                    ))}
                  </td>
                  <td className="mono dim">{n.mac || "—"}</td>
                  <td className="mono dim">
                    {n.gateways?.length
                      ? n.gateways.map((g, i) => <div key={i}>{g}</div>)
                      : "—"}
                  </td>
                  <td className="mono dim">
                    {n.linkSpeedMbps ? `${n.linkSpeedMbps} Mbps` : "未知"}
                  </td>
                  <td className="mono dim">{n.mtu}</td>
                  <td>
                    <span className={`result-status ${n.up ? "good" : "dim"}`}>
                      <span className="status-dot" />
                      {n.up ? "已启用" : "未启用"}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!e?.interfaces?.length && (
            <Empty
              icon="network"
              title="暂无网卡信息"
              text="连接桌面环境后自动读取本机接口。"
            />
          )}
        </div>
      </section>
      {e && (
        <div className="data-location">
          <Icon name="folder" size={16} />
          <span>本地数据目录</span>
          <code>{e.dataDir || "—"}</code>
        </div>
      )}
    </>
  );
}
