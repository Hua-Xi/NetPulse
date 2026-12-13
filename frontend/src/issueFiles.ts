// SPDX-License-Identifier: GPL-3.0-only
import { PickRectificationFile, ExportRectificationFile, PreviewRectifications } from "../wailsjs/go/main/App";
import type { IssuePreview } from "./IssueTransfer";

export const pickIssues=PickRectificationFile;
export async function exportIssues(revision:string) {
  return await ExportRectificationFile(revision) ? "整改单已保存，可通过跨端直传发送。" : "已取消保存。";
}
export function previewIssues(revision:string,data:string):Promise<IssuePreview> {
  return PreviewRectifications(revision,data);
}
