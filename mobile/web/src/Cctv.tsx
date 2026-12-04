import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import LiveVideo from "./LiveVideo";
import OccupancyCheck from "./OccupancyCheck";
import CameraReboot from "./CameraReboot";
import { NVRStreams, type StreamSummary } from "./NVRStreams";
import { sampleCandidate, recordMedia } from "./scanObservation";
import {CameraFields,recoveryNetworkKey} from "./CameraRecovery";
import {deviceKey,hasIPConflict,ambiguousIdentity} from "./deviceIdentity";
import CameraReuse from "./CameraReuse";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import Confirmation from "./Confirmation";
import { SlidersHorizontal } from "lucide-react";
import { native, message, request } from "./api";
import { Card, Field, Notice, useJob } from "./ui";
import type { Log } from "./ui";
import type { Adapter, Device, Discovery, Native } from "./types";
import {
  buildChanges,
  cameraURL,
  discoveredOrigin,
  cameraProblem,
  loadWall,
  rememberWall,
  drawMosaicTile,
  evidence,
  locked,
  validImage,
  vendorFor,
} from "./cctvWall";
import type {
  Camera,
  Edit,
  EditField,
  Evidence,
  Frame,
  Slot,
  WallSettings,
} from "./cctvWall";
import "./cctv.css";

const initial: Camera = {
  url: "",
  vendor: "onvif",
  channel: 1,
  user: "",
  password: "",
};
const actions = {
  zoomIn: "放大",
  zoomOut: "缩小",
  focus: "自动聚焦",
  flip: "180° 倒装",
};
type Lens = keyof typeof actions;
const fields = { ip: "IP 地址", name: "点位名称", osd: "OSD 文字", dhcp: "地址分配（DHCP）" };
const configValue = (field: EditField, value: string) => field === "dhcp" ?
  value === "dynamic" ? "自动获取地址" : value === "static" ? "保留当前 IP 为固定地址" : value : value;
type Diff = { target: string; field: EditField; before: string; after: string };
type Plan = { id: string; expires: string; changes: Diff[] };
type Health = {
  streamSummary?: StreamSummary;
  warnings?: string[];
  channels: { id: string; name: string; status: string }[];
  disks: {
    id: string;
    name: string;
    status: string;
    capacity: string | number;
    free: string | number;
  }[];
};
type Rtp = {
  sourceIP?: string;
  sampleError?: string;
  fps: number;
  lost: number;
  lossPercent: number;
  packets: number;
  frames: number;
  sampleSeconds: number;
  transport: string;
  codec: string;
};
type Tip = { symptom: string; check: string };

async function saveMosaic(tiles: Evidence[], allow: () => boolean) {
  const cols = Math.sqrt(tiles.length);
  const canvas = document.createElement("canvas");
  canvas.width = cols * 400;
  canvas.height = cols * 280;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw Error("无法生成拼图。");
  for (let i = 0; i < tiles.length; i++) {
    if (!allow()) throw Error("打码状态已切换，请重新导出。");
    const tile = tiles[i];
    let img: HTMLImageElement | undefined;
    if (tile.image) {
      img = await new Promise<HTMLImageElement>((resolve, reject) => {
        const image = new Image();
        image.onload = () => resolve(image);
        image.onerror = () =>
          reject(Error("有一格图像解码失败，请等下一次抓图。"));
        image.src = tile.image;
      });
    }
    drawMosaicTile(ctx, i, cols, tile, img);
  }
  if (!allow()) throw Error("打码状态已切换，请重新导出。");
  const bridge = native() as Native & {
    exportPng: (data: string, name: string) => string;
  };
  const result = JSON.parse(
    bridge.exportPng(
      canvas.toDataURL("image/png"),
      "验收拼图-" + Date.now() + ".png",
    ),
  );
  if (!result.ok) throw Error(result.error || "无法打开保存窗口。");
}

type WallProps = {
  pinned?: Device;
  mask: boolean;
  adapter?: Adapter;
  siteId?: string;
  log: Log;
  incoming?: Device[];
  onRecovery?: (devices: Device[]) => void;
  onImported?: () => void;
};

export default function Cctv(props: WallProps) {
  if (!props.siteId)
    return (
      <Card title="监控巡检墙">
        <Notice>正在读取当前现场，请稍候。</Notice>
      </Card>
    );
  return <SiteWall key={props.siteId} {...props} siteId={props.siteId} />;
}

