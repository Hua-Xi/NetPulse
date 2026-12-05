import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { fitGraph, graphCaption, graphNodeHeight, graphNodeWidth, graphPage, moveView, nodeRole } from "./fabricView";
import type { Graph, Point, Pose } from "./fabricView";
import { Field } from "./ui";

export default function FabricGraph({
  graph,
  masked,
  onJump,
  focusIP,
}: {
  graph: Graph;
  focusIP?: string;
  masked: boolean;
  onJump: (p: "probe" | "console", target: string) => void;
}) {
  const [page, setPage] = useState(0),
    [pick, setPick] = useState(""),
    [view, setView] = useState<Pose>({ x: 0, y: 0, scale: 1 });
  const frame = useRef<SVGSVGElement>(null),
    live = useRef(view),
    moved = useRef(false);
  const set = useCallback((v: Pose) => {
    live.current = v;
    setView(v);
  }, []);
  const { points, pages, bounds } = useMemo(() => graphPage(graph, page), [graph, page]);
  const hasPoints = points.length > 0;
  const fit = useCallback(() => {
    const svg = frame.current;
    if (svg?.clientWidth && svg.clientHeight) {
      set(fitGraph(svg.clientWidth, svg.clientHeight, bounds));
    }
  }, [bounds, set]);
  useLayoutEffect(() => {
    fit();
    window.addEventListener("resize", fit);
    const container=frame.current?.parentElement;
    if (container?.tagName==="DETAILS") container.addEventListener("toggle",fit);
    return () => {
      window.removeEventListener("resize",fit);
      container?.removeEventListener("toggle",fit);
    };
  }, [fit]);
  useEffect(() => {
    if (page >= pages) setPage(pages - 1);
  }, [page, pages]);
  useEffect(() => {
    if (!frame.current) return;
    const svg = frame.current;
    let mouse = false,
      last: Point | null = null,
      gap = 0,
      travel = 0;
    function point(x: number, y: number) {
      const r = svg.getBoundingClientRect();
      return { x: x - r.left, y: y - r.top };
    }
    function distance(a: Point, b: Point) {
      return Math.hypot(a.x - b.x, a.y - b.y);
    }
    function touch(ev: TouchEvent) {
      const touches = ev.touches;
      const a = touches[0] && point(touches[0].clientX, touches[0].clientY),
        b = touches[1] && point(touches[1].clientX, touches[1].clientY);
      if (!a) {
        last = null;
        gap = 0;
        return;
      }
      const mid = b ? { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 } : a;
      const dist = b ? distance(a, b) : 0;
      if (ev.type === "touchstart" && touches.length === 1) {
        moved.current = false;
        travel = 0;
      }
      if (ev.type === "touchmove" && last) {
        ev.preventDefault();
        travel += distance(last, mid);
        if (b || travel > 4) moved.current = true;
        set(
          moveView(
            live.current,
            last,
            mid,
            gap > 0 && dist > 0 ? dist / gap : 1,
          ),
        );
      }
      last = mid;
      gap = dist;
    }
    function down(e: MouseEvent) {
      if (e.button === 0) {
        mouse = true;
        moved.current = false;
        travel = 0;
        last = point(e.clientX, e.clientY);
      }
    }
    function move(e: MouseEvent) {
      if (!mouse || !last) return;
      const p = point(e.clientX, e.clientY);
      travel += distance(last, p);
      moved.current = travel > 4;
      set(moveView(live.current, last, p));
      last = p;
    }
    function up() {
      mouse = false;
      last = null;
    }
    svg.addEventListener("touchstart", touch, { passive: false });
    svg.addEventListener("touchmove", touch, { passive: false });
    svg.addEventListener("touchend", touch);
    svg.addEventListener("touchcancel", touch);
    svg.addEventListener("mousedown", down);
    window.addEventListener("mousemove", move);
    window.addEventListener("mouseup", up);
    return () => {
      svg.removeEventListener("touchstart", touch);
      svg.removeEventListener("touchmove", touch);
      svg.removeEventListener("touchend", touch);
      svg.removeEventListener("touchcancel", touch);
      svg.removeEventListener("mousedown", down);
      window.removeEventListener("mousemove", move);
      window.removeEventListener("mouseup", up);
    };
  }, [set, hasPoints]);
  const lookup = useMemo(() => new Map(points.map((p) => [p.node.id, p])), [points]);
  const node = lookup.get(pick)?.node;
  useEffect(()=>{
    if(!focusIP||masked) return;
    for(let i=0;i<pages;i++) {
      const point=graphPage(graph,i).points.find(p=>p.node.ip===focusIP);
      if(point){setPage(i);setPick(point.node.id);break;}
    }
  },[focusIP,graph,masked,pages]);
  const title = (id: string, i: number) =>
    masked
      ? "节点 " + (page * 60 + i + 1)
      : graph.nodes[id].label || graph.nodes[id].ip || "未命名节点";
  function select(id: string) {
    setPick(id);
    const point = lookup.get(id);
    const svg = frame.current;
    if (point && svg) {
      const scale = Math.max(1, live.current.scale);
      set({
        x: svg.clientWidth / 2 - (point.x + graphNodeWidth / 2) * scale,
        y: svg.clientHeight / 2 - (point.y + graphNodeHeight / 2) * scale,
        scale,
      });
    }
  }
  function zoom(factor: number) {
    const el = frame.current!,
      mid = { x: el.clientWidth / 2, y: el.clientHeight / 2 };
    set(moveView(live.current, mid, mid, factor));
  }
  if (!hasPoints) return null;
  return (
    <>
      <p>
        实线 = 交换机自动汇报/手连，短虚线 = 交换机口下挂设备。长虚线表示根据网段或角色推测的连接。可拖动、双指缩放。
      </p>
      <div className="fabric-row">
        <button onClick={() => zoom(1.3)}>放大</button>
        <button onClick={() => zoom(1 / 1.3)}>缩小</button>
        <button onClick={fit}>复位</button>
      </div>
      <svg className="fabric-graph" ref={frame} aria-label="现场网络拓扑">
        <g transform={`translate(${view.x},${view.y}) scale(${view.scale})`}>
          {points.map((p) => {
            const a = lookup.get(p.node.parent),
              peer = p.node.peer && lookup.get(p.node.peer),
              physical =
                !p.node.evidence.startsWith("直接上级未显示") &&
                (p.node.manual ||
                  p.node.evidence.startsWith("LLDP") ||
                  p.node.id.startsWith("port/") ||
                  p.node.parent.startsWith("port/"));
            return (
              <g key={p.node.id}>
                {a && (
                  <line
                    x1={a.x + graphNodeWidth}
                    y1={a.y + graphNodeHeight / 2}
                    x2={p.x}
                    y2={p.y + graphNodeHeight / 2}
                    className="fabric-link"
                    strokeDasharray={
                      p.node.evidence.startsWith("FDB 单一")
                        ? "2 3"
                        : physical
                          ? undefined
                          : "7 5"
                    }
                  />
                )}
                {peer && (
                  <line
                    x1={p.x + graphNodeWidth}
                    y1={p.y + graphNodeHeight / 2}
                    x2={peer.x}
                    y2={peer.y + graphNodeHeight / 2}
                    className="fabric-peer-link"
                  />
                )}
              </g>
            );
          })}
          {points.map((p, i) => {
            const role = nodeRole(p.node);
            const label = title(p.node.id, i);
            const address = masked ? "" : p.node.ip;
            const repeatsAddress = address && (label === address || label === role + " / " + address);
            const caption = repeatsAddress || label === role ? role : role + " · " + label;
            const description = address && !label.includes(address) ? label + " · " + address : label;
            return (
              <g
                key={p.node.id}
                transform={`translate(${p.x},${p.y})`}
                onClick={() => {
                  if (!moved.current) setPick(p.node.id);
                }}
                role="button"
                tabIndex={0}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    setPick(p.node.id);
                  }
                }}
                aria-label={description}
              >
                <title>{description}</title>
                <rect
                  width={graphNodeWidth}
                  height={graphNodeHeight}
                  rx="6"
                  className={node?.id === p.node.id ? "fabric-node fabric-node-selected" : "fabric-node"}
                />
                <svg x="8" y="0" width={graphNodeWidth - 20} height={graphNodeHeight} overflow="hidden">
                  <text y={address ? "17" : "28"} fontSize="12">{graphCaption(caption)}</text>
                  {address && <text y="36" fontSize="14">{address}</text>}
                </svg>
              </g>
            );
          })}
        </g>
      </svg>
      {pages > 1 && (
        <div className="fabric-row">
          <button disabled={page === 0} onClick={() => setPage(page - 1)}>
            上一组
          </button>
          {page + 1} / {pages}
          <button
            disabled={page + 1 >= pages}
            onClick={() => setPage(page + 1)}
          >
            下一组
          </button>
        </div>
      )}
      <Field label="节点详情">
        <select value={node?.id ?? ""} onChange={(e) => select(e.target.value)}>
          <option value="">点选图中节点</option>
          {points.map((p, i) => (
            <option key={p.node.id} value={p.node.id}>
              {title(p.node.id, i)}
            </option>
          ))}
        </select>
      </Field>
      {node && (
        <div className="entry">
          {masked ? (
            "节点信息已打码"
          ) : (
            <>
              <b>{node.label || node.ip}</b>
              <p>
                {[node.ip, node.mac, node.evidence].filter(Boolean).join(" · ")}
              </p>
              {node.ip && (
                <div className="fabric-row">
                  <button onClick={() => onJump("probe", node.ip)}>
                    探测这个地址
                  </button>
                  <button onClick={() => onJump("console", node.ip)}>
                    打开交换机终端
                  </button>
                </div>
              )}
            </>
          )}
        </div>
      )}
    </>
  );
}
