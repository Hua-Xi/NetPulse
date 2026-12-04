import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { switchcli } from "../wailsjs/go/models";
import { FieldBox, TaskButtons, useFieldTask } from "./field080";
import { presentedText } from "./sharePrivacy";
export function TracePanel() {
  const [target, T] = useState(""),
    j = useFieldTask<Awaited<ReturnType<typeof api.TraceMAC>>>("mactrace"),
    r = j.result;
  return (
    <FieldBox title="MAC 物理口溯源">
      <p>
        先在本现场的交换机端口体检里保存只读 SNMP 凭据，再输入终端 IP 或
        MAC。没有邻居信息的链路会保留为候选。
      </p>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void j.run(() => api.TraceMAC(target.trim()));
        }}
      >
        <label>
          终端 IP 或 MAC
          <input required value={target} onChange={(e) => T(e.target.value)} />
        </label>
        <TaskButtons title="追到交换机端口" {...j} job="mactrace" />
      </form>
      {r && (
        <>
          <p>
            <strong>{presentedText(r.conclusion)}</strong>
          </p>
          <ol className="path080">
            {r.hops?.map((h, i) => (
              <li key={i}>
                {presentedText(h.name || h.switch)} · {presentedText(h.switch)}{" "}
                · {h.port} · {h.role} · 学到 {h.count} 个 MAC
              </li>
            ))}
          </ol>
          {r.notes?.map((s, i) => (
            <p key={i}>{presentedText(s)}</p>
          ))}
        </>
      )}
    </FieldBox>
  );
}
type Link = {
  left: string;
  leftPort: string;
  right: string;
  rightPort: string;
};
const blank: Link = { left: "", leftPort: "", right: "", rightPort: "" };
export function AuditPanel() {
  const [files, F] = useState<File[]>([]),
    [backups, B] = useState<Awaited<ReturnType<typeof api.ConfigBackups>>>([]),
    [ids, I] = useState<string[]>([]),
    [links, L] = useState<Link[]>([]),
    [msg, M] = useState("");
  const j = useFieldTask<Awaited<ReturnType<typeof api.AuditSwitchConfigs>>>();
  const names = [
    ...files.map((f) => f.name),
    ...backups.filter((v) => ids.includes(v.id)).map((v) => v.device),
  ];
  async function audit() {
    if (names.length > 8 || new Set(names).size !== names.length)
      throw Error("最多选八台，设备名称需唯一；同一台交换机只选一份配置。");
    if(files.reduce((n,f)=>n+f.size,0)>8*1024*1024) throw Error("所选配置合计最多 8 MiB");
    const input = await Promise.all(
      files.map(
        async (f) =>
          new switchcli.ConfigInput({ name: f.name, text: await f.text() }),
      ),
    );
    return api.AuditSwitchConfigs(
      ids,
      input,
      links.map((l) => new switchcli.TrunkLink(l)),
    );
  }
  return (
    <FieldBox title="交换机配置排雷">
      <p>
        在本机读配置，标出要复核的行。要比对 Trunk
        和双上联，请填入现场实际相连的两端接口。
      </p>
      <label>
        导入配置（.cfg / .txt）
        <input
          type="file"
          multiple
          accept=".cfg,.txt"
          onChange={(e) => {
            const selected = Array.from(e.target.files || []);
            if (
              selected.length > 8 ||
              selected.some(
                (f) =>
                  !/\.(cfg|txt)$/i.test(f.name) || f.size > 2 * 1024 * 1024,
              )
            ) {
              M("最多 8 份 .cfg / .txt，每份不超过 2 MiB");
              e.target.value = "";
              F([]);
            } else {
              F(selected);
              M("");
            }
          }}
        />
      </label>
      <button
        type="button"
        onClick={() =>
          void api
            .ConfigBackups()
            .then((v) => {
              B(v || []);
              M(v?.length ? "" : "本项目还没有加密快照");
            })
            .catch((e) => M(String(e)))
        }
      >
        选择项目配置快照
      </button>
      {backups.map((b) => (
        <label key={b.id}>
          <input
            type="checkbox"
            checked={ids.includes(b.id)}
            onChange={(e) =>
              I(
                e.target.checked
                  ? [...ids, b.id]
                  : ids.filter((x) => x !== b.id),
              )
            }
          />
          {presentedText(b.device)} · {new Date(b.at).toLocaleString()}
        </label>
      ))}
      <div>
        <button
          disabled={names.length < 2 || links.length >= 32}
          onClick={() =>
            L([...links, { ...blank, left: names[0], right: names[1] }])
          }
        >
          添加实际互联接口
        </button>
      </div>
      {links.map((l, i) => {
        function change(k: keyof Link, v: string) {
          L(links.map((r, n) => (n === i ? { ...r, [k]: v } : r)));
        }
        return (
          <div className="controls080" key={i}>
            {(["left", "right"] as const).map((side, n) => (
              <label key={side}>
                {n ? "对端" : "本端"}设备 / 接口
                <select
                  aria-label={n ? "对端设备" : "本端设备"}
                  value={l[side]}
                  onChange={(e) => change(side, e.target.value)}
                >
                  {names.map((v, k) => (
                    <option key={k} value={v}>
                      {presentedText(v)}
                    </option>
                  ))}
                </select>
                <input
                  aria-label={n ? "对端接口" : "本端接口"}
                  placeholder="配置中的完整接口名"
                  value={l[n ? "rightPort" : "leftPort"]}
                  onChange={(e) =>
                    change(n ? "rightPort" : "leftPort", e.target.value)
                  }
                />
              </label>
            ))}
            <button onClick={() => L(links.filter((_, k) => i !== k))}>
              移除此连接
            </button>
          </div>
        );
      })}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void j.run(audit);
        }}
      >
        <button className="primary" disabled={j.busy || !names.length}>
          检查所选配置
        </button>
      </form>
      <p role="status">{msg || j.error}</p>
      {j.result &&
        (j.result.length ? (
          <table>
            <thead>
              <tr>
                <th>位置</th>
                <th>发现</th>
                <th>怎么核对</th>
              </tr>
            </thead>
            <tbody>
              {j.result.map((v, i) => (
                <tr key={i}>
                  <td>
                    {presentedText(v.device)} {v.port}{" "}
                    {v.line ? "· 第 " + v.line + " 行" : ""}
                  </td>
                  <td
                    className={
                      v.level === "danger"
                        ? "bad"
                        : v.level === "warning"
                          ? "warn"
                          : ""
                    }
                  >
                    {v.title}
                  </td>
                  <td>{presentedText(v.action)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p>这几项规则没有发现问题。</p>
        ))}
    </FieldBox>
  );
}
export type LogTranslations = ReadonlyMap<string, {title:string; action:string}>;
export function LogHelper({ lines, onTranslations }: {
  lines: string[];
  onTranslations?: (rows?: LogTranslations) => void;
}) {
  const [on, S] = useState(false),
    [rows, R] = useState<{ index: number; title: string; action: string }[]>(
      [],
    ),
    [msg, M] = useState("");
  const ref = useRef(lines);
  ref.current = lines;
  useEffect(() => {
    if (!on) return;
    let alive = true,
      t = 0,
      last = "";
    async function translate() {
      const original = ref.current.slice(-40);
      const sample = original.map(line => line.slice(0,1800));
      const key = JSON.stringify(original);
      try {
        if (key !== last) {
          const result = await api.TranslateSwitchLines(sample);
          if (alive) {
            const matches = result.flatMap((r, i) => r.matched ? [{
              line: original[i], index: sample.length - i, title:r.title, action:r.action,
            }] : []);
            if (onTranslations) {
              onTranslations(new Map(matches.map(row => [row.line,row])));
            } else {
              R(matches);
            }
            M("");
            last = key;
          }
        }
      } catch (e) {
        if (alive) M(String(e));
      } finally {
        if (alive) t = window.setTimeout(translate, 750);
      }
    }
    void translate();
    return () => {
      alive = false;
      clearTimeout(t);
    };
  }, [on,onTranslations]);
  return (
    <div className="field080">
      <label>
        <input
          type="checkbox"
          checked={on}
          onChange={e => {
            const enabled = e.currentTarget.checked;
            S(enabled);
            onTranslations?.(enabled ? new Map() : undefined);
          }}
        />
        英文日志人话翻译
      </label>
      {on && (
        <div className="log-lines">
          {msg && <p role="alert">{msg}</p>}
          {!onTranslations && (rows.length ? (
            rows
              .slice()
              .reverse()
              .map((r) => (
                <p key={r.index}>
                  倒数第 {r.index} 行 · <strong>{r.title}</strong> — {r.action}
                </p>
              ))
          ) : (
            <small>最近 40 行暂未命中离线词典。</small>
          ))}
        </div>
      )}
    </div>
  );
}