function SiteWall({
  mask,
  adapter,
  siteId,
  log,
  incoming,
  pinned,
  onImported,
  onRecovery,
}: WallProps & { siteId: string }) {
  const [saved] = useState(() => loadWall(siteId, window.NetPulseNative));
  const [slots, setSlots] = useState<Slot[]>(saved.slots);
  const [form, setForm] = useState<Camera>(initial),
    [editing, setEditing] = useState<number | null>(null);
  const [size, setSize] = useState(saved.size),
    [period, setPeriod] = useState(saved.period),
    [running, setRunning] = useState(saved.running);
  const [frames, setFrames] = useState<Record<number, Frame>>({});
  const [blocked, setBlocked] = useState<string[]>(saved.blocked);
  const [tools, setTools] = useState<number | null>(null);
  const networkKey=recoveryNetworkKey(adapter);
  const [snapshot,setSnapshot]=useState<{network:string;devices:Device[]}>();
  const generation=useRef(0);
  useLayoutEffect(()=>{
    ++generation.current;
    setSnapshot(undefined);
    setDiscoveryNote("");
    return ()=>{++generation.current;};
  },[networkKey]);
  const found=snapshot?.network===networkKey ? snapshot.devices : [];
  const [filter, setFilter] = useState(saved.filter);
  const [position, setPosition] = useState<number | null>(null);
  const formSection = useRef<HTMLDivElement>(null);
  const address = useRef<HTMLInputElement>(null);
  const [storageError, setStorageError] = useState(false);
  const [notice, setNotice] = useState("");
  const [discoveryNote, setDiscoveryNote] = useState("");
  const [pending, setPending] = useState<{
    slot: Slot;
    kind: "flip" | "unlock";
  } | null>(null);
  const job = useJob();
  const live = useRef({ slots, size, period, running, mask });
  live.current = { slots, size, period, running, mask };
  const id = useRef(Math.max(0, ...saved.slots.map((s) => s.id))),
    blocks = useRef(new Set<string>(saved.blocked)),
    mounted = useRef(true);
  // A confirmed device change or authentication failure can finish after navigation.
  // Apply it to that site's latest layout, including a wall mounted in the meantime.
  useEffect(() => {
    if (!incoming?.length) return;
    const next = [...slots];
    for (const device of incoming) {
      if (next.length >= 9) break;
      try {
        const url = discoveredOrigin(device.ip, device.managementUrl);
        if (next.some(slot => new URL(slot.device.url).hostname === new URL(url).hostname && slot.device.channel === 1)) continue;
        const free = Array.from({ length: 9 }, (_, n) => n).find(n => !next.some((slot, index) => (slot.position ?? index) === n));
        if (free === undefined) break;
        next.push({ id: ++id.current, position: free, needsLogin: true, device: {
          ...initial, url, vendor: vendorFor(device.method),
        } });
        if (free >= size) setSize(9);
      } catch { /* Only eligible local camera origins can enter the wall. */ }
    }
    const added = next.length - slots.length;
    if (added) setSlots(next);
    const skipped = incoming.length - added;
    setNotice((added ? "已导入 " + added + " 个点位，补填设备账号后可预览。" : "没有新增点位。") +
      (skipped ? " 有 " + skipped + " 项重复、地址无效或超出 9 个点位上限。" : ""));
    onImported?.();
  }, [incoming]);

  function deviceResult(update: (wall: WallSettings) => WallSettings) {
    const next = update(loadWall(siteId, window.NetPulseNative));
    try {
      rememberWall(siteId, next, window.NetPulseNative);
    } catch {
      if (mounted.current) setStorageError(true);
    }
    window.dispatchEvent(
      new CustomEvent("netpulse-wall-device-result", { detail: siteId }),
    );
  }
  function block(url: string) {
    const host = new URL(url).hostname;
    deviceResult((wall) =>
      wall.blocked.includes(host)
        ? wall
        : { ...wall, blocked: [...wall.blocked, host] },
    );
  }
  useLayoutEffect(() => {
    function sync(event: Event) {
      if ((event as CustomEvent).detail !== siteId) return;
      const latest = loadWall(siteId, window.NetPulseNative);
      blocks.current = new Set(latest.blocked);
      setBlocked(latest.blocked);
      setSlots(latest.slots);
    }
    window.addEventListener("netpulse-wall-device-result", sync);
    return () =>
      window.removeEventListener("netpulse-wall-device-result", sync);
  }, [siteId]);
  useEffect(() => {
    if (mask) {
      setPending(null);
      setTools(null);
    }
  }, [mask]);
  useLayoutEffect(() => {
    try {
      rememberWall(
        siteId,
        { slots, size, period, running, blocked, filter },
        window.NetPulseNative,
      );
      setStorageError(false);
    } catch {
      setStorageError(true);
    }
  }, [siteId, slots, size, period, running, blocked, filter]);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  useEffect(() => {
    if (!running || mask) return;
    let sequence = 0,
      active = true;
    const inflight = new Map<string, XMLHttpRequest>();
    const last = new Map<number, number>();
    const visible = slots.filter(
      (slot, index) => (slot.position ?? index) < size && !slot.needsLogin,
    );
    function stopRequests() {
      for (const xhr of inflight.values()) xhr.abort();
      inflight.clear();
    }
    function poll() {
      if (document.hidden || !active) return;
      for (
        let offset = 0;
        offset < visible.length && inflight.size < 3;
        offset++
      ) {
        const slot = visible[(sequence + offset) % visible.length];
        const host = new URL(slot.device.url).hostname;
        if (
          Date.now() < (last.get(slot.id) || 0) ||
          inflight.has(host) ||
          blocks.current.has(host)
        )
          continue;
        let started: XMLHttpRequest | undefined;
        const current = () =>
          active &&
          !document.hidden &&
          (!started || inflight.get(host) === started);
        const finish = (frame: Frame) => {
          if (current()) setFrames((old) => ({ ...old, [slot.id]: frame }));
        };
        void request<{ image: string }>(
          "cctv/snapshot",
          { device: slot.device },
          (xhr) => {
            started = xhr;
            inflight.set(host, xhr);
          },
        )
          .then((r) => {
            if (!validImage(r.image)) throw Error("图像格式无效。");
            finish({ image: r.image, at: Date.now(), problem: "" });
          })
          .catch((e) => {
            if (!current()) return;
            const problem = message(e);
            if (locked(problem)) block(slot.device.url);
            finish({ image: "", at: 0, problem: cameraProblem(problem) });
          })
          .then(() => {
            if (started && inflight.get(host) === started)
              inflight.delete(host);
            if (active)
              last.set(slot.id, Date.now() + live.current.period * 1000);
          });
      }
      sequence++;
    }
    function visibility() {
      if (document.hidden) stopRequests();
      else poll();
    }
    const timer = window.setInterval(poll, 200);
    document.addEventListener("visibilitychange", visibility);
    poll();
    return () => {
      active = false;
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", visibility);
      stopRequests();
    };
  }, [slots, size, running, mask]);
  async function discover() {
    await job.run(async () => {
      const run=++generation.current;
      setSnapshot(undefined);
      setDiscoveryNote("正在发现附近设备…");
      try {
        native().enableDiscovery?.();
        const result = await request<Discovery>("discover", {
          ip: adapter?.ip || "",adapter:adapter?.name,
        });
        if(run!==generation.current)return;
        const all=result.devices || [];
        const cameras = all.filter((d) =>
          /ONVIF|SADP|DHIP/.test(d.method),
        );
        setSnapshot({network:networkKey,devices:cameras.map(d=>({...d,ipConflict:hasIPConflict(d,all),identityAmbiguous:ambiguousIdentity(d,all)}))});
        setDiscoveryNote(
          (cameras.length
            ? "发现 " + cameras.length + " 台设备，请点选要添加的摄像机。"
            : "未发现摄像机。请确认手机和设备在同一局域网，或手动填写地址。") +
            (result.warnings?.length
              ? " 部分发现协议未完成，请核对所选网卡。"
              : ""),
        );
      } catch (e) {
        if(run===generation.current)setDiscoveryNote(message(e));
      }
    });
  }
  function scrollForm() {
    formSection.current?.scrollIntoView();
  }
  function chooseEmpty(index: number) {
    setEditing(null);
    setPosition(index);
    setForm(initial);
    scrollForm();
  }
  function editSlot(slot: Slot) {
    setForm({ ...slot.device });
    setEditing(slot.id);
    setPosition(null);
    scrollForm();
    address.current?.focus();
  }
  function selectFound(d: Device) {
    setEditing(null);
    try {
      setForm({
        ...initial,
        url: discoveredOrigin(d.ip, d.managementUrl || (d.httpPort ? "http://"+d.ip+":"+d.httpPort : undefined)),
        vendor: vendorFor(d.method),
      });
      setDiscoveryNote(
        "已选中设备。核对接入方式、通道与账号后，点「添加点位」。",
      );
    } catch {
      setDiscoveryNote("该地址不在支持的局域网范围内，请手动填写设备地址。");
    }
  }
  const previousPin = useRef<Device>();
  useEffect(()=>{
    if (pinned && !pinned.ipConflict && !pinned.identityAmbiguous && !mask) selectFound(pinned);
    else if (previousPin.current) {
      setForm(initial); setEditing(null); setDiscoveryNote("");
    }
    previousPin.current=pinned;
  },[pinned,mask]);
  function reset() {
    setPosition(null);
    setForm(initial);
    setEditing(null);
  }
  function cameraLogin(action: "save" | "load" | "forget") {
    void job.run(async () => {
      const endpoint = cameraURL(form.url);
      const scope = JSON.stringify([siteId, endpoint, form.vendor, form.channel]);
      const bridge = window.NetPulseNative;
      if (!bridge?.readManagedSecret || !bridge.writeManagedSecret) throw Error("当前设备没有安全凭据存储");
      if (action === "load") {
        const raw = bridge.readManagedSecret("camera",scope);
        if (!raw) throw Error("此点位没有已保存的账号");
        const entry = JSON.parse(raw);
        if (typeof entry.user !== "string" || typeof entry.password !== "string") throw Error("请重新保存账号");
        setForm({...form,user:entry.user,password:entry.password});
        setNotice("已读取本机账号，核对后保存点位。");
      } else {
        if (action === "save" && (!form.user || !form.password)) throw Error("请先填写账号和密码");
        const value = action === "save" ? JSON.stringify({user:form.user,password:form.password}) : "";
        if (!bridge.writeManagedSecret("camera",scope,value)) throw Error("系统密钥库不可用");
        setNotice(action === "save" ? "已在本机加密保存账号。" : "已删除本机保存的账号。");
      }
    });
  }
  function saveSlot() {
    void job.run(async () => {
      const device = {
        ...form,
        url: cameraURL(form.url),
        user: form.user.trim(),
      };
      if (
        !Number.isInteger(device.channel) ||
        device.channel < 1 ||
        device.channel > 512
      )
        throw Error("请输入 1 到 512 的通道号。");
      if (
        slots.some(
          (s) =>
            s.id !== editing &&
            s.device.url === device.url &&
            s.device.channel === device.channel,
        )
      )
        throw Error("此设备的通道已在巡检墙中。");
      if (editing === null && slots.length >= 9)
        throw Error("最多添加 9 个点位。");
      const free = Array.from({ length: 9 }, (_, i) => i).find(
        (i) => !slots.some((s, j) => (s.position ?? j) === i),
      );
      const previous = slots.find((s) => s.id === editing);
      if ((previous?.needsLogin || device.password) && !device.user)
        throw Error("请先补填此点位的设备账号和密码。");
      const index = previous
        ? (previous.position ?? slots.indexOf(previous))
        : (position ?? free);
      if (index === undefined) throw Error("最多添加 9 个点位。");
      const slot = { device, id: ++id.current, position: index };
      const next =
        editing === null
          ? [...slots, slot]
          : slots.map((s) => (s.id === editing ? slot : s));
      setSlots(next);
      if (index >= size) setSize(9);
      if (editing !== null)
        setFrames((f) => {
          const copy = { ...f };
          delete copy[editing];
          return copy;
        });
      reset();
      setNotice("已更新点位。");
    });
  }
  function remove(slot: Slot) {
    setSlots((old) => old.filter((s) => s.id !== slot.id));
    setFrames((f) => {
      const copy = { ...f };
      delete copy[slot.id];
      return copy;
    });
    if (editing === slot.id) reset();
  }
  function control(slot: Slot, action: Lens | "unlock", confirmed = false) {
    if (!confirmed && (action === "flip" || action === "unlock")) {
      setPending({ slot, kind: action });
      return;
    }
    setPending(null);
    void job.run(async () => {
      try {
        if (action === "unlock") {
          await request("cctv/unlock", {
            device: slot.device,
            confirmed: true,
          });
          const host = new URL(slot.device.url).hostname;
          deviceResult((wall) => ({
            ...wall,
            blocked: wall.blocked.filter((h) => h !== host),
          }));
          setNotice("已恢复该设备的请求。");
        } else {
          await request("cctv/lens", {
            device: slot.device,
            action,
            confirmed,
          });
          setNotice(actions[action] + "指令已送达。");
        }
      } catch (e) {
        if (locked(message(e))) block(slot.device.url);
        throw e;
      }
    });
  }
  const cells = Array.from({ length: size }, (_, i) =>
    slots.find((s, j) => (s.position ?? j) === i),
  );
  const tiles = cells.map((slot, i) =>
    evidence(slot, slot ? frames[slot.id] : undefined, i, mask),
  );
  return (
    <>
      <p>先看静止抓拍确认谁在线，再点实时预览看动图。</p>
      {!mask && <LiveVideo devices={slots.map(slot=>slot.device)} site={siteId || ""}/>}
      <Card title="监控巡检墙">
        <p>多路每隔 {period} 秒抓图拼盘验收</p>
        <div className="cctv-wrap">
          {[4, 9].map((n) => (
            <button
              key={n}
              aria-pressed={n === size}
              onClick={() => setSize(n)}
            >
              {n} 宫格
            </button>
          ))}
          <button onClick={() => setRunning(!running)}>
            {running ? "暂停抓图" : "继续抓图"}
          </button>
        </div>
        <Field label="抓图间隔">
          <select
            value={period}
            onChange={(e) => setPeriod(Number(e.target.value))}
          >
            {[1, 2, 3].map((n) => (
              <option key={n} value={n}>
                {n} 秒
              </option>
            ))}
          </select>
        </Field>
        <div className="cctv-wall">
          {tiles.map((tile, i) => {
            const slot = cells[i],
              held =
                slot && blocked.includes(new URL(slot.device.url).hostname);
            return (
              <div
                className="cctv-cell"
                key={slot?.id || "empty" + i}
                style={{ width: 100 / Math.sqrt(size) + "%" }}
              >
                {tile.image && !held ? (
                  <img src={tile.image} alt={"点位 " + (i + 1) + " 抓图"} />
                ) : (
                  <div className="cctv-placeholder">
                    {held
                      ? "认证已暂停"
                      : mask && slot
                        ? "画面已打码"
                        : slot
                          ? "暂无画面"
                          : "空位"}
                  </div>
                )}
                {!slot && !mask && (
                  <button
                    className="cctv-add"
                    onClick={() => chooseEmpty(i)}
                    aria-label={"为点位 " + (i + 1) + " 发现或添加设备"}
                  >
                    发现 / 添加
                  </button>
                )}
                {slot && (
                  <>
                    <strong>点位 {i + 1}</strong>
                    <small>
                      {held
                        ? "认证已暂停，请核对账号"
                        : slot.needsLogin
                          ? "待补填设备账号"
                          : tile.status}
                    </small>
                    {!mask && !held && frames[slot.id]?.problem && (
                      <small className="cctv-error">
                        {frames[slot.id].problem}
                      </small>
                    )}
                    {!mask && slot.needsLogin && (
                      <button onClick={() => editSlot(slot)}>补填账号</button>
                    )}
                    {!mask && (
                      <button
                        aria-label={"点位 " + (i + 1) + " 镜头控制"}
                        className="cctv-lens-toggle"
                        aria-expanded={tools === slot.id}
                        onClick={() =>
                          setTools(tools === slot.id ? null : slot.id)
                        }
                      >
                        <SlidersHorizontal size={18} />
                      </button>
                    )}
                    {!mask && tools === slot.id && (
                      <div className="cctv-controls">
                        {(Object.keys(actions) as Lens[]).map((action) => (
                          <button
                            key={action}
                            disabled={job.busy || held || slot.needsLogin}
                            onClick={() => control(slot, action)}
                          >
                            {actions[action]}
                          </button>
                        ))}
                      </div>
                    )}
                  </>
                )}
              </div>
            );
          })}
        </div>
        <button
          disabled={!slots.length || job.busy}
          onClick={() =>
            void job.run(async () => {
              const rows = tiles.map((tile, i) =>
                cells[i] &&
                blocked.includes(new URL(cells[i]!.device.url).hostname)
                  ? { ...tile, image: "", status: "认证已暂停" }
                  : tile,
              );
              await saveMosaic(
                rows,
                () => mounted.current && live.current.mask === mask,
              );
              setNotice("请在系统窗口中选择 PNG 保存位置。");
            })
          }
        >
          导出{mask ? "打码" : "验收"}拼图 PNG
        </button>
        <Notice>
          {mask &&
            "外发模式已隐藏画面和设备信息，拼图只保留点位序号与抓图状态。"}
        </Notice>
      </Card>
      {!mask && (
        <Card title="设备与通道">
          <div ref={formSection} className="cctv-setup">
            {position !== null && (
              <p>为点位 {position + 1} 添加设备，可自动发现或手动填写地址。</p>
            )}
            {slots.some((s) => s.needsLogin) && (
              <Notice>
                点位设置已恢复。设备账号仅在本次打开期间使用，请补填后继续抓图。
              </Notice>
            )}
          </div>
          <div className="cctv-wrap">
            <button disabled={!adapter?.ip||job.busy} onClick={discover}>
              发现附近设备
            </button>
          </div>
          <Notice>{discoveryNote}</Notice>
          {!!found.length && (
            <>
              <Field label="发现协议">
                <select
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                >
                  <option value="all">全部</option>
                  <option>ONVIF</option>
                  <option>SADP</option>
                  <option value="DHIP">DHDiscover</option>
                </select>
              </Field>
              <div className="cctv-wrap">
                {found
                  .filter((d) => filter === "all" || d.method.includes(filter))
                  .map((d) => (
                    <div key={deviceKey(d)} className="entry">
                      <button disabled={d.ipConflict} onClick={() => selectFound(d)}>{d.ip} · {d.name||d.method}</button>
                      {d.ipConflict&&<Notice>此 IP 有多台设备。请核对 MAC 和序列号后进入找回向导。</Notice>}
                      <CameraFields d={d}/>
                      {onRecovery&&<button onClick={()=>onRecovery([d])}>忘记密码向导</button>}
                    </div>
                  ))}
              </div>
            </>
          )}
          <Field label="设备 HTTP(S) 地址">
            <input
              {...networkTextInput}
              ref={address}
              value={form.url}
              placeholder="http://192.168.1.10"
              onChange={(e) => setForm({ ...form, url: e.target.value })}
            />
          </Field>
          <Field label="接入方式">
            <select
              value={form.vendor}
              onChange={(e) =>
                setForm({ ...form, vendor: e.target.value as Camera["vendor"] })
              }
            >
              <option value="onvif">ONVIF</option>
              <option value="hikvision">海康 ISAPI</option>
              <option value="dahua">大华 CGI</option>
            </select>
          </Field>
          <Field label="通道号">
            <input
              type="number"
              min={1}
              max={512}
              value={form.channel || ""}
              onChange={(e) =>
                setForm({ ...form, channel: Number(e.target.value) })
              }
            />
          </Field>
          <Field label="设备账号">
            <input
              autoComplete="off"
              value={form.user}
              onChange={(e) => setForm({ ...form, user: e.target.value })}
            />
          </Field>
          <Field label="设备密码">
            <input
              type="password"
              autoComplete="off"
              value={form.password}
              onChange={(e) => setForm({ ...form, password: e.target.value })}
            />
          </Field>
          <div className="cctv-wrap">
            <button type="button" disabled={job.busy || !form.url} onClick={()=>cameraLogin("load")}>读取本机账号</button>
            <button type="button" disabled={job.busy || !form.url || !form.password} onClick={()=>cameraLogin("save")}>加密记住账号</button>
            <button type="button" disabled={job.busy || !form.url} onClick={()=>cameraLogin("forget")}>忘记本机账号</button>
            <button disabled={job.busy || !form.url} onClick={saveSlot}>
              {editing === null ? "添加点位" : "保存修改"}
            </button>
            {editing !== null && <button onClick={reset}>取消修改</button>}
          </div>
          {slots.map((slot, i) => (
            <div key={slot.id} className="entry">
              <b>
                点位 {(slot.position ?? i) + 1} · {slot.device.url} /{" "}
                {slot.device.channel}
              </b>
              <small>{frames[slot.id]?.problem}</small>
              <div className="cctv-wrap">
                <button onClick={() => editSlot(slot)}>编辑</button>
                <button onClick={() => remove(slot)}>移出巡检墙</button>
                {blocked.includes(new URL(slot.device.url).hostname) && (
                  <button
                    disabled={job.busy || slot.needsLogin}
                    onClick={() => control(slot, "unlock")}
                  >
                    恢复请求
                  </button>
                )}
              </div>
            </div>
          ))}
        </Card>
      )}
      {!mask && (
        <>
          <CameraReboot slots={slots} blocked={blocked} onBlock={block}/>
          <CameraReuse key={siteId} siteId={siteId} slots={slots} blocked={blocked} onBlock={block} replace={(slotId, device) => {
            const newID = ++id.current;
            const updateSlots = (list: Slot[]) => list.map(slot =>
              slot.id === slotId ? {...slot, id: newID, device, needsLogin: false} : slot
            );
            if (!mounted.current) {
              deviceResult(wall => ({...wall, slots: updateSlots(wall.slots)}));
              return;
            }
            setSlots(updateSlots);
            setFrames(current => {
              const next = {...current};
              delete next[slotId];
              return next;
            });
          }}/>
          <Maintenance
          adapter={adapter} siteId={siteId}
          slots={slots}
          blocked={blocked}
          onBlock={block}
          onAddressChange={(targets) => {
            deviceResult((wall) => ({
              ...wall,
              slots: wall.slots.filter(
                (s) => !targets.includes(new URL(s.device.url).host),
              ),
            }));
            if (!mounted.current) return;
            if (
              slots.some(
                (s) =>
                  s.id === editing &&
                  targets.includes(new URL(s.device.url).host),
              )
            )
              reset();
            setNotice(
              "地址已更新，旧点位已停止抓图。请用设备的新地址重新添加。",
            );
          }}
          log={(title, text, publicText) => {
            if (mounted.current) log(title, text, publicText);
          }}
          />
        </>
      )}
      {storageError && (
        <Notice>本机未保存巡检墙设置，退出应用后请重新添加点位。</Notice>
      )}
      <Notice>
        {job.error
          ? mask
            ? "操作失败，请退出外发模式查看详情。"
            : job.error
          : notice}
      </Notice>
      {!mask && pending && (
        <Confirmation
          title={
            pending.kind === "unlock"
              ? "恢复这台设备的请求？"
              : "将画面旋转 180°？"
          }
          cancel={() => setPending(null)}
          submit={() => control(pending.slot, pending.kind, true)}
        >
          <p>
            {pending.slot.device.url} · 通道 {pending.slot.device.channel}
          </p>
          {pending.kind === "unlock" && (
            <p>请先在设备上解除锁定并核对账号密码。</p>
          )}
        </Confirmation>
      )}
    </>
  );
}

