export type FabricNode = {
  id: string;
  parent: string;
  peer?: string;
  ip: string;
  mac: string;
  label: string;
  evidence: string;
  manual?: boolean;
  fog?: boolean;
};
export type Graph = { nodes: Record<string, FabricNode> };
export type Point = { x: number; y: number };
export type Pose = Point & { scale: number };
export const graphNodeWidth = 148;
export const graphNodeHeight = 48;
const graphPadding = 12;

// Reserve room for an ellipsis and count wide glyphs twice. The SVG
// viewport also clips the caption to preserve padding with fallback fonts.
export function graphCaption(text: string): string {
  let units = 0;
  let caption = "";
  for (const char of Array.from(text)) {
    units += /^[\u0000-\u007f]$/.test(char) ? 1 : 2;
    if (units > 18) return caption + "…";
    caption += char;
  }
  return caption;
}

export function moveView(
  view: Pose,
  start: Point,
  end: Point,
  factor = 1,
): Pose {
  const scale = Math.max(Math.min(0.15, view.scale), Math.min(4, view.scale * factor));
  return {
    scale,
    x: end.x - ((start.x - view.x) * scale) / view.scale,
    y: end.y - ((start.y - view.y) * scale) / view.scale,
  };
}
export function fitGraph(width: number, height: number, bounds: Point): Pose {
  const scale = Math.min(1, width / bounds.x, height / bounds.y);
  return {
    x: (width - bounds.x * scale) / 2,
    y: (height - bounds.y * scale) / 2,
    scale,
  };
}

export function graphPage(graph: Graph, page: number) {
  // Ordering is stable across renders. Imported deeply nested graphs never recurse in JS.
  const nodes = Object.keys(graph.nodes)
    .sort()
    .map((id) => graph.nodes[id]);
  const children = new Map<string, FabricNode[]>();
  const roots = nodes.filter((n) => !n.parent || !graph.nodes[n.parent]);
  for (const n of nodes) {
    const siblings = children.get(n.parent) || [];
    siblings.push(n);
    children.set(n.parent, siblings);
  }
  const order = roots.map((n) => ({ node: n, depth: 0 }));
  for (let i = 0; i < order.length; i++) {
    const entry = order[i];
    for (const n of children.get(entry.node.id) || [])
      order.push({ node: n, depth: entry.depth + 1 });
  }
  const pages = Math.max(1, Math.ceil(order.length / 60)),
    slice = order.slice(
      Math.min(pages - 1, page) * 60,
      (Math.min(pages - 1, page) + 1) * 60,
    );
  // Retain the parent of each entry on later pages so its observed link remains visible.
  const extra = new Set(slice.map((v) => v.node.id));
  for (const { node } of slice) {
    if (node.parent) extra.add(node.parent);
    if (node.peer) extra.add(node.peer);
  }
  const visible = order.filter((v) => extra.has(v.node.id));
  const depths = Array.from(new Set(visible.map((v) => v.depth))).sort(
    (a, b) => a - b,
  );
  const rows = new Map<number, number>();
  const points = visible.map(({ node, depth }) => {
    const row = rows.get(depth) || 0;
    rows.set(depth, row + 1);
    return {
      node,
      x: graphPadding + depths.indexOf(depth) * (graphNodeWidth + 28),
      y: graphPadding + row * (graphNodeHeight + 10),
    };
  });
  const bounds = {
    x: Math.max(graphNodeWidth, ...points.map((p) => p.x + graphNodeWidth)) + graphPadding,
    y: Math.max(graphNodeHeight, ...points.map((p) => p.y + graphNodeHeight)) + graphPadding,
  };
  return { points, pages, bounds };
}
export function credentialScope(
  site: string,
  ip: string,
  version: string,
  write = false,
) {
  return JSON.stringify([
    site,
    ip.trim().toLowerCase(),
    version,
    write ? "write" : "read",
  ]);
}

export function nodeRole(n: FabricNode) {
  if (n.id === "this-computer") return "本机";
  if (n.id.startsWith("port/")) return "端口";
  if (n.evidence.includes("本地网关")) return "网关";
  if (n.evidence.includes("SNMP 系统信息")) return "交换机";
  if (n.evidence.startsWith("FDB ")) return "终端 · FDB";
  if (n.evidence.startsWith("LLDP")) return "邻居 · LLDP";
  return "设备";
}
