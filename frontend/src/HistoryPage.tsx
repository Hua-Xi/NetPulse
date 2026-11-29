import { Icon } from "./Icon";
import type { Workbench } from "./useWorkbench";
import { date, stateNames } from "./format";
import { Empty } from "./ProbeWidgets";
export function HistoryPage({ model }: { model: Workbench }) {
  const { history, historyBusy, loadHistory, mode } = model;
  return (
    <>
      {mode === "history" && (
        <section className="panel history-panel">
          <div className="panel-topline">
            <div className="panel-title">
              <Icon name="history" size={18} /> 本地会话{" "}
              <span className="count-chip">{history.length}</span>
            </div>
            <span className="subtle">点击记录查看详细结果</span>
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
                    onClick={() => void loadHistory(h.id)}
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
            {!history.length && (
              <Empty
                icon="folder"
                title={historyBusy ? "正在读取历史…" : "暂无探测历史"}
                text="完成或停止探测后，会话将自动保存在本机。"
              />
            )}
          </div>
        </section>
      )}
    </>
  );
}
