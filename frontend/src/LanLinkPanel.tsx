import "./transfer.css";
import { useEffect, useState } from "react";
import { BranchTrees, SavePhotoMap } from "../wailsjs/go/main/App";
import { topology } from "../wailsjs/go/models";
import { readDrawing } from "./CadFloor";
import { useDecision } from "./Dialog";
import { useOptions } from "./FieldPages";
import { QR } from "./FieldKit";

type Kind = "site" | "playbook" | "dxf";
type Session = {
  origin: string;
  pin: string;
  until: string;
  peer: string;
  published: Kind[] | null;
  recovery?: {
    kind: "xml" | "qr";
    vendor: string;
    vendorLabel?: string;
    ip?: string;
    serial?: string;
  }[];
  probe: boolean;
};
type LinkView = {
  session?: Session;
  received: { kind: Kind; size: number; at: string }[] | null;
};
type LinkAPI = {
  StartLANLink(
    index: number,
    prefix: string,
    allowProbe: boolean,
  ): Promise<void>;
  StopLANLink(): Promise<void>;
  RevokeRecoveryLANLink(): Promise<void>;
  ReadLANLinkFloor(): Promise<string>;
  LANLinkStatus(): Promise<LinkView>;
  PublishLANLink(kind: Kind, tree: string): Promise<string>;
  AcceptLANLink(kind: Kind): Promise<string>;
};
const labels: Record<Kind, string> = {
  site: "当前现场包",
  playbook: "排障树",
  dxf: "DXF 底图",
};

