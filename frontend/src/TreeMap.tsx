type MapNode = {
  id: string;
  type: string;
  title: string;
  choices?: { next: string }[];
  routes?: { next: string }[];
};
type MapTree = { start: string; nodes: MapNode[] };

type Position = { x: number; y: number };
const cardWidth = 216,
  cardHeight = 74,
  columnGap = 44,
  rowGap = 18;
export function TreeMap({
  tree,
  current,
  visited,
  busy,
  onRewind,
}: {
  tree: MapTree;
  current: string;
  visited: string[];
  busy: boolean;
  onRewind: (id: string) => void;
}) {
  const byID = new Map(tree.nodes.map((n) => [n.id, n]));
  const levels = new Map<string, number>();
  function place(id: string, depth: number, path: Set<string>) {
    if (!byID.has(id) || path.has(id)) return;
    if ((levels.get(id) ?? -1) >= depth) return;
    levels.set(id, depth);
    const visitedPath = new Set(path).add(id);
    for (const edge of edges(byID.get(id)!))
      place(edge.next, depth + 1, visitedPath);
  }
  place(tree.start, 0, new Set());
  const columns: MapNode[][] = [];
  for (const node of tree.nodes)
    (columns[levels.get(node.id) ?? 0] ??= []).push(node);
  const positions = new Map<string, Position>();
  const rowCount = Math.max(...columns.map((c) => c.length));
  columns.forEach((nodes, i) =>
    nodes.forEach((n, j) => {
      positions.set(n.id, {
        x: 4 + i * (cardWidth + columnGap),
        y: 4 + (j + (rowCount - nodes.length) / 2) * (cardHeight + rowGap),
      });
    }),
  );
  const trail = [...visited];
  if (current && trail.at(-1) !== current) trail.push(current);
  const width = columns.length * (cardWidth + columnGap) - columnGap + 24;
  const height = rowCount * (cardHeight + rowGap) - rowGap + 8;
  function edges(node: MapNode) {
    return [...(node.routes || []), ...(node.choices || [])];
  }
  return (
    <div className="tree-map" aria-label="互动路线图" tabIndex={0}>
      <div className="tree-board" style={{ width, height }}>
        <svg aria-hidden="true" width={width} height={height}>
          {tree.nodes.flatMap((n) => {
            const p = positions.get(n.id)!;
            return [...new Set(edges(n).map((e) => e.next))]
              .filter((id) => positions.has(id))
              .map((id) => {
                const q = positions.get(id)!,
                  x = p.x + cardWidth,
                  y = p.y + cardHeight / 2,
                  end = q.y + cardHeight / 2,
                  mid = (x + q.x) / 2;
                const idx = trail.indexOf(n.id);
                return (
                  <path
                    key={n.id + "-" + id}
                    data-active={idx >= 0 && trail[idx + 1] === id}
                    d={`M ${x} ${y} C ${mid} ${y}, ${mid} ${end}, ${q.x} ${end}`}
                  />
                );
              });
          })}
        </svg>
        {tree.nodes.map((n) => {
          const p = positions.get(n.id)!,
            seen = visited.includes(n.id);
          return (
            <button
              key={n.id}
              data-kind={n.type}
              data-visited={seen}
              aria-current={current === n.id ? "step" : undefined}
              aria-label={n.title}
              disabled={busy || !seen}
              onClick={() => onRewind(n.id)}
              title={seen ? "回到这一步 · " + n.title : n.title}
              style={{
                left: p.x,
                top: p.y,
                width: cardWidth,
                height: cardHeight,
              }}
            >
              <small>
                {n.type === "probe"
                  ? "自动检查"
                  : n.type === "choice"
                    ? "到场看一眼"
                    : "结论"}
              </small>
              <span>{n.title}</span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
