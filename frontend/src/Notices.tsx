import { PhysicalSource } from "./TargetControls";
import { Icon } from "./Icon";
import type { Workbench } from "./useWorkbench";
import { api } from "./format";

export function Notices({ model }: { model: Workbench }) {
  const { matching, notice, setNotice } = model;
  return (
    <>
      {!api && (
        <div className="banner warning">
          <Icon name="info" size={17} />
          <span>
            未连接桌面后端。请通过 NetPulse 桌面程序打开此界面，开始真实探测。
          </span>
        </div>
      )}
      {model.historyError && ["home","ping","mtr","sweep","mtu","size"].includes(model.mode) && (
        <div className="banner warning" role="status">
          <Icon name="info" size={17} />
          <span>探测历史暂时读不到，请另存重要报告。{model.historyError}</span>
          <button className="text-button" onClick={() => void model.refreshHistory()}>重读历史</button>
        </div>
      )}
      {notice && (
        <div
          className={`banner ${notice.error ? "warning" : "success"}`}
          role="status"
        >
          <Icon name="info" size={17} />
          <span>{notice.text}</span>
          <button
            className="icon-button"
            aria-label="关闭提示"
            onClick={() => setNotice(undefined)}
          >
            <Icon name="close" size={16} />
          </button>
        </div>
      )}
      {matching?.storageWarning && (
        <div className="banner warning">
          <Icon name="info" size={17} />
          <span>{matching.storageWarning}</span>
        </div>
      )}
      {matching?.truncated && (
        <div className="banner warning">
          <Icon name="info" size={17} />
          <span>
            当前会话已超过保留上限，界面与报告仅包含最近保留的采样；累计统计仍以会话实际计数为准。
          </span>
        </div>
      )}
      <PhysicalSource model={model} />
    </>
  );
}