import DesktopDrop from "./DesktopDrop";
export function LanLinkPanel({sync,onSync,...props}:{sync:boolean;onSync:(value:boolean)=>void;masked?:boolean;initialTree?:string}){
 return <><div className="transfer-tabs"><button className="btn button secondary" aria-pressed={!sync} onClick={()=>onSync(false)}>局域网快传（传文字/文件）</button><button className="btn button secondary" aria-pressed={sync} onClick={()=>onSync(true)}>同步现场包与图纸</button></div>{sync?<SyncPanel {...props}/>:props.masked?<p>关闭外发打码后可查看和发送材料。</p>:<DesktopDrop/>}</>
}
function SyncPanel({ masked = false, initialTree = "" }: { masked?: boolean; initialTree?: string }) {
  const api = window.go?.main?.App as unknown as LinkAPI | undefined;
  const { o, error } = useOptions();
  const ask = useDecision();
  const [choice, setChoice] = useState("");
  const [probe, setProbe] = useState(false);
  const [view, setView] = useState<LinkView>();
  const [trees, setTrees] = useState<string[]>([]);
  const [tree, setTree] = useState(initialTree);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState("");
  const session = view?.session;
  const options = (o?.adapters || []).flatMap((n) =>
    (n.prefixes || [])
      .filter((p) => {
        const [address, bits] = p.split("/");
        return (
          +bits >= 16 &&
          +bits <= 30 &&
          /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(address)
        );
      })
      .map((p) => ({
        id: n.index + " " + p,
        index: n.index,
        prefix: p,
        label: n.name + " · " + p,
      })),
  );
  const nic = options.find((n) => n.id === choice) || options[0];
  useEffect(() => {
    if (!api) return;
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const reply = await api!.LANLinkStatus();
        if (live) setView(reply);
      } catch (e) {
        if (live) setNote(String(e));
      } finally {
        if (live) timer = setTimeout(poll, 2000);
      }
    }
    void poll();
    BranchTrees()
      .then((list) => {
        if (live) setTrees((list || []).map((t) => t.name));
      })
      .catch((e) => {
        if (live) setNote(String(e));
      });
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [api]);
  async function run(fn: () => Promise<string | void>) {
    setBusy(true);
    setNote("");
    try {
      const msg = await fn();
      if (msg) setNote(msg);
      if (api) setView(await api.LANLinkStatus());
    } catch (e) {
      setNote(String(e));
    } finally {
      setBusy(false);
    }
  }
  function share(kind: Kind) {
    void run(async () => {
      const name = await api!.PublishLANLink(kind, tree || trees[0] || "");
      if (name) return "已共享" + labels[kind] + "，手机现在可取回。";
    });
  }
  async function accept(kind: Kind) {
    const wording =
      kind === "site"
        ? "将手机发来的现场包导入为一个新现场？"
        : kind === "playbook"
          ? "将收到的排障树加入当前现场？"
          : "选择收到的 DXF 底图的保存位置？";
    if (!(await ask(wording))) return;
    void run(async () => {
      const name = await api!.AcceptLANLink(kind);
      if (name) return (kind === "dxf" ? "已保存 " : "已导入 ") + name;
    });
  }
  function applyDrawing() {
    void run(async () => {
      const raw = atob(await api!.ReadLANLinkFloor());
      const data = Uint8Array.from(raw, (c) => c.charCodeAt(0));
      const drawing = await readDrawing(new File([data], "手机底图.dxf"));
      if (!(await ask("将收到的 DXF 设为当前现场底图，并清除原底图上的标点？")))
        return;
      await SavePhotoMap(
        new topology.Map({ photo: "", pins: [], cad: drawing }),
      );
      return "当前现场已使用收到的 DXF 底图。";
    });
  }
  return (
    <section className="panel">
      <h2>手机直连</h2>
      {masked ? (
        <p>关闭隐私遮挡后可查看地址、配对码和现场资料。</p>
      ) : (
        <>
          {session ? (
            <>
              <QR
                label="现场资料直连配对二维码"
                url={session.origin + "/handset/#" + session.pin}
              />
              <p>
                手机相机扫码可打开直连页。NetPulse Mobile 1.2.1
                请在「跨端直传」填写 <strong>{session.origin}</strong>，配对码{" "}
                <strong>{session.pin}</strong>。
              </p>
              <p>
                {session.peer ? "已配对 " + session.peer : "等待手机配对"} ·{" "}
                {new Date(session.until).toLocaleTimeString()} 到期
              </p>
              <div className="actions">
                <button disabled={busy} onClick={() => share("site")}>
                  共享当前现场包
                </button>
                <label>
                  排障树{" "}
                  <select
                    aria-label="要共享的排障树"
                    value={tree || trees[0] || ""}
                    onChange={(e) => setTree(e.target.value)}
                  >
                    {trees.map((t) => (
                      <option key={t}>{t}</option>
                    ))}
                  </select>
                </label>
                <button
                  disabled={busy || !trees.includes(tree || trees[0])}
                  onClick={() => share("playbook")}
                >
                  共享所选排障树
                </button>
                <button disabled={busy} onClick={() => share("dxf")}>
                  选择并共享 DXF
                </button>
              </div>
              {!!session.recovery?.length && (
                <div>
                  <h3>此工程宝可下载的找回材料</h3>
                  <ul>
                    {session.recovery.map((f) => (
                      <li key={f.kind}>
                        {f.vendorLabel || f.vendor} ·{" "}
                        {f.kind === "xml" ? "原厂 XML" : "找回二维码"} · 关联 IP{" "}
                        {f.ip || "未提供"} · 序列号 {f.serial || "未提供"}
                      </li>
                    ))}
                  </ul>
                  <button
                    disabled={busy}
                    onClick={() => void run(() => api!.RevokeRecoveryLANLink())}
                  >
                    撤销找回材料共享
                  </button>
                </div>
              )}
              {!!session.published?.length && (
                <p>
                  手机可取回{" "}
                  {session.published.map((k) => labels[k]).join("、")}
                </p>
              )}
            </>
          ) : (
            <>
              <p>
                选择与手机同网段的网卡。资料通过现场局域网 HTTP
                明文传输，配对开放 15 分钟。
              </p>
              <label>
                直连网卡{" "}
                <select
                  value={nic?.id || ""}
                  onChange={(e) => setChoice(e.target.value)}
                >
                  {options.length ? (
                    options.map((n) => (
                      <option key={n.id} value={n.id}>
                        {n.label}
                      </option>
                    ))
                  ) : (
                    <option value="">未找到已连接的私网 IPv4 网卡</option>
                  )}
                </select>
              </label>
              <label className="check">
                <input
                  type="checkbox"
                  checked={probe}
                  onChange={(e) => setProbe(e.target.checked)}
                />{" "}
                允许已配对手机观测此网卡的 DHCP 与二层流量
              </label>
              <button
                className="lanlink-pair-start"
                disabled={!api || !nic || busy}
                onClick={() =>
                  void run(() =>
                    api!.StartLANLink(nic.index, nic.prefix, probe),
                  )
                }
              >
                开始配对
              </button>
            </>
          )}
          {!!view?.received?.length && (
            <div>
              <h3>手机收件箱</h3>
              {view.received.map((d) => (
                <p key={d.kind}>
                  {labels[d.kind]} · {Math.ceil(d.size / 1024)} KiB ·{" "}
                  {new Date(d.at).toLocaleString()}{" "}
                  <button
                    disabled={!api || busy}
                    onClick={() => void accept(d.kind)}
                  >
                    {d.kind === "site"
                      ? "导入为新现场"
                      : d.kind === "playbook"
                        ? "导入排障树"
                        : "保存底图"}
                  </button>{" "}
                  {d.kind === "dxf" && (
                    <button disabled={!api || busy} onClick={applyDrawing}>
                      设为当前底图
                    </button>
                  )}
                </p>
              ))}
            </div>
          )}
        </>
      )}
      {session && (
        <button
          disabled={busy}
          onClick={() => void run(() => api!.StopLANLink())}
        >
          结束直连
        </button>
      )}
      {(note || error) && (
        <p role="status">
          {masked
            ? "操作状态已更新，关闭隐私遮挡后可查看详情。"
            : note || error}
        </p>
      )}
    </section>
  );
}
