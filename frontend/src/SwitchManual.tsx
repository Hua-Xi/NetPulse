import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";

export const vendors = [
  ["huawei", "华为 VRP"],
  ["h3c", "H3C Comware"],
  ["ruijie", "锐捷 RGOS"],
  ["cisco", "Cisco IOS"],
  ["tplink", "TP-Link 商用"],
  ["zte", "中兴 ZXR10"],
];
type Identity = { vendor: string; family: string; model: string };

export function SwitchManual({
  identity,
  online,
  identify,
  backup,
}: {
  identity?: Identity;
  online: boolean;
  identify: () => void;
  backup: (vendor: string) => void;
}) {
  const [brand, setBrand] = useState("huawei");
  const [query, setQuery] = useState("");
  const [model, setModel] = useState("");
  const [page, setPage] = useState("commands");
  const [entries, setEntries] = useState<
    Awaited<ReturnType<typeof api.SwitchManual>>
  >([]);
  const [files, setFiles] = useState<
    Awaited<ReturnType<typeof api.SwitchManualFiles>>
  >([]);
  const [guide, setGuide] =
    useState<Awaited<ReturnType<typeof api.SwitchRecoveryGuide>>>();
  const [message, setMessage] = useState("");
  useEffect(() => {
    if (identity?.vendor) setBrand(identity.vendor);
    if (identity) setModel(identity.model || "");
  }, [identity]);
  useEffect(() => {
    let current = true;
    setMessage("");
    if (page === "commands") {
      api
        .SwitchManual(brand, query)
        .then((v) => {
          if (current) setEntries(v || []);
        })
        .catch((e) => {
          if (current) setMessage(String(e));
        });
    } else if (page === "files") {
      api
        .SwitchManualFiles(model)
        .then((v) => {
          if (current) setFiles(v || []);
        })
        .catch((e) => {
          if (current) setMessage(String(e));
        });
    } else {
      setGuide(undefined);
      api
        .SwitchRecoveryGuide(brand)
        .then((v) => {
          if (current) setGuide(v);
        })
        .catch((e) => {
          if (current) setMessage(String(e));
        });
    }
    return () => {
      current = false;
    };
  }, [page, brand, query, model]);
  return (
    <aside className="switch-reference" aria-label="交换机离线手册">
      <header>
        <h3>交换机手册</h3>
        {online && (
          <button type="button" onClick={identify}>
            重新认型号
          </button>
        )}
      </header>
      {identity && (
        <p role="status">
          {[identity.family, identity.model].filter(Boolean).join(" · ") ||
            "没认出型号，可按铭牌选厂商。"}
        </p>
      )}
      <label>
        手册厂商
        <select value={brand} onChange={(e) => setBrand(e.target.value)}>
          {vendors.map(([id, title]) => (
            <option key={id} value={id}>
              {title}
            </option>
          ))}
        </select>
      </label>
      <div className="rel-tabs">
        {[
          ["commands", "查命令"],
          ["files", "本地手册"],
          ["rescue", "配置保全"],
        ].map(([id, title]) => (
          <button
            key={id}
            aria-pressed={page === id}
            onClick={() => setPage(id)}
          >
            {title}
          </button>
        ))}
      </div>
      {page === "commands" && (
        <>
          <label>
            查命令或用途
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="例如 VLAN、错包、光衰"
            />
          </label>
          <div className="manual-entries">
            {entries.map((v) => (
              <details key={v.id}>
                <summary>{v.title}</summary>
                <pre>{v.commands.join("\n")}</pre>
                <p>{v.notes}</p>
                <button
                  onClick={() =>
                    void navigator.clipboard
                      .writeText(v.commands.join("\n"))
                      .then(() => setMessage("已复制命令"))
                      .catch(() => setMessage("复制失败"))
                  }
                >
                  复制命令
                </button>
              </details>
            ))}
            {!entries.length && <p>没有匹配的条目，试试厂商名或命令关键字。</p>}
          </div>
        </>
      )}
      {page === "files" && (
        <>
          <label>
            铭牌型号
            <input
              value={model}
              onChange={(e) => setModel(e.target.value)}
              placeholder="例如 S5735"
            />
          </label>
          <p>
            把官方 PDF、Markdown 或 TXT 放进程序或数据目录下的 manuals 文件夹。
          </p>
          {files.length ? (
            files.map((f) => (
              <button
                key={f.root + ":" + f.name}
                onClick={() =>
                  void api
                    .OpenSwitchManual(f.root, f.name)
                    .catch((e) => setMessage(String(e)))
                }
              >
                {f.name}
              </button>
            ))
          ) : (
            <p>没有找到匹配的本地文件。</p>
          )}
        </>
      )}
      {page === "rescue" && guide && (
        <>
          <p className="v050-warning">{guide.warning}</p>
          <ol>
            {guide.steps?.map((s, i) => (
              <li key={i}>{s}</li>
            ))}
          </ol>
          {/^https:\/\//.test(guide.supportUrl) && (
            <a href={guide.supportUrl} target="_blank" rel="noreferrer">
              查看厂商支持说明
            </a>
          )}
          {online && guide.backupCommand && (
            <button onClick={() => backup(brand)}>备份当前运行配置</button>
          )}
        </>
      )}
      {message && <p role="status">{message}</p>}
    </aside>
  );
}
