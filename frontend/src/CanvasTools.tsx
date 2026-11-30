import { presentedText } from "./sharePrivacy";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Icon } from "./Icon";
import { SaveInspectionPNG } from "../wailsjs/go/main/App";
export function roleOf(kind: string) {
  if (/网关|gateway|router|路由器/i.test(kind))
    return { label: "网关 / 路由器", icon: "radar", tone: "warning" };
  if (/交换机|switch|LLDP|CDP/i.test(kind))
    return { label: "交换机", icon: "network", tone: "info" };
  if (/摄像|安防|NVR|camera|ONVIF|SADP|DHIP|海康|大华|宇视/i.test(kind))
    return { label: "摄像设备", icon: "camera", tone: "accent" };
  if (/\bAP\b|无线|access point/i.test(kind))
    return { label: "无线 AP", icon: "wifi", tone: "violet" };
  return { label: "普通主机", icon: "monitor", tone: "muted" };
}
export function RoleBadge({ value }: { value: string }) {
  const r = roleOf(value);
  return (
    <span className="role-badge" data-tone={r.tone}>
      <Icon name={r.icon} size={14} />
      {r.label}
    </span>
  );
}
export function GraphCanvas({
  width,
  height,
  children,
  focus,
}: {
  width: number;
  height: number;
  children: ReactNode;
  focus?: { x: number; y: number; seq: number };
}) {
  const svg = useRef<SVGSVGElement>(null),
    pan = useRef<{ x: number; y: number; ox: number; oy: number }>(),
    moved = useRef(false);
  const [view, set] = useState({ x: 0, y: 0, k: 1 });
  useEffect(() => {
    if (focus && Number.isFinite(focus.x)) {
      set({ k: 1, x: width / 2 - focus.x - 96, y: height / 2 - focus.y - 21 });
    }
  }, [focus?.seq, focus?.x, focus?.y, width, height]);
  const reset = () => set({ x: 0, y: 0, k: 1 });
  useEffect(() => {
    const el = svg.current;
    if (!el) return;
    const stop = (e: WheelEvent) => e.preventDefault();
    el.addEventListener("wheel", stop, { passive: false });
    return () => el.removeEventListener("wheel", stop);
  }, []);
  function point(x: number, y: number) {
    const el = svg.current!,
      p = el.createSVGPoint();
    p.x = x;
    p.y = y;
    return p.matrixTransform(el.getScreenCTM()!.inverse());
  }
  function zoom(r: number, x = width / 2, y = height / 2) {
    set((v) => {
      const k = Math.min(14, Math.max(0.25, v.k * r)),
        f = k / v.k;
      return { x: x - (x - v.x) * f, y: y - (y - v.y) * f, k };
    });
  }
  return (
    <>
      <div className="canvas-tools">
        <button aria-label="缩小拓扑" onClick={() => zoom(1 / 1.25)}>
          −
        </button>
        <span>{Math.round(view.k * 100)}%</span>
        <button aria-label="放大拓扑" onClick={() => zoom(1.25)}>
          ＋
        </button>
        <button onClick={reset}>一键居中</button>
      </div>
      <svg
        ref={svg}
        className="pan-canvas"
        viewBox={`0 0 ${width} ${height}`}
        aria-label="设备观测拓扑图"
        onWheel={(e) => {
          const p = point(e.clientX, e.clientY);
          zoom(e.deltaY < 0 ? 1.14 : 1 / 1.14, p.x, p.y);
        }}
        onPointerDown={(e) => {
          if (e.button !== 0) return;
          const p = point(e.clientX, e.clientY);
          pan.current = { x: p.x, y: p.y, ox: view.x, oy: view.y };
          moved.current = false;
        }}
        onPointerMove={(e) => {
          if (!pan.current || !e.buttons) return;
          const p = point(e.clientX, e.clientY),
            a = pan.current;
          if (Math.abs(p.x - a.x) + Math.abs(p.y - a.y) < 3 && !moved.current)
            return;
          moved.current = true;
          e.currentTarget.setPointerCapture(e.pointerId);
          set((v) => ({ ...v, x: a.ox + p.x - a.x, y: a.oy + p.y - a.y }));
        }}
        onPointerUp={() => (pan.current = undefined)}
        onPointerCancel={() => (pan.current = undefined)}
        onClickCapture={(e) => {
          if (moved.current) {
            e.stopPropagation();
            moved.current = false;
          }
        }}
      >
        <g transform={`translate(${view.x} ${view.y}) scale(${view.k})`}>
          {children}
        </g>
      </svg>
    </>
  );
}
type Pin = { ip: string; label: string; x: number; y: number };
type Reading = { ip: string; status: string; ms: number };
export function PhotoPin({
  pin,
  status,
  move,
  disabled, locate,
}: {
  pin: Pin;
  status?: Reading;
  move: (x: number, y: number) => void;
  disabled: boolean; locate?:()=>void;
}) {
  const [temp, set] = useState<{ x: number; y: number }>();
  const dragging = useRef(false), moved=useRef(false), start=useRef({x:0,y:0});
  function coords(el: HTMLElement, x: number, y: number) {
    const r = el.parentElement!.getBoundingClientRect();
    return {
      x: Math.max(0, Math.min(1, (x - r.left) / r.width)),
      y: Math.max(0, Math.min(1, (y - r.top) / r.height)),
    };
  }
  return (
    <button
      disabled={disabled}
      className="photo-pin"
      aria-label={"调整标点 " + pin.ip}
      style={{
        left: (temp?.x ?? pin.x) * 100 + "%",
        top: (temp?.y ?? pin.y) * 100 + "%",
        borderColor: !status
          ? "var(--muted)"
          : status.status === "success"
            ? "var(--accent)"
            : "var(--danger)",
      }}
      onClick={(e) => {e.stopPropagation(); if(!moved.current || e.detail===0)locate?.(); moved.current=false}}
      onPointerDown={(e) => {
        e.stopPropagation();
        dragging.current = true; moved.current=false; start.current={x:e.clientX,y:e.clientY};
        e.currentTarget.setPointerCapture(e.pointerId);
      }}
      onPointerMove={(e) => {
        if(dragging.current && (moved.current || Math.hypot(e.clientX-start.current.x,e.clientY-start.current.y)>3)){
          moved.current=true; set(coords(e.currentTarget, e.clientX, e.clientY));}
      }}
      onPointerUp={(e) => {
        if (!dragging.current) return;
        dragging.current = false;
        if (temp) move(temp.x, temp.y);
        set(undefined);
      }}
      onPointerCancel={() => {
        dragging.current = false;
        set(undefined);
      }}
    >
      {pin.label || pin.ip} ·{" "}
      {status?.status === "success"
        ? status.ms + " ms"
        : status
          ? "未响应"
          : "待测"}
    </button>
  );
}
export async function exportFloor(
  photo: string,
  pins: Pin[],
  readings: Reading[],
) {
  const img = new Image();
  img.src = photo;
  await img.decode();
  const ratio = Math.min(1, 3200 / Math.max(img.width, img.height)),
    c = document.createElement("canvas");
  c.width = Math.max(1, Math.round(img.width * ratio));
  c.height = Math.max(1, Math.round(img.height * ratio));
  const ctx = c.getContext("2d");
  if (!ctx) throw Error("无法创建导出画布");
  if (document.documentElement.dataset.shareMask === "on") {
    ctx.fillStyle = "#24323a";
    ctx.fillRect(0, 0, c.width, c.height);
  } else ctx.drawImage(img, 0, 0, c.width, c.height);
  const font = Math.max(11, Math.round(c.width / 100));
  ctx.font = font + "px sans-serif";
  for (const pin of pins) {
    const r = readings.find((v) => v.ip === pin.ip),
      x = pin.x * (c.width - 1),
      y = pin.y * (c.height - 1),
      label =
        presentedText((pin.label ? pin.label + " · " : "") + pin.ip) +
        " · " +
        (r?.status === "success" ? r.ms + " ms" : r ? "未响应" : "待测");
    const w = Math.min(c.width, ctx.measureText(label).width + 22),
      bx = Math.max(0, Math.min(c.width - w, x + 5)),
      by = Math.max(0, Math.min(c.height - font - 9, y - font));
    ctx.fillStyle = "#102029";
    ctx.fillRect(bx, by, w, font + 9);
    ctx.fillStyle = !r
      ? "#acbbc1"
      : r.status === "success"
        ? "#4ddcb4"
        : "#ff9293";
    ctx.beginPath();
    ctx.arc(x, y, 5, 0, 2 * Math.PI);
    ctx.fill();
    ctx.beginPath();
    ctx.arc(bx + 7, by + font * 0.65, 3, 0, 2 * Math.PI);
    ctx.fill();
    ctx.fillStyle = "white";
    ctx.fillText(label, bx + 14, by + font + 1, Math.max(1, w - 17));
  }
  const url = c.toDataURL("image/png");
  if (window.go?.main?.App) return await SaveInspectionPNG(url.split(",")[1]);
  const a = document.createElement("a");
  a.href = url;
  a.download = "NetPulse-巡检平面图.png";
  a.click();
  return a.download;
}
