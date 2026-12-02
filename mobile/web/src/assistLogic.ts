export type Workflow = {
  name: string;
  steps: { text: string; tool: string }[];
};
export type StepState = "" | "通过" | "异常" | "略过";
const selected = new Map<string, number>();
export function lastWorkflow(site: string) {
  return selected.get(site) ?? 0;
}
export function rememberWorkflow(site: string, book: number) {
  selected.set(site, book);
}
const live = new Map<string, StepState[]>();
export function stepsFor(site: string, book: number, length: number) {
  return [
    ...(live.get(JSON.stringify([site, book])) ||
      Array<StepState>(length).fill("")),
  ];
}
export function markStep(
  site: string,
  book: number,
  step: number,
  state: StepState,
  length: number,
) {
  const rows = stepsFor(site, book, length);
  rows[step] = state;
  live.set(JSON.stringify([site, book]), rows);
  return rows;
}
export function summaryFor(book: Workflow, rows: StepState[]) {
  return book.steps
    .map((s, i) => i + 1 + ". " + s.text + " · " + (rows[i] || "未检查"))
    .join("\n");
}
export function validateModel(model: string) {
  if (
    !/^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,159}$/.test(model) ||
    model.includes("..") ||
    suspectKey(model)
  )
    throw Error("请填写模型标识，密钥需单独输入。");
  return model;
}
function suspectKey(v: string) {
  return /(?:^|[^a-z0-9])(?:sk[-_]|AIza|ghp_|github_pat_|eyJ)[A-Za-z0-9._-]{6,}/i.test(
    v,
  );
}
export function normalizeService(base: string) {
  const s = base.trim();
  if (!s || suspectKey(s) || /[?#\\]/.test(s))
    throw Error("请填写无凭据、查询串和片段的服务地址。");
  const u = new URL(s);
  if (
    u.username ||
    u.password ||
    (u.protocol !== "https:" &&
      !(
        u.protocol === "http:" &&
        /^(127\.\d+\.\d+\.\d+|\[::1\])$/.test(u.hostname)
      ))
  )
    throw Error("AI 服务请使用 HTTPS。本机回环服务可用 HTTP。");
  return u.origin + u.pathname.replace(/\/+$/, "");
}
