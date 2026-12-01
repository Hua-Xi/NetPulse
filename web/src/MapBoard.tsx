import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  boundView,
  findPin,
  home,
  normalize,
  paintScene,
  zoomAt,
} from "./mapView";
import type { AssetState, MapData, Point, Size, View } from "./mapView";

type Props = {
  map: MapData;
  links?: Array<[string,string]>;
  devices: Map<string, AssetState>;
  image: HTMLImageElement | null;
  source: Size;
  masked: boolean;
  selected: string;
  placing: boolean;
  onPlace: (p: Point) => void;
  onSelect: (ip: string) => void;
  onMove: (ip: string, p: Point) => void;
};
type Gesture = {
  mode: "tap" | "pan" | "pin";
  start: Point;
  last: Point;
  ip?: string;
};
const clamp = (n: number) => Math.max(0, Math.min(1, n));
const middle = (a: Point, b: Point) => ({
  x: (a.x + b.x) / 2,
  y: (a.y + b.y) / 2,
});
const distance = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y);

export default function MapBoard(props: Props) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const [box, setBox] = useState<Size>({ width: 1, height: 1 });
  const [dark, setDark] = useState(
    document.documentElement.dataset.theme !== "light",
  );
  const [view, setView] = useState<View>(home),
    viewRef = useRef(view);
  const [drag, setDrag] = useState<{ ip: string; p: Point } | null>(null),
    dragRef = useRef<typeof drag>(null);
  const latest = useRef({ props, box });
  latest.current = { props, box };
  function changeView(next: View) {
    viewRef.current = next;
    setView(next);
  }
  function dragTo(next: typeof drag) {
    dragRef.current = next;
    setDrag(next);
  }
  useLayoutEffect(() => {
    const el = canvas.current!;
    const measure = () =>
      setBox((old) =>
        el.clientWidth === old.width && el.clientHeight === old.height
          ? old
          : { width: el.clientWidth, height: el.clientHeight },
      );
    measure();
    const observer =
      typeof ResizeObserver !== "undefined"
        ? new ResizeObserver(measure)
        : null;
    observer?.observe(el);
    window.addEventListener("resize", measure);
    const theme = new MutationObserver(() =>
      setDark(document.documentElement.dataset.theme !== "light"),
    );
    theme.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["data-theme"],
    });
    return () => {
      theme.disconnect();
      observer?.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, []);
  useLayoutEffect(() => {
    changeView(home);
    dragTo(null);
  }, [props.map.photo, props.map.cad]);
  useLayoutEffect(() => {
    const el = canvas.current!,
      dpr = Math.min(window.devicePixelRatio || 1, 2);
    const w = Math.max(1, Math.round(box.width * dpr)),
      h = Math.max(1, Math.round(box.height * dpr));
    if (el.width !== w) el.width = w;
    if (el.height !== h) el.height = h;
    const ctx = el.getContext("2d");
    if (!ctx || !box.width || !box.height) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const map =
      drag && !props.masked
        ? {
            ...props.map,
            pins: props.map.pins.map((p) =>
              p.ip === drag.ip ? { ...p, ...drag.p } : p,
            ),
          }
        : props.map;
    paintScene(
      ctx,
      map,
      props.devices,
      props.image,
      box,
      props.source,
      view,
      props.masked,
      dark,
      props.selected,
      props.links,
    );
  }, [props, view, drag, box, dark]);
  useEffect(() => {
    const el = canvas.current!;
    let gesture: Gesture | null = null;
    let pair: { mid: Point; dist: number } | null = null;
    let ignoreMouseUntil = 0,
      mouse = false;
    const point = (p: { clientX: number; clientY: number }) => {
      const r = el.getBoundingClientRect();
      return { x: p.clientX - r.left, y: p.clientY - r.top };
    };
    function start(p: Point, panOnly = false) {
      const { props, box } = latest.current;
      const hit =
        props.placing || props.masked || panOnly
          ? -1
          : findPin(props.map, box, props.source, viewRef.current, p);
      gesture = {
        mode: panOnly ? "pan" : hit >= 0 ? "pin" : "tap",
        start: p,
        last: p,
        ip: props.map.pins[hit]?.ip,
      };
    }
    function move(p: Point) {
      if (!gesture) return;
      const { props, box } = latest.current;
      if (gesture.mode === "tap" && distance(gesture.start, p) > 5)
        gesture.mode = "pan";
      if (gesture.mode === "pan") {
        const v = viewRef.current;
        changeView(
          boundView(box, props.source, {
            zoom: v.zoom,
            x: v.x + p.x - gesture.last.x,
            y: v.y + p.y - gesture.last.y,
          }),
        );
      } else if (
        gesture.mode === "pin" &&
        gesture.ip &&
        !props.masked &&
        distance(gesture.start, p) > 2
      ) {
        const n = normalize(box, props.source, viewRef.current, p);
        dragTo({ ip: gesture.ip, p: { x: clamp(n.x), y: clamp(n.y) } });
      }
      gesture.last = p;
    }
    function end() {
      const g = gesture;
      gesture = null;
      if (!g) return;
      const { props, box } = latest.current;
      if (!props.masked) {
        if (g.mode === "pin" && g.ip) {
          if (dragRef.current?.ip === g.ip)
            props.onMove(g.ip, dragRef.current.p);
          props.onSelect(g.ip);
        } else if (g.mode === "tap" && props.placing) {
          const p = normalize(box, props.source, viewRef.current, g.last);
          if (p.x >= 0 && p.x <= 1 && p.y >= 0 && p.y <= 1) props.onPlace(p);
        }
      }
      dragTo(null);
    }
    function touchStart(e: TouchEvent) {
      e.preventDefault();
      ignoreMouseUntil = Date.now() + 700;
      if (e.touches.length >= 2) {
        const a = point(e.touches[0]),
          b = point(e.touches[1]);
        pair = { mid: middle(a, b), dist: distance(a, b) };
        gesture = null;
        dragTo(null);
      } else if (e.touches.length === 1) start(point(e.touches[0]));
    }
    function touchMove(e: TouchEvent) {
      e.preventDefault();
      if (pair && e.touches.length >= 2) {
        const a = point(e.touches[0]),
          b = point(e.touches[1]),
          mid = middle(a, b),
          dist = distance(a, b);
        const { props, box } = latest.current;
        if (pair.dist > 1 && dist > 1)
          changeView(
            zoomAt(
              box,
              props.source,
              viewRef.current,
              dist / pair.dist,
              pair.mid,
              mid,
            ),
          );
        pair = { mid, dist };
      } else if (!pair && e.touches.length === 1) move(point(e.touches[0]));
    }
    function touchEnd(e: TouchEvent) {
      e.preventDefault();
      ignoreMouseUntil = Date.now() + 700;
      if (pair) {
        pair = null;
        if (e.touches.length) start(point(e.touches[0]), true);
      } else if (!e.touches.length) {
        if (e.changedTouches.length) move(point(e.changedTouches[0]));
        end();
      }
    }
    function cancel() {
      pair = null;
      gesture = null;
      dragTo(null);
      mouse = false;
    }
    function down(e: MouseEvent) {
      if (Date.now() >= ignoreMouseUntil && e.button === 0) {
        e.preventDefault();
        mouse = true;
        start(point(e));
      }
    }
    function mouseMove(e: MouseEvent) {
      if (mouse) move(point(e));
    }
    function up(e: MouseEvent) {
      if (mouse) {
        move(point(e));
        mouse = false;
        end();
      }
    }
    el.addEventListener("touchstart", touchStart, { passive: false });
    el.addEventListener("touchmove", touchMove, { passive: false });
    el.addEventListener("touchend", touchEnd, { passive: false });
    el.addEventListener("touchcancel", cancel);
    el.addEventListener("mousedown", down);
    window.addEventListener("mousemove", mouseMove);
    window.addEventListener("mouseup", up);
    return () => {
      el.removeEventListener("touchstart", touchStart);
      el.removeEventListener("touchmove", touchMove);
      el.removeEventListener("touchend", touchEnd);
      el.removeEventListener("touchcancel", cancel);
      el.removeEventListener("mousedown", down);
      window.removeEventListener("mousemove", mouseMove);
      window.removeEventListener("mouseup", up);
    };
  }, []);
  const adjust = (factor: number) => {
    const m = { x: box.width / 2, y: box.height / 2 };
    changeView(zoomAt(box, props.source, viewRef.current, factor, m, m));
  };
  return (
    <>
      <canvas
        className={"map-board" + (props.placing ? " place" : "")}
        ref={canvas}
        role="img"
        aria-label={props.masked ? "已打码的点位分布图" : "现场底图与设备标点"}
      />
      <div className="map-actions">
        <button
          aria-label="缩小图面"
          onClick={() => adjust(1 / 1.5)}
          disabled={view.zoom === 1}
        >
          缩小
        </button>
        <button
          aria-label="放大图面"
          onClick={() => adjust(1.5)}
          disabled={view.zoom >= 12}
        >
          放大
        </button>
        <button onClick={() => changeView(home)}>适合屏幕</button>
        <span>{Math.round(view.zoom * 100)}%</span>
      </div>
    </>
  );
}
