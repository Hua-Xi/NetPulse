import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { drawingImage, parseDXF, type Drawing } from "./cad";
export async function readDrawing(f: File): Promise<Drawing> {
  if (f.size > 4 << 20) throw Error("图纸超过 4 MiB");
  if (/\.dxf$/i.test(f.name)) {
    const b = await f.arrayBuffer();
    let t = new TextDecoder().decode(b);
    if (t.includes("�") && /ANSI_936|GBK|GB2312/i.test(t))
      t = new TextDecoder("gbk").decode(b);
    return parseDXF(t);
  }
  const buffer = await f.arrayBuffer();
  return new Promise((resolve, reject) => {
    const w = new Worker(new URL("./cadWorker.ts", import.meta.url), {
      type: "module",
    });
    const end = () => {
      clearTimeout(timer);
      w.terminate();
    };
    const timer = setTimeout(() => {
      end();
      reject(Error("DWG 转换超时，请另存为 DXF"));
    }, 20000);
    w.onmessage = (e) => {
      end();
      if (e.data.error) reject(Error(e.data.error));
      else resolve(e.data.drawing);
    };
    w.onerror = () => {
      end();
      reject(Error("离线 DWG 模块未能打开此文件，请另存为 DXF"));
    };
    w.postMessage(buffer, [buffer]);
  });
}
export function useDrawingImage(d?: Drawing) {
  const [light, set] = useState(
    typeof document !== "undefined" &&
      document.documentElement.dataset.theme === "light",
  );
  useEffect(() => {
    const observer = new MutationObserver(() =>
      set(document.documentElement.dataset.theme === "light"),
    );
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["data-theme"],
    });
    return () => observer.disconnect();
  }, []);
  return useMemo(() => (d ? drawingImage(d, light) : ""), [d, light]);
}
export function FloorView({
  children,
  enabled,
}: {
  children: ReactNode;
  enabled: boolean;
}) {
  const [zoom, z] = useState(1),
    [offset, o] = useState({ x: 0, y: 0 }),
    [pan, p] = useState(false);
  const drag = useRef<{ x: number; y: number; ox: number; oy: number }>();
  if (!enabled) return <>{children}</>;
  return (
    <>
      <div className="rel-toolbar">
        <button onClick={() => z((v) => Math.min(8, v * 1.5))}>放大</button>
        <button onClick={() => z((v) => Math.max(0.25, v / 1.5))}>缩小</button>
        <button aria-pressed={pan} onClick={() => p(!pan)}>
          {pan ? "切换到标点" : "拖动平移"}
        </button>
        <button
          onClick={() => {
            z(1);
            o({ x: 0, y: 0 });
          }}
        >
          居中复位
        </button>
        <span>{Math.round(zoom * 100)}%</span>
      </div>
      <div
        className="cad-view"
        onWheel={(e) =>
          z((v) =>
            Math.max(0.25, Math.min(8, v * (e.deltaY < 0 ? 1.15 : 1 / 1.15))),
          )
        }
        onClickCapture={(e) => {
          if (pan) e.stopPropagation();
        }}
        onPointerDownCapture={(e) => {
          if (!pan) return;
          e.stopPropagation();
          e.currentTarget.setPointerCapture(e.pointerId);
          drag.current = {
            x: e.clientX,
            y: e.clientY,
            ox: offset.x,
            oy: offset.y,
          };
        }}
        onPointerMove={(e) => {
          const d = drag.current;
          if (d) o({ x: d.ox + e.clientX - d.x, y: d.oy + e.clientY - d.y });
        }}
        onPointerUp={() => (drag.current = undefined)}
        onPointerCancel={() => (drag.current = undefined)}
      >
        <div
          style={{
            transform:
              "translate(" +
              offset.x +
              "px," +
              offset.y +
              "px) scale(" +
              zoom +
              ")",
            transformOrigin: "center",
            width: "fit-content",
            maxWidth: "100%",
            margin: "auto",
          }}
        >
          {children}
        </div>
      </div>
    </>
  );
}
