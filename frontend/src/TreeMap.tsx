import { useLayoutEffect, useRef, useState } from "react";

type MapNode = {
  id: string;
  type: string;
  title: string;
  ai_handoff?: boolean;
  choices?: { next: string; label: string }[];
  routes?: { next: string; status?: string; match?: string }[];
};
type MapTree = { start: string; nodes: MapNode[] };
type Position = { x: number; y: number };
type Props =
  | { mode: "edit"; current: string; onSelect: (id: string) => void }
  | { mode?: "run"; current: string; visited: string[]; onRewind: (id: string) => void };

const cardWidth = 216, cardHeight = 78, columnGap = 52, rowGap = 34;
const margin = 24;
const statusText: Record<string, string> = {
  green: "正常", yellow: "留意", red: "异常",
};

function connections(node: MapNode, byID: Map<string, MapNode>) {
  const labels = new Map<string, string[]>();
  function add(next: string, label: string) {
    if (!next || !byID.has(next)) return;
    const group = labels.get(next) || [];
    group.push(label);
    labels.set(next, group);
  }
  for (const route of node.routes || []) {
    const label = [statusText[route.status || ""], route.match].filter(Boolean).join(" · ");
    add(route.next, label || "兜底");
  }
  for (const choice of node.choices || []) add(choice.next, choice.label || "选项");
  return labels;
}

export function layoutTree(tree: MapTree) {
  const byID = new Map(tree.nodes.map(n => [n.id, n]));
  const links = new Map(tree.nodes.map(n => [n.id, connections(n, byID)]));
  const visiting = new Set<string>(), visited = new Set<string>();
  const forward = new Map<string, string[]>(), order: string[] = [];
  function place(id: string) {
    if (!byID.has(id) || visiting.has(id) || visited.has(id)) return;
    visiting.add(id);
    const next: string[] = [];
    for (const dest of links.get(id)!.keys()) {
      if (visiting.has(dest)) continue;
      next.push(dest);
      place(dest);
    }
    forward.set(id, next);
    visiting.delete(id);
    visited.add(id);
    order.push(id);
  }
  place(tree.start);
  const levels = new Map<string, number>([[tree.start, 0]]);
  for (const id of order.reverse()) {
    for (const next of forward.get(id)!) {
      levels.set(next, Math.max(levels.get(next) || 0, levels.get(id)! + 1));
    }
  }
  const orphanColumn = visited.size ? Math.max(...levels.values()) + 1 : 0;
  const columns: MapNode[][] = [];
  for (const node of tree.nodes) {
    const level = visited.has(node.id) ? levels.get(node.id)! : orphanColumn;
    (columns[level] ??= []).push(node);
  }
  const rows = Math.max(1, ...columns.map(c => c.length));
  const positions = new Map<string, Position>();
  columns.forEach((nodes, i) => nodes.forEach((node, j) => positions.set(node.id, {
    x: margin + i * (cardWidth + columnGap),
    y: margin + (j + (rows - nodes.length) / 2) * (cardHeight + rowGap),
  })));
  return {
    visited, links, positions,
    width: 2 * margin + Math.max(1, columns.length) * (cardWidth + columnGap) - columnGap,
    height: 2 * margin + rows * (cardHeight + rowGap) - rowGap,
  };
}

function line(source: Position, dest: Position) {
  const x = source.x + cardWidth, y = source.y + cardHeight / 2;
  const end = dest.y + cardHeight / 2;
  if (dest.x > source.x) {
    const mid = (x + dest.x) / 2;
    return `M ${x} ${y} C ${mid} ${y}, ${mid} ${end}, ${dest.x} ${end}`;
  }
  // Route a self-loop or back edge around the card, including during invalid drafts.
  const lane = Math.min(source.y, dest.y) - 12;
  return `M ${x} ${y} h 12 V ${lane} H ${dest.x - 12} V ${end} h 12`;
}

