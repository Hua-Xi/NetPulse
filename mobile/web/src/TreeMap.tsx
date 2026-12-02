import { useEffect, useRef } from "react";
import type { Node, Tree } from "./BranchTree";
import { readKeyword } from "./playbookCards";

type Position = { x: number; y: number };
type Branch = { next: string; label: string };
type MapProps = { tree: Tree } & (
  | { mode: "edit"; selectedId: string; onSelect: (id: string) => void }
  | { mode?: "run"; current: string; visited: string[]; busy: boolean; onRewind: (id: string) => void }
);
const statusNames: Record<string, string> = { green: "正常", yellow: "待核对", red: "异常" };

function branches(node: Node): Branch[] {
  if (node.type === "choice") {
    return (node.choices || []).map((choice, i) => ({ next: choice.next, label: choice.label || "选项 " + (i + 1) }));
  }
  if (node.type !== "probe") return [];
  const routes = node.routes || [];
  return routes.map((route, i) => {
    const status = route.status ? (statusNames[route.status] || route.status) : "任意";
    const label = i === routes.length - 1 && !route.status && !route.match ? "兜底"
      : route.match ? status + " · " + readKeyword(route.match) : status;
    return { next: route.next, label };
  });
}

function layout(tree: Tree, links: Map<string, Branch[]>) {
  const visiting = new Set<string>(), visited = new Set<string>();
  const order: string[] = [];
  function place(id: string) {
    if (!links.has(id) || visiting.has(id) || visited.has(id)) return;
    visiting.add(id);
    for (const edge of links.get(id)!) place(edge.next);
    visiting.delete(id);
    visited.add(id);
    order.push(id);
  }
  place(tree.start);

  // Reverse postorder keeps merges beyond their parents. Draft back-edges
  // still draw, but they must not push an already placed node into a new column.
  const columns: Node[][] = [], levels = new Map<string, number>();
  const placed = new Set<string>();
  let deepest = -1;
  order.reverse().forEach(id => {
    const level = levels.get(id) || 0;
    levels.set(id, level);
    deepest = Math.max(deepest, level);
    placed.add(id);
    for (const edge of links.get(id)!) {
      if (!placed.has(edge.next)) levels.set(edge.next, Math.max(level + 1, levels.get(edge.next) || 0));
    }
  });
  for (const node of tree.nodes) {
    const level = levels.has(node.id) ? levels.get(node.id)! : deepest + 1;
    (columns[level] || (columns[level] = [])).push(node);
  }
  return { columns, reachable: visited };
}

function connector(p: Position, q: Position, width: number, height: number, offset: number) {
  const x = p.x + width, y = p.y + height / 2 + offset, end = q.y + height / 2;
  if (q.x > p.x) {
    const mid = (x + q.x) / 2;
    return `M ${x} ${y} C ${mid} ${y}, ${mid} ${end}, ${q.x} ${end} m -5 -3 l 5 3 -5 3`;
  }
  if (q.x === p.x && q.y !== p.y) {
    // Links within the orphan column run around its right edge.
    const rail = x + 20;
    return `M ${x} ${y} C ${rail} ${y}, ${rail} ${end}, ${x} ${end} m 5 -3 l -5 3 5 3`;
  }
  // A temporary cycle or self-loop returns via the free space above the card.
  const targetX = q.x + width / 2, railY = Math.min(p.y, q.y) - 10;
  return `M ${x} ${y} H ${x + 10} V ${railY} H ${targetX} V ${q.y} m -3 -5 l 3 5 3 -5`;
}

