import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import type { Graph } from "./fabricView";
import { useEffect, useMemo, useRef, useState } from "react";
import { message, native, request } from "./api";
import { Card, Field, Notice, useJob } from "./ui";
import type { Native } from "./types";
import { parseDxf } from "./dxf";
import MapBoard from "./MapBoard";
import { backgroundSize, createMapPng, labelOf, states } from "./mapView";
import type { AssetState, MapData, Pin, Point } from "./mapView";
import "./sitemap.css";

type Page = { revision: string; map: MapData; devices: AssetState[] };
type Status = Pick<Page, "revision" | "devices">;
type Picker = Native & {
  capturePhoto(): string | void;
  pickPhoto(): string | void;
  pickDxf(): string | void;
  resumeFieldPick?(): void;
  pauseFieldPick?(): void;
  exportPng(data: string, name: string): string;
};
const empty: MapData = { photo: "", pins: [] };
function canonicalIp(raw: string): string {
  const text = raw.trim();
  if (text.includes(":")) {
    try {
      const host = new URL("http://[" + text + "]").hostname.slice(1, -1);
      if (host && host !== "::" && !host.startsWith("ff")) return host;
    } catch {
      /* Invalid IPv6 address. */
    }
  } else {
    const parts = text.split(".");
    if (
      parts.length === 4 &&
      parts.every((s) => /^(0|[1-9][0-9]{0,2})$/.test(s) && Number(s) < 256) &&
      (Number(parts[0]) < 224 || Number(parts[0]) > 239) &&
      text !== "0.0.0.0"
    )
      return text;
  }
  throw Error("请填写有效的单播设备 IP。");
}

