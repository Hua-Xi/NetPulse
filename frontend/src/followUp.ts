// SPDX-License-Identifier: GPL-3.0-only
export type FieldIssue = {
  id: string; place: string; issue: string; owner: string;
  stage: string; proof: string; createdAt: string; updatedAt: string;
};
export type IssueBoard = { revision: string; items: FieldIssue[] };
export type IssueEdit = { revision: string; item?: FieldIssue; remove: boolean; transfer?:string; replace?:string[] };
export type Finding = { ip: string; issue: string; action: string };
const labels: Record<string, string> = {open:"待处理",retest:"待复测",done:"已复测通过"};
export const stageLabel = (value: string) => labels[value] || "待处理";
export function issueCounts(items: FieldIssue[]) {
  let open = 0, retest = 0, done = 0;
  for (const item of items) {
    if (item.stage === "done") done++;
    else if (item.stage === "retest") retest++;
    else open++;
  }
  return {open,retest,done};
}
export function issueBrief(items: FieldIssue[]) {
  const c = issueCounts(items);
  return "整改记录 " + items.length + " 条，待处理 " + c.open + " 条，待复测 " + c.retest + " 条，已复测通过 " + c.done + " 条。";
}