export function TreeMap(props: Props & { tree: MapTree; busy: boolean }) {
  const { tree, current, busy } = props;
  const { positions, visited: reachable, links, width, height } = layoutTree(tree);
  const editing = props.mode === "edit";
  const viewport = useRef<HTMLDivElement>(null);
  const [visibleWidth, setVisibleWidth] = useState(0);
  useLayoutEffect(() => {
    const el = viewport.current;
    if (!el) return;
    const measure = () => setVisibleWidth(el.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  // Fit the first three columns. More distant branches stay reachable by scrolling.
  const firstThree = 2 * margin + 3 * cardWidth + 2 * columnGap;
  const scale = visibleWidth ? Math.min(1, visibleWidth / Math.min(firstThree, width)) : 1;
  const position = positions.get(current || tree.start);
  const x = position && position.x * scale, y = position && position.y * scale;
  useLayoutEffect(() => {
    const el = viewport.current;
    if (!el || x === undefined || y === undefined) return;
    if (x < el.scrollLeft || x + cardWidth * scale > el.scrollLeft + el.clientWidth)
      el.scrollLeft = x - Math.max(0, (el.clientWidth - cardWidth * scale) / 2);
    if (y < el.scrollTop || y + cardHeight * scale > el.scrollTop + el.clientHeight)
      el.scrollTop = y - Math.max(0, (el.clientHeight - cardHeight * scale) / 2);
  }, [tree.start, current, x, y, scale]);

  const trail = editing ? [] : [...props.visited];
  if (current && trail.at(-1) !== current) trail.push(current);
  return (
    <div ref={viewport} className="tree-map" data-mode={editing ? "edit" : "run"} aria-label="互动路线图" tabIndex={0}>
      <div style={{width: width * scale, height: height * scale, overflow: "hidden"}}>
      <div className="tree-board" style={{ width, height, transform: `scale(${scale})`, transformOrigin: "top left" }}>
        <svg aria-hidden="true" width={width} height={height}>
          {tree.nodes.flatMap(n => Array.from(links.get(n.id)!, ([id, labels]) => {
            const idx = trail.indexOf(n.id);
            return (
              <path key={n.id + ":" + id}
                data-active={editing ? current === n.id : idx >= 0 && trail[idx + 1] === id}
                d={line(positions.get(n.id)!, positions.get(id)!)}><title>{labels.join(" / ")}</title></path>
            );
          }))}
        </svg>
        {tree.nodes.map(n => {
          const p = positions.get(n.id)!;
          const seen = !editing && props.visited.includes(n.id);
          const orphan = !reachable.has(n.id);
          const kind = n.ai_handoff ? "ai" : n.type;
          return (
            <button key={n.id} data-kind={kind} data-visited={editing ? undefined : seen}
              data-orphan={orphan || undefined}
              aria-current={current === n.id ? "step" : undefined}
              aria-pressed={editing ? current === n.id : undefined}
              aria-label={n.title || "未命名卡片"} disabled={busy || (!editing && !seen)}
              onClick={() => props.mode === "edit" ? props.onSelect(n.id) : props.onRewind(n.id)}
              title={seen ? "回到这一步 · " + n.title : n.title}
              style={{ left: p.x, top: p.y, width: cardWidth, height: cardHeight }}>
              <small>
                {kind === "probe" ? "自动检查" : kind === "choice" ? "现场观察" : kind === "ai" ? "AI 会诊" : "结论"}
                {editing && n.id === tree.start && " · 起点"}
                {editing && orphan && " · 未连线"}
              </small>
              <span>{n.title || "未命名卡片"}</span>
              {editing && links.get(n.id)!.size > 0 &&
                <small className="tree-branch-labels">
                  {Array.from(links.get(n.id)!.values()).flat().join(" / ")}
                </small>}
            </button>
          );
        })}
      </div>
      </div>
    </div>
  );
}
