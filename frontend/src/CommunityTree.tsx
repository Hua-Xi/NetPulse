/// <reference types="vite/client" />
import { AskAIButton } from "./aiHandoff";
import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { BranchEditor } from "./BranchEditor";
import { useDecision } from "./Dialog";
import { TreeMap } from "./TreeMap";
import { presentedText } from "./sharePrivacy";

// Keep copy/edit behavior aligned with the backend's embedded example directory.
const builtinCount = Object.keys(import.meta.glob("../../playbooks/*.netpulse-playbook.json")).length;
type Tree = Awaited<ReturnType<typeof api.BranchTrees>>[number];

type Visit = {
  id: string;
  title: string;
  at: string;
  status: string;
  evidence: string;
  target: string;
  index: number;
};
const statusText: Record<string, string> = {
  green: "通过",
  yellow: "留意",
  red: "异常",
  choice: "现场观察",
  ending: "结论",
};

export function CommunityTree({
  target,
  index,
  openLink,
  initialTree = "",
  awaitingAdapter = false,
}: {
  target: string;
  index: number;
  initialTree?: string;
  awaitingAdapter?: boolean;
  openLink?: (name: string) => void;
}) {
  const ask = useDecision();
  const [editing, edit] = useState<"new" | "copy" | null>(null);
  const [trees, setTrees] = useState<Tree[]>([]);
  const listRead = useRef(0);
  const requestedName = useRef(initialTree);
  const [listStatus, setListStatus] = useState("正在从本机读取排障树…");
  const [selected, select] = useState("");
  const [history, setHistory] = useState<Visit[]>([]);
  const [current, setCurrent] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const token = useRef(0),
    running = useRef(false);
  const session = useRef({target,index,scopes:new Set<string>()});
  const tree = trees.find((t) => t.name === selected);
  const node = tree?.nodes.find((n) => n.id === current);
  async function readTrees(preferred: string) {
    requestedName.current = preferred;
    const generation = ++listRead.current;
    setListStatus("正在从本机读取排障树…");
    try {
      const list = await api.BranchTrees() || [];
      if (generation !== listRead.current) return;
      setTrees(list);
      setListStatus("");
      const name = preferred || list[0]?.name || "";
      const exists = list.some(t => t.name === name);
      select(exists ? name : "");
      if (preferred && !exists) setMessage("未找到指定剧本，请从列表中重新选择。");
    } catch (e) {
      if (generation === listRead.current) setListStatus("无法读取本机排障树，请重试。" + String(e));
    }
  }
  useEffect(() => {
    void readTrees(initialTree);
    return () => {
      ++listRead.current;
      ++token.current;
      if (running.current)
        void api.StopFieldAudit("branch-playbook").catch(() => {});
    };
  }, [initialTree]);
  function reset(name: string) {
    ++token.current;
    select(name);
    setCurrent("");
    setHistory([]);
    setMessage("");
  }
  async function stop() {
    ++token.current;
    try {
      await api.StopFieldAudit("branch-playbook");
      setMessage("已停止，点已走过的节点可以重测。");
    } catch (e) {
      setMessage(String(e));
    } finally {
      running.current = false;
      setBusy(false);
    }
  }
  async function walk(first: string, prior: Visit[], resume=false) {
    if (!tree || awaitingAdapter || running.current) return;
    const generation = ++token.current;
    running.current = true;
    setBusy(true);
    setMessage("");
    let id = first;
    try {
      if(!resume){
        const scopes=new Set<string>(), seen=new Set<string>(), pending=[first];
        while(pending.length){
          const id=pending.pop()!;
          if(seen.has(id))continue;
          seen.add(id);
          const card=tree.nodes.find(n=>n.id===id);
          if(!card)continue;
          const scope=card.params?.target||target;
          if(card.action==="scan"&&scope.includes("/"))scopes.add(scope);
          for(const edge of [...(card.routes||[]),...(card.choices||[])])pending.push(edge.next);
        }
        if(scopes.size&&!await ask("这段排查可能扫描以下网段："+[...scopes].join("、")+"。确认范围并开始？"))return;
        if(generation!==token.current)return;
        session.current={target,index,scopes};
      }
      const input=session.current;
      setHistory(prior);
      // All edges are validated as an acyclic graph before the backend returns it.
      for (let i = 0; i < tree.nodes.length; i++) {
        const step = tree.nodes.find((n) => n.id === id);
        if (!step) throw Error("找不到下一步，请重新导入剧本");
        setCurrent(id);
        if (step.type === "choice") break;
        const at = new Date().toISOString();
        if (step.type === "ending") {
          setHistory([
            ...prior,
            {
              id,
              title: step.title,
              at,
              target:input.target,
              index:input.index,
              status: "ending",
              evidence: (step.steps || []).join("；"),
            },
          ]);
          break;
        }
        const scope = step.params?.target || input.target;
        const obs =
          step.action === "scan" && scope.includes("/")
            ? await api.RunScopedBranchProbe(tree.name, id, input.target, input.index, input.scopes.has(scope))
            : await api.RunBranchProbe(tree.name, id, input.target, input.index);
        if (generation !== token.current) return;
        prior = [
          ...prior,
          {
            id,
            title: step.title,
            at,
            target: scope,
            index:input.index,
            status: obs.status,
            evidence: obs.evidence,
          },
        ];
        setHistory(prior);
        id = obs.next;
      }
    } catch (e) {
      if (generation === token.current) setMessage(String(e));
    } finally {
      if (generation === token.current) {
        running.current = false;
        setBusy(false);
      }
    }
  }
  async function importTree() {
    try {
      const result = await api.ImportBranchFiles();
      const names = result.names || [], issues = result.issues || [];
      if (!names.length && !issues.length) return;
      if (names.length) { reset(""); void readTrees(names[0]); }
      setMessage(["已导入 "+names.length+" 个剧本。", ...issues].join("\n"));
    } catch (e) {
      setMessage(String(e));
    }
  }
  async function saveEvidence() {
    try {
      await api.ExportBranchEvidence(
        JSON.stringify(
          {
            name: presentedText(selected),
            path: history.map((v) => ({
              ...v,
              target: presentedText(v.target),
              title: presentedText(v.title),
              evidence: presentedText(v.evidence),
            })),
          },
          null,
          2,
        ),
      );
    } catch (e) {
      setMessage(String(e));
    }
  }
  if (editing) {
    return (
      <section className="community-tree" aria-label="编辑排障树">
        <BranchEditor
          key={editing + selected}
          source={editing === "copy" ? tree : undefined}
          builtin={trees.slice(0, builtinCount).some((t) => t.name === selected)}
          target={target}
          index={index}
          onClose={() => edit(null)}
          onSaved={async (name) => {
            reset("");
            edit(null);
            setMessage("排障树已保存。");
            await readTrees(name);
          }}
        />
      </section>
    );
  }
  return (
    <section className="community-tree" aria-label="分支排障树">
      <h3>选症状，自动往下查</h3>
      {listStatus && <div>
        <span role="status">{listStatus}</span>{" "}
        <button onClick={() => void readTrees(requestedName.current)}>重新读取剧本</button>
      </div>}
      <label>
        选择排障树
        <select
          disabled={busy}
          value={selected}
          onChange={(e) => reset(e.target.value)}
        >
          {!selected && <option value="">请选择排障树</option>}
          {trees.map((t) => (
            <option key={t.name}>{t.name}</option>
          ))}
        </select>
      </label>
      <div className="tree-actions">
        <button
          className="primary"
          disabled={busy || !tree || awaitingAdapter}
          onClick={() => tree && void walk(tree.start, [])}
        >
          开始自动排查
        </button>
        {busy && <button onClick={() => void stop()}>停止检查</button>}
        <button disabled={busy} onClick={() => edit("new")}>
          新建排障树
        </button>
        <button disabled={!tree || busy} onClick={() => edit("copy")}>
          编辑剧本
        </button>
        <button disabled={busy} onClick={() => void importTree()}>
          批量导入 JSON / ZIP
        </button>
        <button
          disabled={!tree || busy}
          onClick={() =>
            api.ExportBranchTree(selected).catch((e) => setMessage(String(e)))
          }
        >
          导出剧本
        </button>
        {openLink && <button disabled={!tree || busy} onClick={() => openLink(selected)}>
          通过手机直连共享剧本
        </button>}
        <button
          disabled={!history.length || busy}
          onClick={() => void saveEvidence()}
        >
          导出路径与实测记录
        </button>
      </div>
      {tree && (
        <TreeMap
          tree={tree}
          current={current}
          visited={history.map((v) => v.id)}
          busy={busy}
          onRewind={(id) =>
            void walk(
              id,
              history.slice(
                0,
                history.findIndex((v) => v.id === id),
              ),
            )
          }
        />
      )}
      {node?.type === "choice" && !busy && (
        <fieldset>
          <legend>{node.title}</legend>
          <p>{node.instructions}</p>
          <div className="tree-actions">
            {node.choices?.map((c) => (
              <button
                key={c.label}
                onClick={() =>
                  void walk(c.next, [
                    ...history,
                    {
                      id: node.id,
                      title: node.title,
                      target:session.current.target,
                      index:session.current.index,
                      at: new Date().toISOString(),
                      status: "choice",
                      evidence: c.label,
                    },
                  ],true)
                }
              >
                {c.label}
              </button>
            ))}
          </div>
        </fieldset>
      )}
      {node?.type === "ending" && (
        <section className="branch-ending">
          <strong>✓ {node.title}</strong>
          <ol>
            {node.steps?.map((s, i) => (
              <li key={i}>{s}</li>
            ))}
          </ol>
          <button onClick={() => void saveEvidence()}>保存本次排查记录</button>
        </section>
      )}
      {!!history.length && <AskAIButton moduleName="分支排障树"
        summaryText={history.map(v=>statusText[v.status]+" · "+v.title+" · "+v.evidence).join("\n")}
        privateValues={history.map(v=>v.target||"")}/>}
      {busy && node && <p role="status">正在查 · {node.title}</p>}
      {history.length > 0 && (
        <ol className="tree-evidence">
          {history.map((v) => (
            <li key={v.id}>
              <b>
                {statusText[v.status]} · {v.title}
              </b>
              <div>{presentedText(v.evidence)}</div>
            </li>
          ))}
        </ol>
      )}
      {message && <p role="status" style={{whiteSpace:"pre-line"}}>{message}</p>}
    </section>
  );
}
