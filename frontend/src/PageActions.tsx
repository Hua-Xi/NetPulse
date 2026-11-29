import type { Mode } from "./types";
import { Icon } from "./Icon";
import type { Workbench } from "./useWorkbench";
import { api } from "./format";

export function PageActions({ model }: { model: Workbench }) {
  const {
    envBusy,
    environment,
    exportFormat,
    exportSession,
    history,
    historyBusy,
    matching,
    mode,
    refreshEnv,
    refreshHistory,
    setExportFormat,
  } = model;
  return (
    <>
      {!(["matrix", "topology", "baseline", "toolbox"] as Mode[]).includes(
        mode,
      ) &&
        mode !== "monitor" &&
        mode !== "netcard" &&
        mode !== "scanner" && (
          <div className="heading-action">
            {mode !== "environment" && mode !== "history" ? (
              <div className="export-controls">
                <select
                  aria-label="导出格式"
                  value={exportFormat}
                  onChange={(e) =>
                    setExportFormat(e.target.value as typeof exportFormat)
                  }
                >
                  <option value="csv">CSV</option>
                  <option value="json">JSON</option>
                  <option value="html">HTML</option>
                </select>
                <button
                  className="button secondary"
                  disabled={!matching || !api}
                  onClick={() => void exportSession(matching)}
                >
                  <Icon name="arrow" size={16} />
                  导出报告
                </button>
              </div>
            ) : (
              <button
                className="button secondary"
                disabled={!api || envBusy || historyBusy}
                onClick={() =>
                  void (mode === "environment"
                    ? refreshEnv()
                    : refreshHistory())
                }
              >
                <Icon name="refresh" size={16} />
                {envBusy || historyBusy ? "正在刷新…" : "刷新"}
              </button>
            )}
          </div>
        )}
    </>
  );
}