function Maintenance({
  adapter, siteId,
  slots,
  blocked,
  onBlock,
  onAddressChange,
  log,
}: {
  adapter?: Adapter; siteId: string;
  slots: Slot[];
  blocked: string[];
  onBlock: (host: string) => void;
  onAddressChange: (targets: string[]) => void;
  log: Log;
}) {
  const [selected, setSelected] = useState(0);
  const [tips, setTips] = useState<Tip[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [edits, setEdits] = useState<Edit[]>([]),
    [field, setField] = useState<EditField>("name"),
    [value, setValue] = useState("");
  const [plan, setPlan] = useState<Plan | null>(null);
  const [result, setResult] = useState<
    { target: string; field: EditField; ok: boolean; error?: string }[]
  >([]);
  const job = useJob();
  const currentSlots = useRef(slots);
  currentSlots.current = slots;
  const slot = slots.find((s) => s.id === selected) || slots[0];
  useEffect(() => {
    setEdits((old) =>
      old.filter((edit) => slots.some((s) => s.id === edit.id)),
    );
    setPlan(null);
  }, [slots]);
  const stage = () => {
    if (!slot) return;
    setEdits((old) => [
      ...old.filter((e) => e.id !== slot.id || e.field !== field && !(field === "ip" && e.field === "dhcp") && !(field === "dhcp" && e.field === "ip")),
      { id: slot.id, field, value },
    ]);
    setPlan(null);
    setResult([]);
    setValue("");
  };
  const preview = () =>
    void job.run(async () => {
      setResult([]);
      setPlan(null);
      const changes = buildChanges(edits, slots);
      if (changes.some((c) => blocked.includes(new URL(c.device.url).hostname)))
        throw Error("请先核对并恢复已暂停的设备。");
      const p = await request<Plan>("cctv/preview", { changes });
      if (currentSlots.current !== slots)
        throw Error("点位已变更，请重新预览。");
      if (!p.id || !p.changes?.length) throw Error("未取得有效预览。");
      setPlan(p);
    });
  const apply = () => {
    if (!plan) return;
    const id = plan.id;
    setPlan(null);
    void job.run(async () => {
      const r = await request<{
        results: {
          target: string;
          field: EditField;
          ok: boolean;
          error?: string;
        }[];
      }>("cctv/apply", { id, confirmed: true });
      setResult(r.results);
      for (const entry of r.results) {
        if (entry.error && locked(entry.error)) {
          const affected = slots.find(
            (s) => new URL(s.device.url).host === entry.target,
          );
          if (affected) onBlock(affected.device.url);
        }
      }
      const moved = r.results
        .filter((entry) => entry.ok && (entry.field === "ip" || entry.field === "dhcp"))
        .map((entry) => entry.target);
      if (moved.length) onAddressChange(moved);
      const text =
        "成功 " +
        r.results.filter((e) => e.ok).length +
        " / " +
        r.results.length +
        " 项";
      log("监控配置", text, text);
      setEdits([]);
    });
  };
  return (
    <>
      {slot && (
        <Card title="点位维护">
          <Field label="当前点位">
            <select
              value={slot.id}
              onChange={(e) => setSelected(Number(e.target.value))}
            >
              {slots.map((s, i) => (
                <option key={s.id} value={s.id}>
                  点位 {(s.position ?? i) + 1} · {s.device.url} /{" "}
                  {s.device.channel}
                </option>
              ))}
            </select>
          </Field>
          <CameraHealth
            adapter={adapter} siteId={siteId}
            key={slot.id}
            slot={slot}
            held={
              !!slot.needsLogin ||
              blocked.includes(new URL(slot.device.url).hostname)
            }
            onBlock={onBlock}
            log={log}
          />
        </Card>
      )}
      <Card title="RTSP 避坑手册">
        <button
          disabled={job.busy}
          onClick={() =>
            void job.run(async () => {
              if (!loaded) {
                setTips(await request<Tip[]>("cctv/rtsp-tips"));
                setLoaded(true);
              } else {
                setLoaded(false);
                setTips([]);
              }
            })
          }
        >
          {loaded ? "收起手册" : "查离线手册"}
        </button>
        {tips.map((t) => (
          <details className="entry" key={t.symptom}>
            <summary>{t.symptom}</summary>
            <p>{t.check}</p>
          </details>
        ))}
      </Card>
      {slot && (
        <Card title="批量修改">
          <small>
            支持海康 ISAPI、大华 CGI。可为各点位分别添加变更，核对差异再写入。
          </small>
          <Field label="修改项目">
            <select
              value={field}
              onChange={(e) => { setField(e.target.value as EditField); setValue(""); }}
            >
              {(Object.keys(fields) as EditField[]).filter(f => f !== "dhcp" || slot.device.vendor === "hikvision").map((f) => (
                <option value={f} key={f}>
                  {fields[f]}
                </option>
              ))}
            </select>
          </Field>
          <Field label="新值">
            {field === "dhcp" ? <select value={value} onChange={(e) => setValue(e.target.value)}>
              <option value="">请选择</option>
              <option value="dynamic">自动获取地址</option>
              <option value="static">保留当前 IP 为固定地址</option>
            </select> : <input value={value} maxLength={160} onChange={(e) => setValue(e.target.value)}/>}
          </Field>
          {field==="ip" && <OccupancyCheck target={value} adapter={adapter} site={siteId}/>}
          <button
            disabled={
              job.busy ||
              slot.needsLogin ||
              slot.device.vendor === "onvif" ||
              blocked.includes(new URL(slot.device.url).hostname) ||
              !value.trim()
            }
            onClick={stage}
          >
            加入变更清单
          </button>
          {edits.map((edit, i) => (
            <div className="entry" key={edit.id + edit.field}>
              <p>
                {slots.find((s) => s.id === edit.id)?.device.url} ·{" "}
                {fields[edit.field]} → {configValue(edit.field, edit.value)}
              </p>
              <button
                disabled={job.busy}
                onClick={() => {
                  setEdits((old) => old.filter((_, j) => i !== j));
                  setPlan(null);
                }}
              >
                移除变更
              </button>
            </div>
          ))}
          {!!edits.length && (
            <button disabled={job.busy} onClick={preview}>
              读取现值并预览差异
            </button>
          )}
          {plan && (
            <Confirmation
              title="写入以下设备配置？"
              cancel={() => setPlan(null)}
              submit={apply}
            >
              <table className="cctv-table">
                <thead>
                  <tr>
                    <th>设备 / 项目</th>
                    <th>现值</th>
                    <th>新值</th>
                  </tr>
                </thead>
                <tbody>
                  {plan.changes.map((c, i) => (
                    <tr key={i}>
                      <td>
                        {c.target} · {fields[c.field]}
                      </td>
                      <td>{configValue(c.field, c.before) || "（空）"}</td>
                      <td>{configValue(c.field, c.after) || "（空）"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {plan.changes.some((c) => c.field === "ip" || c.field === "dhcp") && (
                <p>修改地址或 DHCP 后，当前地址可能断开。请重新发现设备，并核对后添加点位。</p>
              )}
            </Confirmation>
          )}
        </Card>
      )}
      {!!result.length && (
        <Card title="写入结果">
          {result.map((r, i) => (
            <div className="entry" key={i}>
              {r.target} · {fields[r.field]} ·{" "}
              {r.ok ? "成功" : r.error || "失败"}
            </div>
          ))}
        </Card>
      )}
      <Notice>{job.error && cameraProblem(job.error)}</Notice>
    </>
  );
}

function CameraHealth({
  adapter, siteId,
  slot,
  held,
  onBlock,
  log,
}: {
  adapter?: Adapter; siteId: string;
  slot: Slot;
  held: boolean;
  onBlock: (host: string) => void;
  log: Log;
}) {
  const d = slot.device;
  const [health, setHealth] = useState<Health | null>(null),
    [sample, setSample] = useState<Rtp | null>(null);
  const defaultPath =
    d.vendor === "hikvision"
      ? "/Streaming/Channels/" + (d.channel * 100 + 1)
      : d.vendor === "dahua"
        ? "/cam/realmonitor?channel=" + d.channel + "&subtype=0"
        : "";
  const [path, setPath] = useState(defaultPath),
    [port, setPort] = useState("554");
  const job = useJob();
  const check = (kind: "nvr" | "rtsp") =>
    void job.run(async () => {
      try {
        if (kind === "nvr") {
          setHealth(null);
          const h = await request<Health>("cctv/nvr", { device: d });
          setHealth(h);
          const summary =
            "已读取 " +
            (h.channels?.length || 0) +
            " 个通道、" +
            (h.disks?.length || 0) +
            " 块硬盘";
          log("录像机体检", summary, summary);
        } else {
          setSample(null);
          if (!/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535)
            throw Error("RTSP 端口应为 1 到 65535。");
          if (!/^\/(?!\/)/.test(path) || /[\s#\\]/.test(path))
            throw Error("请填写以单个 / 开头的媒体路径。");
          const url = "rtsp://" + new URL(d.url).hostname + ":" + port + path;
          const observed = sampleCandidate(siteId, adapter, new URL(d.url).hostname);
          const r = await request<Rtp>("cctv/rtsp", {
            includeEvidence: true,
            url,
            username: d.user,
            password: d.password,
            seconds: 3,
          });
          if (r.sampleError) {
            recordMedia(observed, r.sourceIP || "", "已尝试，取样未完成");
            throw Error(r.sampleError);
          }
          recordMedia(observed, r.sourceIP || "", r.frames > 0 ? "收到 " + r.frames + " 帧" : "取样期间未收到媒体帧", r.frames);
          setSample(r);
          const summary =
            r.fps.toFixed(1) + " fps · RTP 缺包 " + r.lost + " 个";
          log("RTSP 体检", summary, summary);
        }
      } catch (e) {
        if (locked(message(e))) onBlock(d.url);
        throw e;
      }
    });
  return (
    <>
      <div className="cctv-wrap">
        <button disabled={job.busy || held} onClick={() => check("nvr")}>
          读取录像机通道和硬盘
        </button>
      </div>
      {health && (
        <>
          <NVRStreams summary={health.streamSummary}/>
          <h3>通道</h3>
          {(health.channels || []).map((c) => (
            <p key={c.id}>
              {c.id} · {c.name || "未命名"} · {c.status}
            </p>
          ))}
          {!health.channels?.length && <small>设备未返回通道记录</small>}
          <h3>硬盘</h3>
          {(health.disks || []).map((c) => (
            <p key={c.id}>
              {c.id} · {c.status} · 总量 {c.capacity || "未知"} · 可用{" "}
              {c.free || "未知"}
            </p>
          ))}
          {!health.disks?.length && <small>设备未返回硬盘记录</small>}
          {health.warnings?.map((warning, i) => (
            <Notice key={i}>{warning}</Notice>
          ))}
        </>
      )}
      <Field label="RTSP 端口">
        <input
          value={port}
          type="number"
          onChange={(e) => setPort(normalizeNetworkInput(e.target.value))}
        />
      </Field>
      <Field label="RTSP 媒体路径">
        <input
          placeholder="/stream1"
          value={path}
          onChange={(e) => setPath(e.target.value)}
        />
      </Field>
      <button
        disabled={!path || job.busy || held}
        onClick={() => check("rtsp")}
      >
        采样 3 秒
      </button>
      {sample && (
        <div className="entry">
          <b>
            {sample.fps.toFixed(1)} fps · RTP 缺包{" "}
            {sample.lossPercent.toFixed(2)}%
          </b>
          <p>
            {sample.codec} · {sample.transport} ·{" "}
            {sample.sampleSeconds.toFixed(1)} 秒内收到 {sample.frames} 帧、
            {sample.packets} 包，RTP 序号缺口 {sample.lost} 个。
          </p>
          <small>序号缺口取自 TCP 媒体流，链路重传需在交换机端另查。</small>
        </div>
      )}
      <Notice>{job.error && cameraProblem(job.error)}</Notice>
    </>
  );
}
