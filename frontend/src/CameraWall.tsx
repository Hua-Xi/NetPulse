import { CameraNetworkNotice } from "./CameraCredentialFields";
import { useEffect, useMemo, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import type { Device, Login } from "./CameraConsole";
import { createMosaic, mosaic, type WallTile } from "./cameraWallImage";
import {useDecision} from "./Dialog";
import { playLocalCamera } from "./cameraDecoder";

function LiveTile({
  idx,
  device,
  login,
  large,
  failed,
}: {
  idx: number;
  device: Device;
  login: Login;
  large: boolean;
  failed: (message: string) => void;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const [stats, setStats] = useState("正在连接…");
  const callbacks = useRef({ failed, login });
  callbacks.current = { failed, login };
  useEffect(() => {
    const ctrl = new AbortController();
    const id = crypto.randomUUID().replaceAll("-", "");
    const key = "camera-stream-" + id;
    async function connect() {
      const url = await api.OpenCameraStream(
        id,
        device,
        callbacks.current.login,
        large,
      );
      if (ctrl.signal.aborted) {
        await api.StopFieldAudit(key);
        return;
      }
      await playLocalCamera(url, canvas.current!, ctrl.signal, setStats);
    }
    void connect().catch((e) => {
      if (!ctrl.signal.aborted) callbacks.current.failed(String(e));
    });
    return () => {
      ctrl.abort();
      void api.StopFieldAudit(key);
    };
  }, [idx, device, large]);
  return (
    <>
      <canvas ref={canvas} aria-label={device.name + " 实时画面"} />
      <small>{stats}</small>
    </>
  );
}

export function CameraWall({
  devices,
  login,
  openNetcard,
}: {
  devices: Device[];
  login: Login;
  openNetcard: () => void;
}) {
  const decide=useDecision();const [lensBusy,setLensBusy]=useState("");
  const [size, setSize] = useState(4),
    [page, setPage] = useState(0),
    [period, setPeriod] = useState(2);
  const [running, setRunning] = useState(false),
    [live, setLive] = useState(false),
    [large, setLarge] = useState(-1);
  const [frames, setFrames] = useState<WallTile[]>([]),
    [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState(""),
    [exporting, setExporting] = useState(false);
  useEffect(()=>{
    window.dispatchEvent(new CustomEvent("netpulse-wall-active",{detail:running}));
    const stop=()=>setRunning(false);
    window.addEventListener("netpulse-wall-stop",stop);
    return ()=>window.removeEventListener("netpulse-wall-stop",stop);
  },[running]);
  const maxPage = Math.max(1, Math.ceil(devices.length / size));
  const visible = useMemo(
    () => devices.slice(page * size, (page + 1) * size),
    [devices, page, size],
  );
  const active = useRef(true);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      void api.StopFieldAudit("camera-export");
    };
  }, []);
  const credentials = useRef(login);
  credentials.current = login;
  useEffect(() => {
    if (page >= maxPage) setPage(maxPage - 1);
  }, [page, maxPage]);
  useEffect(() => {
    setFrames([]);
    setErrors({});
    setLarge(-1);
  }, [visible, live]);
  // Poll only the visible page. A slow camera never queues a second poll behind the first.
  useEffect(() => {
    if (!running || !visible.length) return;
    const subset = live ? visible.filter((d) => errors[d.ip]) : visible;
    if (!subset.length) return;
    let active = true,
      timer: ReturnType<typeof setTimeout>;
    async function capture() {
      try {
        const rows = await api.CameraSnapshots(subset, credentials.current);
        if (active) {
          setFrames(rows || []);
          setMessage("");
        }
      } catch (e) {
        if (active) setMessage(String(e));
      } finally {
        if (active) timer = setTimeout(capture, period * 1000);
      }
    }
    void capture();
    return () => {
      active = false;
      clearTimeout(timer);
      void api.StopFieldAudit("camera-snapshots");
    };
  }, [visible, period, running, live, errors]);
  async function exportPage(all = false) {
    setExporting(true);
    try {
      const masked = document.documentElement.dataset.shareMask === "on";
      let encoded: string;
      if (all) {
        const image = createMosaic(devices.length, 16, masked);
        for (let i = 0; i < devices.length; i += 16) {
          if (!active.current) return;
          setMessage(
            "正在抓取第 " +
              (i + 1) +
              "–" +
              Math.min(devices.length, i + 16) +
              " 个点位",
          );
          const rows = await api.CameraExportFrames(
            devices.slice(i, i + 16),
            credentials.current,
          );
          await image.add(rows, i);
        }
        encoded = image.encode();
      } else {
        const rows =
          live || !frames.length
            ? await api.CameraExportFrames(visible, credentials.current)
            : frames;
        encoded = await mosaic(rows, size, masked);
      }
      if (!active.current) return;
      if (document.documentElement.dataset.shareMask === "on" && !masked)
        throw Error("刚刚开启了外发打码，请重新导出拼图");
      const path = await api.SaveCameraMosaic(encoded);
      if (path) setMessage("拼图已保存");
    } catch (e) {
      setMessage(String(e));
    } finally {
      setExporting(false);
    }
  }
  return (
    <section data-task-controls="video" className="camera-wall">
      <CameraNetworkNotice devices={visible} openNetcard={openNetcard}/>
      <div className="onsite-fields">
        <label>
          看图方式
          <select
            disabled={running}
            value={live ? "live" : "snap"}
            onChange={(e) => setLive(e.target.value === "live")}
          >
            <option value="snap">定时抓图</option>
            <option value="live">实时子码流</option>
          </select>
        </label>
        <label>
          每页路数
          <select
            value={size}
            onChange={(e) => {
              setPage(0);
              setSize(+e.target.value);
            }}
          >
            {[4, 9, 16].map((n) => (
              <option key={n}>{n}</option>
            ))}
          </select>
        </label>
        <label>
          抓图间隔
          <select value={period} onChange={(e) => setPeriod(+e.target.value)}>
            {[1, 2, 3].map((n) => (
              <option value={n} key={n}>
                {n} 秒
              </option>
            ))}
          </select>
        </label>
        <button
          className="primary"
          disabled={!devices.length || running}
          onClick={() => {
            setErrors({});
            setRunning(true);
          }}
        >
          开始看图
        </button>
        <button
          disabled={!running}
          onClick={() => {
            setRunning(false);
            setLarge(-1);
          }}
        >
          停止
        </button>
        <button
          disabled={exporting || !visible.length}
          onClick={() => void exportPage()}
        >
          保存本页验收拼图 PNG
        </button>
        {devices.length > size && (
          <button disabled={exporting} onClick={() => void exportPage(true)}>
            保存全楼验收拼图 PNG
          </button>
        )}
      </div>
      {live && (
        <p>双击画面看主码流，再双击回到多宫格。无法解码的点位会自动抓图。</p>
      )}
      {visible.length > 0 && (
        <div
          className="wall-grid"
          style={{
            gridTemplateColumns:
              "repeat(" + Math.sqrt(size) + ", minmax(0,1fr))",
          }}
        >
          {visible.map((d, idx) => {
            const frame = frames.find((f) => f.ip === d.ip);
            return (
              <article
                key={d.ip}
                className={idx === large ? "wall-large" : ""}
                hidden={large >= 0 && idx !== large}
                onDoubleClick={() => setLarge((i) => (i === idx ? -1 : idx))}
              >
                {running && live && !errors[d.ip] ? (
                  <LiveTile
                    idx={idx}
                    device={d}
                    login={login}
                    large={large === idx}
                    failed={(message) =>
                      setErrors((prev) => ({ ...prev, [d.ip]: message }))
                    }
                  />
                ) : frame?.jpeg ? (
                  <img alt={d.name || d.ip} src={frame.jpeg} />
                ) : (
                  <div className="wall-standby">
                    {running ? frame?.message || "正在取图…" : "已停止"}
                  </div>
                )}
                <div className="lens-controls" onDoubleClick={e=>e.stopPropagation()}>{[["zoomIn","放大"],["zoomOut","缩小"],["focus","聚焦"],["flip","180° 倒装"]].map(([k,title])=><button key={k} type="button" disabled={!!lensBusy} onClick={async()=>{if(k==="flip"&&!await decide("将这个点位的画面旋转 180°？"))return;setLensBusy(d.ip);try{await api.CameraLens(d,credentials.current,k);setMessage((d.name||d.ip)+" · "+title+"已执行")}catch(e){setMessage(String(e))}finally{setLensBusy("")}}}>{title}</button>)}</div>
                <footer>
                  <strong>{d.name || d.ip}</strong> <span>{d.ip}</span>
                  {frame && (
                    <small>
                      {frame.captured} ·{" "}
                      {frame.jpeg ? "抓图成功" : "未取得画面"}
                    </small>
                  )}
                  {errors[d.ip] && <small>{errors[d.ip]} · 已切到抓图</small>}
                </footer>
              </article>
            );
          })}
        </div>
      )}
      {maxPage > 1 && (
        <div className="rel-toolbar">
          <button disabled={!page} onClick={() => setPage(page - 1)}>
            上一页
          </button>
          {page + 1} / {maxPage}
          <button
            disabled={page + 1 >= maxPage}
            onClick={() => setPage(page + 1)}
          >
            下一页
          </button>
        </div>
      )}
      {message && <p role="status">{message}</p>}
    </section>
  );
}
