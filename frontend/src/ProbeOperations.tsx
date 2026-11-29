import { Icon } from "./Icon";
import type { Workbench } from "./useWorkbench";
import { date, api } from "./format";
import { Operations } from "./Operations";
export function ProbeOperations({ model }: { model: Workbench }) {
  const {
    viewed,
    history,
    matching,
    mode,
    notify,
    prefill,
    running,
    selected,
    session,
    setOperationCommand,
    setSelected,
    setSession,
    stop,
  } = model;
  return (
    <>
      {(mode === "sweep" || mode === "mtu" || mode === "size") && (
        <>
          <Operations
            prefill={prefill}
            mode={mode}
            api={api}
            session={viewed}
            running={!!running}
            onStart={async (id) => {
              if (api) {
                setSelected(undefined);
                setSession(await api.GetSession(id));
              }
            }}
            onStop={() => void stop()}
            onNotice={notify}
            onCommand={setOperationCommand}
          />
          {selected && matching && (
            <div className="history-view-banner">
              <Icon name="history" size={15} />
              <span>正在回看历史 · {date(matching.startedAt)}</span>
              <button
                className="text-button"
                onClick={() => setSelected(undefined)}
              >
                返回当前会话
              </button>
            </div>
          )}
        </>
      )}
    </>
  );
}