export function TreeMap(props: MapProps) {
  const { tree } = props;
  const edit = props.mode === "edit";
  const cardWidth = edit ? 174 : 188, cardHeight = edit ? 88 : 58;
  const columnGap = 44, rowGap = 18, padX = 10, padY = 16;
  const nodes = new Map(tree.nodes.map(n => [n.id, n]));
  const links = new Map<string, Branch[]>();
  tree.nodes.forEach(n => links.set(n.id, branches(n).filter(edge => !!edge.next && nodes.has(edge.next))));
  const { columns, reachable } = layout(tree, links);
  const positions = new Map<string, Position>();
  const rowCount = columns.reduce((max, column) => Math.max(max, column.length), 0);
  columns.forEach((column, i) => column.forEach((n, j) => {
    // Anchor the start in view when a wide edit draft has many unlinked cards.
    const row = edit ? j : j + (rowCount - column.length) / 2;
    positions.set(n.id, { x: padX + i * (cardWidth + columnGap), y: padY + row * (cardHeight + rowGap) });
  }));
  const width = Math.max(0, columns.length * (cardWidth + columnGap) - columnGap) + padX + 24;
  const height = Math.max(0, rowCount * (cardHeight + rowGap) - rowGap) + 2 * padY;
  const trail = edit ? [] : props.visited.slice();
  if (!edit && props.current && trail[trail.length - 1] !== props.current) trail.push(props.current);
  const selectedBranches = edit ? links.get(props.selectedId) || [] : [];
  const viewport = useRef<HTMLDivElement>(null);
  const selected = edit ? positions.get(props.selectedId) : undefined;
  const selectedX = selected?.x, selectedY = selected?.y;
  useEffect(() => {
    const view = viewport.current;
    if (!view || selectedX === undefined || selectedY === undefined) return;
    if (selectedX - padX < view.scrollLeft) view.scrollLeft = selectedX - padX;
    else if (selectedX + cardWidth + padX > view.scrollLeft + view.clientWidth)
      view.scrollLeft = selectedX + cardWidth + padX - view.clientWidth;
    if (selectedY - padY < view.scrollTop) view.scrollTop = selectedY - padY;
    else if (selectedY + cardHeight + padY > view.scrollTop + view.clientHeight)
      view.scrollTop = selectedY + cardHeight + padY - view.clientHeight;
  }, [selectedX, selectedY, cardWidth, cardHeight]);

  return <div ref={viewport} className="tree-map" data-mode={edit ? "edit" : "run"}
    aria-label={edit ? "排障树流程图" : "互动路线图"} tabIndex={0}>
    <div className="tree-board" style={{ width, height }}>
      <svg aria-hidden="true" width={width} height={height}>
        {tree.nodes.map(n => {
          const p = positions.get(n.id)!;
          const outgoing = links.get(n.id)!;
          return outgoing.map((edge, i) => {
            const idx = trail.indexOf(n.id);
            const active = edit ? props.selectedId === n.id : idx >= 0 && trail[idx + 1] === edge.next;
            const offset = (i - (outgoing.length - 1) / 2) * Math.min(7, cardHeight / (outgoing.length + 1));
            return <path key={i} data-from={n.id} data-to={edge.next} data-active={active}
              d={connector(p, positions.get(edge.next)!, cardWidth, cardHeight, offset)}>
              <title>{edge.label + " → " + nodes.get(edge.next)!.title}</title>
            </path>;
          });
        })}
      </svg>
      {tree.nodes.map(n => {
        const p = positions.get(n.id)!;
        const kind = n.type === "ending" && (n.ai_handoff || n.steps?.[0] === "ai_handoff") ? "ai_handoff" : n.type;
        const seen = !edit && props.visited.indexOf(n.id) >= 0;
        const orphan = !reachable.has(n.id);
        const label = n.title || "未命名节点";
        const incoming = selectedBranches.filter(edge => edge.next === n.id);
        const hints = incoming.length ? "← " + incoming.map(edge => edge.label).join(" / ")
          : links.get(n.id)!.map(edge => edge.label).join(" / ");
        return <button type="button" key={n.id} data-node-id={n.id} data-kind={kind} data-visited={seen}
          data-orphan={edit && orphan} aria-pressed={edit ? props.selectedId === n.id : undefined}
          aria-current={!edit && props.current === n.id ? "step" : undefined}
          aria-label={label} disabled={!edit && (props.busy || !seen)}
          onClick={() => edit ? props.onSelect(n.id) : props.onRewind(n.id)}
          title={seen ? "回到这一步 · " + label : label} style={{ left: p.x, top: p.y, width: cardWidth, height: cardHeight }}>
          <small className="tree-kind">{kind === "probe" ? "自动检查" : kind === "choice" ? (edit ? "人工观察" : "到场看一眼") : kind === "ai_handoff" ? "AI 会诊" : "结论"}</small>
          {edit && n.id === tree.start && <small className="tree-badge">起点</small>}
          {edit && orphan && <small className="tree-orphan">未连线</small>}
          <span className="tree-title">{label}</span>
          {edit && hints && <small className="tree-hint" title={hints}>{hints}</small>}
        </button>;
      })}
    </div>
  </div>;
}
