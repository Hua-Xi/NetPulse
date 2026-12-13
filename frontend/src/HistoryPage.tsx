import { Icon } from "./Icon";
import type { Workbench } from "./useWorkbench";
import { date, stateNames } from "./format";
import { Empty } from "./ProbeWidgets";
export function HistoryPage({ model }: { model: Workbench }) {
  const { history, historyBusy, historyError, loadHistory, mode } = model;
  const loading = historyBusy && !history.length;
  return (
    <>
      {mode === "history" && (
        <section className="panel history-panel">
          <div className="panel-topline">
            <div className="panel-title">
              <Icon name="history" size={18} /> 本地会话{" "}
              <span className="count-chip">{historyError || loading ? "—" : history.length}</span>
            </div>
            {history.length > 0 && <span className="subtle">{historyBusy ? "正在打开记录…" : "点 IP 复制地址，点「查看」回看详情"}</span>}
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>目标</th>
                  <th>类型</th>
                  <th>开始时间</th>
                  <th>结束时间</th>
                  <th>状态</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {history.map((h) => (
                  <tr
                    key={h.id}
                    className="clickable"
                    onClick={() => !historyBusy && void loadHistory(h.id)}
                  >
                    <td className="mono">{h.target}</td>
                    <td>
                      <span className="protocol-chip">
                        {h.kind.toUpperCase()}
                      </span>
                    </td>
                    <td className="dim">{date(h.startedAt)}</td>
                    <td className="dim">{date(h.finishedAt)}</td>
                    <td>
                      <span className="state-pill">
                        {stateNames[h.state] || h.state}
                      </span>
                    </td>
                    <td>
                      <button className="text-button" disabled={historyBusy}>
                        查看 →
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {historyError ? (
              <div role="alert">
                <Empty
                  icon="info"
                  title="读取探测历史失败"
                  text={historyError + "。请点击上方「刷新」重试，离场前请另存本次报告。"}
                />
              </div>
            ) : !history.length && (
              <Empty
                icon="folder"
                title={loading ? "正在读取历史…" : "暂无探测历史"}
                text={loading ? "正在核对本机记录。" : "完成或停止探测后，会话将自动保存在本机。"}
              />
            )}
          </div>
        </section>
      )}
    </>
  );
}