export default function SiteMap({masked,siteId,onTopology}: {masked:boolean;siteId?:string;onTopology?:(ip:string)=>void}) {
  const [doc, setDoc] = useState<MapData>(empty),
    [devices, setDevices] = useState<AssetState[]>([]);
  const [stage, setStage] = useState<"loading" | "saved" | "saving" | "error">(
    "loading",
  );
  const [problem, setProblem] = useState(""),
    [notice, setNotice] = useState("");
  const [ready, setReady] = useState(false),
    [reloading, setReloading] = useState(false);
  const [selected, setSelected] = useState(""),
    [ip, setIp] = useState(""),
    [label, setLabel] = useState(""),
    [placing, setPlacing] = useState(false);
  const [replace, setReplace] = useState<MapData | null>(null),
    [deleting, setDeleting] = useState("");
  const [image, setImage] = useState<{
    url: string;
    el: HTMLImageElement;
  } | null>(null);
  const book = useRef({
    revision: "",
    map: empty,
    edit: 0,
    saved: 0,
    writing: false,
    loading: false,
    epoch: 0,
  });
  const mounted = useRef(true),
    maskRef = useRef(masked);
  maskRef.current = masked;
  const job = useJob();
  const boardStart = useRef<HTMLDivElement>(null),
    formStart = useRef<HTMLHeadingElement>(null);
  const assetIndex = useMemo(
    () => new Map(devices.map((d) => [d.ip, d] as const)),
    [devices],
  );
  const photo = image?.url === doc.photo ? image.el : null;
  const source = useMemo(
    () => backgroundSize(doc, photo),
    [doc.photo, doc.cad, photo],
  );
  const hasBase = Boolean(doc.photo || doc.cad);

  const [graph,setGraph]=useState<Graph|null>(null);
  const [overlay,setOverlay]=useState(false);
  useEffect(()=>{
    let current=true;
    if(siteId) request<{graph:Graph}>("fabric/state",{siteId}).then(data=>{if(current)setGraph(data.graph);},()=>{});
    return ()=>{current=false;};
  },[siteId]);
  const nodes=graph?.nodes||{};
  const graphByIP=new Map(Object.keys(nodes).map(key=>nodes[key]).filter(n=>n.ip).map(n=>[n.ip,n]));
  const linkedDevices=new Map(devices.map(d=>[d.ip,{ip:d.ip,label:d.label}]));
  for(const [address,n] of graphByIP) if(!linkedDevices.has(address)) linkedDevices.set(address,{ip:address,label:n.label});
  const pinIPs=new Set(doc.pins.map(p=>p.ip));
  const links:Array<[string,string]>=[];
  if(overlay&&graph) for(const pin of doc.pins) {
    const seen=new Set<string>();
    let parent=graphByIP.get(pin.ip)?.parent;
    while(parent&&!seen.has(parent)) {
      seen.add(parent);
      const n=graph.nodes[parent];
      if(!n)break;
      if(n.ip!==pin.ip&&pinIPs.has(n.ip)){links.push([pin.ip,n.ip]);break;}
      parent=n.parent;
    }
  }
  function resetForm() {
    setSelected("");
    setIp("");
    setLabel("");
    setPlacing(false);
    setDeleting("");
  }
  async function load() {
    const b = book.current;
    if (b.writing || b.loading) return;
    b.loading = true;
    const epoch = ++b.epoch;
    setReloading(false);
    setStage("loading");
    setProblem("");
    try {
      const data = await request<Page>("map");
      if (!mounted.current || epoch !== b.epoch) return;
      b.map = {
        ...data.map,
        photo: data.map.photo || "",
        pins: data.map.pins || [],
      };
      b.revision = data.revision;
      b.edit = 0;
      b.saved = 0;
      setDoc(b.map);
      setDevices(data.devices || []);
      setReady(true);
      setStage("saved");
      setNotice("");
      setReplace(null);
      resetForm();
    } catch (e) {
      if (mounted.current) {
        setStage("error");
        setProblem(message(e));
      }
    } finally {
      b.loading = false;
    }
  }
  async function flush() {
    const b = book.current;
    if (b.writing || b.loading || b.edit === b.saved || !b.revision) return;
    b.writing = true;
    setStage("saving");
    setProblem("");
    try {
      // Keep at most one revision in flight. Changes made while saving are sent next.
      while (b.saved < b.edit) {
        const serial = b.edit;
        const res = await request<Page>("map", {
          revision: b.revision,
          map: b.map,
        });
        b.revision = res.revision;
        b.saved = serial;
        if (mounted.current) setDevices(res.devices || []);
      }
      if (mounted.current) setStage("saved");
    } catch (e) {
      if (mounted.current) {
        setStage("error");
        setProblem(message(e));
      }
    } finally {
      b.writing = false;
    }
  }
  function edit(next: MapData) {
    if (!book.current.revision || book.current.loading || maskRef.current)
      return;
    book.current.map = next;
    book.current.edit++;
    setDoc(next);
    void flush();
  }
  async function refreshStatus(probe = false) {
    const b = book.current;
    if (b.loading || !b.revision) return;
    const revision = b.revision;
    const result = probe
      ? await request<Status>("map/probe", { revision })
      : await request<Status>("map/status");
    if (!mounted.current || b.revision !== revision || b.loading || b.writing)
      return;
    if (result.revision !== revision) {
      if (b.edit === b.saved) await load();
      else {
        setProblem("现场图已在其他位置更新。草稿已保留，可重新读取。");
        setStage("error");
      }
    } else setDevices(result.devices || []);
  }
  useEffect(() => {
    mounted.current = true;
    void load();
    let pending = false;
    const timer = window.setInterval(() => {
      if (document.hidden || pending) return;
      pending = true;
      void refreshStatus()
        .catch(() => {})
        .then(() => {
          pending = false;
        });
    }, 15000);
    return () => {
      mounted.current = false;
      window.clearInterval(timer);
    };
  }, []);
  const receive = useRef((next: MapData, warnings: string[]) => {});
  receive.current = (next, warnings) => {
    if (maskRef.current) {
      setNotice("请关闭外发打码后选择底图。");
      return;
    }
    setProblem("");
    setNotice(warnings.join(" "));
    if (book.current.map.pins.length) {
      setReplace(next);
      return;
    }
    edit(next);
    resetForm();
  };
  useEffect(() => {
    if (!ready || masked) return;
    const fail = (e: unknown) => setProblem(message(e));
    const photo = (e: Event) => {
      try {
        const url = (e as CustomEvent).detail;
        if (
          typeof url !== "string" ||
          url.length > 5592500 ||
          !/^data:image\/(jpeg|png);base64,/.test(url)
        )
          throw Error("图片格式无效或超过 4 MiB。");
        receive.current({ photo: url, pins: [] }, []);
      } catch (err) {
        fail(err);
      }
    };
    const cad = (e: Event) => {
      try {
        const result = parseDxf((e as CustomEvent).detail);
        receive.current(
          { photo: "", cad: result.drawing, pins: [] },
          result.warnings,
        );
      } catch (err) {
        fail(err);
      }
    };
    const cancel = () => setNotice("已取消选择底图。");
    window.addEventListener("netpulse-base-photo", photo);
    window.addEventListener("netpulse-dxf", cad);
    window.addEventListener("netpulse-pick-cancel", cancel);
    window.NetPulseNative && (native() as Picker).resumeFieldPick?.();
    return () => {
      window.removeEventListener("netpulse-base-photo", photo);
      window.removeEventListener("netpulse-dxf", cad);
      window.removeEventListener("netpulse-pick-cancel", cancel);
      window.NetPulseNative && (native() as Picker).pauseFieldPick?.();
    };
  }, [ready, masked]);
  useEffect(() => {
    let active = true;
    if (!doc.photo) {
      setImage(null);
      return;
    }
    const el = new Image();
    el.onload = () => {
      if (active) setImage({ url: doc.photo, el });
    };
    el.onerror = () => {
      if (active) setProblem("底图解码失败，请重新选择图片。");
    };
    el.src = doc.photo;
    return () => {
      active = false;
      el.onload = null;
      el.onerror = null;
    };
  }, [doc.photo]);
  useEffect(() => {
    if (masked) {
      setPlacing(false);
      setReplace(null);
      setDeleting("");
      setReloading(false);
    }
  }, [masked]);
  function pick(method: "capturePhoto" | "pickPhoto" | "pickDxf") {
    try {
      const raw = (native() as Picker)[method]();
      if (typeof raw === "string" && raw) {
        const result = JSON.parse(raw);
        if (result.error) throw Error(result.error);
      }
    } catch (e) {
      setProblem(message(e));
    }
  }
  function select(pin: Pin) {
    setSelected(pin.ip);
    setIp(pin.ip);
    setLabel(pin.label);
    setDeleting("");
    setPlacing(false);
  }
  function validate() {
    const value = canonicalIp(ip);
    if (new Blob([label.trim()]).size > 160)
      throw Error("名称超过 160 个 UTF-8 字节，请缩短。");
    if (book.current.map.pins.some((p) => p.ip !== selected && p.ip === value))
      throw Error("图上已有该设备。");
    if (!selected && book.current.map.pins.length >= 64)
      throw Error("每张图最多 64 个标点。");
    return { ip: value, label: label.trim() };
  }
  function saveLabel() {
    try {
      const identity = validate();
      if (!selected) {
        setPlacing(true);
        boardStart.current?.scrollIntoView();
        setNotice("请在图上轻点设备所在的位置。");
        setProblem("");
        return;
      }
      const m = book.current.map;
      edit({
        ...m,
        pins: m.pins.map((p) =>
          p.ip === selected ? { ...p, ...identity } : p,
        ),
      });
      setSelected(identity.ip);
      setPlacing(false);
      setProblem("");
    } catch (e) {
      setProblem(message(e));
    }
  }
  function place(p: Point) {
    try {
      const identity = validate(),
        m = book.current.map;
      const pin = { ...identity, ...p };
      edit({ ...m, pins: [...m.pins, pin] });
      select(pin);
      setNotice("");
      setProblem("");
    } catch (e) {
      setProblem(message(e));
    }
  }
  function movePin(target: string, p: Point) {
    const m = book.current.map;
    edit({
      ...m,
      pins: m.pins.map((pin) => (pin.ip === target ? { ...pin, ...p } : pin)),
    });
  }
  function exportPng() {
    try {
      if (doc.photo && !photo) throw Error("请等待底图加载后再导出。");
      const url = createMapPng(doc, assetIndex, photo, source, maskRef.current);
      const reply = JSON.parse(
        (native() as Picker).exportPng(url, "现场巡检-" + Date.now() + ".png"),
      );
      if (!reply.ok) throw Error(reply.error || "无法打开保存窗口。");
      setNotice("请在系统窗口选择巡检 PNG 的保存位置。");
    } catch (e) {
      setProblem(message(e));
    }
  }
  return (
    <Card title="现场底图与标点">
      {!masked && (
        <div className="map-actions">
          <button
            disabled={!ready || stage === "loading"}
            onClick={() => pick("capturePhoto")}
          >
            拍照作底图
          </button>
          <button
            disabled={!ready || stage === "loading"}
            onClick={() => pick("pickPhoto")}
          >
            相册选图
          </button>
          <button
            disabled={!ready || stage === "loading"}
            onClick={() => pick("pickDxf")}
          >
            打开 DXF
          </button>
        </div>
      )}
      {replace && !masked && (
        <div className="notice" role="alert">
          <p>现有 {doc.pins.length} 个标点。换底图后如何处理？</p>
          <div className="map-actions">
            <button
              onClick={() => {
                edit({ ...replace, pins: doc.pins });
                setReplace(null);
                resetForm();
              }}
            >
              保留位置并替换
            </button>
            <button
              onClick={() => {
                edit(replace);
                setReplace(null);
                resetForm();
              }}
            >
              清除标点并替换
            </button>
            <button onClick={() => setReplace(null)}>取消</button>
          </div>
        </div>
      )}
      {hasBase ? (
        <>
          <div ref={boardStart}>
            {!masked&&<label className="check"><input type="checkbox" checked={overlay} onChange={e=>setOverlay(e.target.checked)} />在平面图叠加拓扑连线</label>}
            {!masked&&selected&&onTopology&&<button disabled={!graphByIP.has(selected)} onClick={()=>onTopology(selected)}>在拓扑定位当前标点</button>}
            {placing && !masked && (
              <p role="status">请在图上轻点设备所在的位置。</p>
            )}
            <MapBoard
              map={doc}
              links={links}
              devices={assetIndex}
              image={photo}
              source={source}
              masked={masked}
              selected={selected}
              placing={placing}
              onPlace={place}
              onSelect={(target) => {
                const pin = book.current.map.pins.find((p) => p.ip === target);
                if (pin) select(pin);
              }}
              onMove={movePin}
            />
          </div>
          <p className="map-status">
            {masked
              ? "外发打码已隐藏底图、地址和名称。"
              : "单指平移，双指缩放。拖动编号可调整标点。"}{" "}
            · 在线{" "}
            {
              doc.pins.filter((p) => assetIndex.get(p.ip)?.state === "online")
                .length
            }{" "}
            / {doc.pins.length}
          </p>
          <div className="map-actions">
            <button onClick={exportPng} disabled={Boolean(doc.photo && !photo)}>
              导出{masked ? "打码" : ""}巡检 PNG
            </button>
            <button
              disabled={job.busy || stage !== "saved" || !doc.pins.length}
              onClick={() => void job.run(() => refreshStatus(true))}
            >
              {job.busy ? "正在检测…" : "检测已保存标点"}
            </button>
          </div>
          {doc.pins.map((p, i) => {
            const device = assetIndex.get(p.ip),
              state = device?.state || "unknown";
            return (
              <div className="map-row" key={p.ip}>
                <span className={"map-dot " + state} />
                <b>
                  {masked
                    ? labelOf(p, i, true)
                    : i + 1 + " · " + labelOf(p, i, false)}
                </b>{" "}
                · {state === "offline" ? "离线 / 未响应" : states[state]}
                {!masked && (
                  <>
                    <small>
                      {p.label ? p.ip + " · " : ""}
                      {device?.seen
                        ? "最近观测 " + device.seen
                        : "暂无观测时间"}
                    </small>
                    <div className="map-actions">
                      <button
                        onClick={() => {
                          select(p);
                          formStart.current?.scrollIntoView();
                        }}
                      >
                        编辑标点 {i + 1}
                      </button>
                      <button onClick={() => setDeleting(p.ip)}>
                        删除标点 {i + 1}
                      </button>
                    </div>
                    {deleting === p.ip && (
                      <div className="map-actions">
                        <button
                          onClick={() => {
                            edit({
                              ...doc,
                              pins: doc.pins.filter((pin) => pin.ip !== p.ip),
                            });
                            resetForm();
                          }}
                        >
                          确认删除
                        </button>
                        <button onClick={() => setDeleting("")}>保留</button>
                      </div>
                    )}
                  </>
                )}
              </div>
            );
          })}
          {!masked && (
            <>
              <h3 ref={formStart}>{selected ? "编辑标点" : "添加标点"}</h3>
              {!!linkedDevices.size && (
                <Field label="从现场设备选择">
                  <select
                    value={linkedDevices.has(ip) ? ip : ""}
                    onChange={(e) => {
                      const d = linkedDevices.get(e.target.value);
                      if (d) {
                        setIp(d.ip);
                        setLabel(d.label || "");
                        setPlacing(false);
                      }
                    }}
                  >
                    <option value="">选择设备或手填 IP</option>
                    {Array.from(linkedDevices.values()).map((d) => (
                      <option key={d.ip} value={d.ip}>
                        {d.label ? d.label + " · " : ""}
                        {d.ip}
                      </option>
                    ))}
                  </select>
                </Field>
              )}
              <Field label="设备 IP">
                <input
                  {...networkTextInput}
                  autoComplete="off"
                  value={ip}
                  onChange={(e) => {
                    setIp(normalizeNetworkInput(e.target.value));
                    setPlacing(false);
                  }}
                />
              </Field>
              <Field label="标点名称">
                <input
                  maxLength={96}
                  value={label}
                  onChange={(e) => {
                    setLabel(e.target.value);
                    setPlacing(false);
                  }}
                />
              </Field>
              <div className="map-actions">
                <button
                  disabled={
                    stage === "loading" ||
                    placing ||
                    !ip ||
                    Boolean(doc.photo && !photo)
                  }
                  onClick={saveLabel}
                >
                  {selected ? "保存标点名称和 IP" : "在图上放置"}
                </button>
                {(selected || placing) && (
                  <button
                    onClick={() => {
                      resetForm();
                      setNotice("");
                    }}
                  >
                    {selected ? "新建标点" : "取消放置"}
                  </button>
                )}
              </div>
            </>
          )}
        </>
      ) : (
        <Notice>{ready ? "尚未设置现场底图。" : "正在读取现场图…"}</Notice>
      )}
      <div className="map-actions">
        <small role="status">
          {stage === "saving"
            ? "正在保存…"
            : stage === "saved"
              ? "已同步到当前现场"
              : stage === "error" && book.current.edit !== book.current.saved
                ? "草稿尚未保存"
                : ""}
        </small>
        {stage === "error" && (
          <>
            <button
              onClick={() =>
                book.current.edit !== book.current.saved
                  ? void flush()
                  : void load()
              }
            >
              重试
            </button>
            {ready && (
              <button
                onClick={() => {
                  if (book.current.edit !== book.current.saved)
                    setReloading(true);
                  else void load();
                }}
              >
                重新读取现场图
              </button>
            )}
          </>
        )}
      </div>
      {reloading && (
        <div className="notice">
          <p>重新读取会放弃当前草稿。</p>
          <div className="map-actions">
            <button onClick={() => void load()}>放弃草稿并读取</button>
            <button onClick={() => setReloading(false)}>保留草稿</button>
          </div>
        </div>
      )}
      <Notice>
        {problem || job.error
          ? masked
            ? "操作未完成，请退出外发模式查看详情。"
            : problem || job.error
          : masked
            ? ""
            : notice}
      </Notice>
    </Card>
  );
}
