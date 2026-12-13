import { DeviceIdentity } from "./DeviceIdentity";
import {useDecision} from "./Dialog";
import { useCallback, useEffect, useRef, useState } from "react";
import { errorText, readLocal } from "./format";
import { fieldAPI } from "./FieldPages";
type Asset = Awaited<
  ReturnType<NonNullable<typeof fieldAPI>["InventoryList"]>
>[number];
type Plan = Awaited<
  ReturnType<NonNullable<typeof fieldAPI>["InspectionPlans"]>
>[number];
type Diff = Awaited<ReturnType<NonNullable<typeof fieldAPI>["InventoryDiff"]>>;
type Log = Awaited<
  ReturnType<NonNullable<typeof fieldAPI>["InspectionLogs"]>
>[number];
const empty: Plan = {
  name: "",
  targets: "",
  ports: "",
  minutes: 30,
  preset: "hosts",
  enabled: true,
};
export function DiffView({ v }: { v?: Diff }) {
  const [page, set] = useState(0);
  useEffect(() => set(0), [v]);
  if (!v) return null;
  const changes = v.changes || [];
  return (
    <div>
      {!v.after ? (
        <p>暂无扫描记录。</p>
      ) : (
        <p>
          {new Date(v.at).toLocaleString()} ·{" "}
          {v.before ? changes.length + " 项变更" : "暂无可比记录，请设置信任基线或选择两次历史扫描"}
        </p>
      )}
      {changes.slice(page * 50, page * 50 + 50).map((c, i) => (
        <div key={i} className={c.alert ? "asset-note" : "subtle"}>
          <strong>
            {c.kind} · {c.ip}
          </strong>
          　{c.detail}
        </div>
      ))}
      {changes.length > 50 && (
        <div>
          <button disabled={!page} onClick={() => set(page - 1)}>
            上一页
          </button>{" "}
          {page + 1} / {Math.ceil(changes.length / 50)}{" "}
          <button
            disabled={(page + 1) * 50 >= changes.length}
            onClick={() => set(page + 1)}
          >
            下一页
          </button>
        </div>
      )}
    </div>
  );
}
export function InventoryPage({
  history,
  refreshScans,
  current,
  command,
}: {
  history: { id: string; time: string; source: string }[];
  current: string;
  refreshScans: () => Promise<boolean>;
  command: (s: string) => void;
}) {
 const ask=useDecision();
  const [assets, list] = useState<Asset[]>([]),
    [draft, edit] = useState<Asset>(),
    [q, search] = useState(""),
    [plans, plansSet] = useState<Plan[]>([]),
    [plan, form] = useState<Plan>(empty),
    [logs, logSet] = useState<Log[]>([]),
    [msg, say] = useState(""),
    [before, setBefore] = useState(""),
    [after, setAfter] = useState(current),
    [diff, setDiff] = useState<Diff>(),
    [page, setPage] = useState(0),
    [busy, working] = useState(false);
  const [reading, setReading] = useState(true);
  const [readErrors, setReadErrors] = useState({assets:"", plans:"", logs:""});
  const [diffError, setDiffError] = useState("");
  const revision = useRef(0);
  const refresh = useCallback(async () => {
    if (!fieldAPI) { setReading(false); return false; }
    const token = ++revision.current;
    setReading(true);
    setDiff(undefined);
    setDiffError("");
    const [a, p, l, scans] = await Promise.allSettled([
      readLocal(fieldAPI.InventoryList()),
      readLocal(fieldAPI.InspectionPlans()),
      readLocal(fieldAPI.InspectionLogs()),
      refreshScans(),
    ]);
    if (token !== revision.current) return false;
    // A missing inspection log must not erase a successful asset read.
    function apply<T>(r: PromiseSettledResult<T[]>, set: (v:T[]) => void) {
      if (r.status === "fulfilled" && Array.isArray(r.value)) {
        set(r.value);
        return "";
      }
      set([]);
      return r.status === "rejected" ? errorText(r.reason) : "本机记录格式不完整";
    }
    const errors = { assets:apply(a, list), plans:apply(p, plansSet), logs:apply(l, logSet) };
    setReadErrors(errors);
    setReading(false);
    setPage(0);
    return !errors.assets && !errors.plans && !errors.logs && scans.status === "fulfilled" && scans.value;
  }, [refreshScans]);
  useEffect(() => {
    void refresh();
    command("netpulse-cli inventory -view assets");
    return () => { revision.current++; };
  }, [refresh, command]);
  useEffect(() => {
    let live = true;
    setDiff(undefined);
    setDiffError("");
    if (!fieldAPI || reading) return;
    void readLocal(fieldAPI.InventoryDiff(before, after))
      .then((v) => {
        if (live) setDiff(v);
      })
      .catch((e) => {
        if (live) setDiffError("扫描差异暂时无法读取。" + errorText(e));
      });
    return () => { live = false; };
  }, [before, after, reading, logs]);
  async function act(f: () => Promise<unknown>) {
    if (!fieldAPI || busy || reading) return;
    working(true);
    say("");
    try {
      await f();
      say(await refresh() ? "已更新" : "更改已保存，但部分记录未能重新读取。请刷新台账与日志，无需重复保存。");
    } catch (e) {
      say("更改未能确认，请刷新后核对。" + errorText(e));
    } finally {
      working(false);
    }
  }
  const rows = assets.filter((a) =>
    (
      a.name +
      " " +
      a.area +
      " " +
      a.tags +
      " " +
      a.last.address +
      " " +
      a.last.mac
    )
      .toLowerCase()
      .includes(q.toLowerCase()),
  );
  const options = history.map((h) => (
    <option key={h.id} value={h.id}>
      {new Date(h.time).toLocaleString()} · {h.source} · {h.id.slice(-5)}
    </option>
  ));
  return (
    <div className="alpha-stack">
      <div className="alpha-controls">
        <label>
          筛选资产
          <input
            value={q}
            placeholder="地址、备注、分组或标签"
            onChange={(e) => {
              search(e.target.value);
              setPage(0);
            }}
          />
        </label>
        <button disabled={busy || reading || !fieldAPI} onClick={() => {say(""); void refresh();}}>
          {reading ? "正在读取…" : "刷新台账与日志"}
        </button>
      </div>
      {msg && <p role="status" className="asset-note">{msg}</p>}
      {!reading && readErrors.assets && <p role="alert">资产台账未能读取。{readErrors.assets}</p>}
      <div className="table-scroll">
        <table>
          <thead>
            <tr>
              <th>资产 / 地址</th>
              <th>备注与分组</th>
              <th>标签 / 基线</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {!reading && rows.slice(page * 50, page * 50 + 50).map((a) => (
              <tr key={a.key}>
                <td>
                  {a.last.address}
                  <DeviceIdentity device={a.last}/>
                  <div>
                    {a.last.vendor} {a.last.name}
                  </div>
                </td>
                <td>
                  {a.name} {a.area}
                </td>
                <td>
                  {a.tags} {a.trusted ? "已信任" : ""}
                </td>
                <td>
                  <button onClick={() => edit({ ...a })}>编辑</button>{a.last.mac&&<button onClick={()=>window.dispatchEvent(new CustomEvent("netpulse:select-wol",{detail:a.last.mac}))}>选中唤醒</button>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!reading && !readErrors.assets && !rows.length && (
        <p className="subtle">
          {q ? "未找到符合筛选条件的资产。请修改或清空筛选。" : "从扫描结果或工程宝发现结果归档后，设备会出现在这里。"}
        </p>
      )}
      {!reading && rows.length > 50 && (
        <div>
          <button disabled={!page} onClick={() => setPage(page - 1)}>
            上一页
          </button>{" "}
          {page + 1}{" "}
          <button
            disabled={(page + 1) * 50 >= rows.length}
            onClick={() => setPage(page + 1)}
          >
            下一页
          </button>
        </div>
      )}
      {draft && (
        <fieldset disabled={reading || !!readErrors.assets || busy}>
          <legend>编辑 {draft.last.address || draft.last.mac}</legend>
          <div className="alpha-controls">
            {(["name", "area", "tags"] as const).map((k, i) => (
              <label key={k}>
                {["备注名", "区域分组", "标签"][i]}
                <input
                  value={draft[k]}
                  onChange={(e) => edit({ ...draft, [k]: e.target.value })}
                />
              </label>
            ))}
            <label>
              <input
                type="checkbox"
                checked={draft.trusted}
                onChange={(e) => edit({ ...draft, trusted: e.target.checked })}
              />
              信任基线
            </label>
          </div>
          <div className="alpha-controls">
            <button
              disabled={busy}
              onClick={() =>
                void act(async () => {
                  await fieldAPI!.InventoryEdit({
                    ...draft,
                    rebaseline: false,
                  });
                  edit(undefined);
                })
              }
            >
              保存资产
            </button>
            {draft.trusted && (
              <button
                disabled={busy}
                onClick={() =>
                  void act(async () => {
                    await fieldAPI!.InventoryEdit({
                      ...draft,
                      rebaseline: true,
                    });
                    edit(undefined);
                  })
                }
              >
                用最新归档更新基线
              </button>
            )}
            <button onClick={() => edit(undefined)}>取消</button>
            <button
              disabled={busy}
              onClick={async () => {
                if (await ask("从资产台账移除此设备？扫描历史仍可查看。"))
                  void act(async () => {
                    await fieldAPI!.InventoryDelete(draft.key);
                    edit(undefined);
                  });
              }}
            >
              从台账移除
            </button>
          </div>
        </fieldset>
      )}
      <h3>扫描差异</h3>
      <div className="alpha-controls">
        <label>
          对照
          <select value={before} onChange={(e) => setBefore(e.target.value)}>
            <option value="">自动匹配的上一次</option>
            <option value="trusted">信任基线</option>
            {options}
          </select>
        </label>
        <label>
          本次
          <select value={after} onChange={(e) => setAfter(e.target.value)}>
            <option value="">最近扫描</option>
            {options}
          </select>
        </label>
      </div>
      {diffError ? <p role="alert">{diffError}</p> : <DiffView v={diff} />}
      <h3>定时巡检</h3>
      <p className="subtle">
        桌面软件运行期间执行。每个计划检查预先选定的内网目标，同一时间只运行一项巡检。
      </p>
      {!reading && readErrors.plans && <p role="alert">巡检计划未能读取。{readErrors.plans}</p>}
      {!reading && plans.map((p) => (
        <div className="alpha-controls" key={p.name}>
          <strong>{p.name}</strong>
          <span>
            {p.minutes} 分钟 · {p.enabled ? "已启用" : "已停用"}
          </span>
          <button onClick={() => form({ ...p })}>编辑计划</button>
          <button
            disabled={busy}
            onClick={() =>
              void act(() =>
                fieldAPI!.SaveInspection({ ...p, enabled: !p.enabled }),
              )
            }
          >
            {p.enabled ? "停用" : "启用"}
          </button>
          <button
            disabled={busy}
            onClick={async () => {
              if (await ask("删除巡检计划 " + p.name + "？"))
                void act(() => fieldAPI!.DeleteInspection(p.name));
            }}
          >
            删除计划
          </button>
        </div>
      ))}
      <div className="alpha-controls">
        <label>
          计划名
          <input
            value={plan.name}
            onChange={(e) => form({ ...plan, name: e.target.value })}
          />
        </label>
        <label>
          周期
          <select
            value={plan.minutes}
            onChange={(e) => form({ ...plan, minutes: +e.target.value })}
          >
            {[15, 30, 60].map((n) => (
              <option key={n} value={n}>
                {n} 分钟
              </option>
            ))}
          </select>
        </label>
        <label>
          巡检预设
          <select
            value={plan.preset}
            onChange={(e) =>
              form({ ...plan, preset: e.target.value, ports: "" })
            }
          >
            <option value="hosts">主机发现</option>
            <option value="camera">安防运维</option>
            <option value="top100">Top 100</option>
          </select>
        </label>
      </div>
      <label className="alpha-block">
        巡检内网目标
        <textarea
          rows={2}
          value={plan.targets}
          onChange={(e) => form({ ...plan, targets: e.target.value })}
        />
      </label>
      {plan.preset !== "hosts" && (
        <label>
          自选端口
          <input
            value={plan.ports}
            onChange={(e) => form({ ...plan, ports: e.target.value })}
          />
        </label>
      )}
      <button
        disabled={busy || reading || !!readErrors.plans || !plan.name || !plan.targets}
        onClick={() =>
          void act(async () => {
            await fieldAPI!.SaveInspection(plan);
            form(empty);
          })
        }
      >
        保存巡检计划
      </button>
      <h3>巡检日志</h3>
      {reading ? <p role="status">正在读取巡检日志…</p> : readErrors.logs ? (
        <p role="alert">巡检日志未能读取。{readErrors.logs}</p>
      ) : logs.length ? (
        logs.map((l, i) => (
          <div key={i}>
            {new Date(l.at).toLocaleString()} · {l.plan} · {l.message}{" "}
            {l.report && (
              <button
                onClick={() => {
                  setBefore("");
                  setAfter(l.report);
                }}
              >
                查看差异
              </button>
            )}
          </div>
        ))
      ) : (
        <p className="subtle">尚无巡检记录。</p>
      )}

    </div>
  );
}
