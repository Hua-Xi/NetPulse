// SPDX-License-Identifier: GPL-3.0-only
import { native, request } from "./api";
import type { Tree } from "./BranchTree";

export const playbookKey = "netpulse.branch-trees";
type Receipt = {matches:string[]|null; names:string[]|null; duplicates:number; issues:string[]|null};
type Result = {matches:string[]; trees:Tree[]; names:string[]; duplicates:number; issues:string[]};
function array(raw:string):Tree[] {
  const items=JSON.parse(raw);
  if(!Array.isArray(items)) throw Error("旧版剧本库格式异常，原记录已保留");
  return items as Tree[];
}
export function usesAppLibrary() {
  return typeof window.NetPulseNative?.getLegacyPlaybooks === "function";
}
export function currentOriginTrees():Tree[] {
  return array(localStorage.getItem(playbookKey)||"[]");
}
export async function loadLibrary():Promise<Tree[]> {
  return usesAppLibrary() ? request<Tree[]>("trees/library") : currentOriginTrees();
}
export async function mergeLibrary(trees:Tree[], builtins:Tree[], original?:Tree, legacy=false):Promise<Result> {
  const names:string[]=[], matches:string[]=[], issues:string[]=[];
  let duplicates=0;
  if(usesAppLibrary()){
    const base=original ? await request<string>("trees/digest",original) : undefined;
    for(let i=0;i<trees.length;i+=16){
      const result=await request<Receipt>("trees/library/merge",{trees:trees.slice(i,i+16),base,legacy});
      matches.push(...(result.matches||[]));names.push(...(result.names||[]));issues.push(...(result.issues||[]));
      duplicates+=result.duplicates;
    }
    return {trees:await loadLibrary(),names,matches,issues,duplicates};
  }
  const local=currentOriginTrees();
  for(const item of trees){
    let tree=item;
    if(original){
      const pos=local.map(t=>t.name).indexOf(original.name);
      if(pos<0||JSON.stringify(local[pos])!==JSON.stringify(original)) throw Error("已打开的剧本有更新，请重新打开或改名另存");
      local[pos]=tree;names.push(tree.name);continue;
    }
    const known=builtins.concat(local);
    for(let copy=2;;copy++){
      const existing=known.filter(t=>t.name===tree.name)[0];
      if(!existing){local.push(tree);names.push(tree.name);break;}
      if(JSON.stringify(existing)===JSON.stringify(tree)){matches.push(tree.name);duplicates++;break;}
      tree={...item,name:item.name.slice(0,32)+"（副本 "+copy+"）"};
    }
  }
  if(names.length) localStorage.setItem(playbookKey,JSON.stringify(local));
  return {trees:currentOriginTrees(),names,matches,issues,duplicates};
}

// An Android acknowledgement always follows the Go write and a read from the committed library.
// A failed or partial batch keeps its original source available for another migration attempt.
export async function migratePlaybooks():Promise<{trees:Tree[];issues:string[]}> {
  if(!usesAppLibrary())return {trees:await loadLibrary(),issues:[]};
  const bridge=native(), issues:string[]=[];
  let old:string|null=null;
  try{old=localStorage.getItem(playbookKey);}catch{/* No confirmed entries in this source. Native migration checks the stored profiles. */}
  if(old){
    try{
      const result=await mergeLibrary(array(old),[],undefined,true);
      issues.push(...result.issues);
      if(!result.issues.length && localStorage.getItem(playbookKey)===old)localStorage.removeItem(playbookKey);
    }catch(error){issues.push(error instanceof Error?error.message:"当前来源的剧本迁移失败");}
  }
  const items=array(bridge.getLegacyPlaybooks!()||"[]");
  if(items.length){
    const result=await mergeLibrary(items,[],undefined,true);
    issues.push(...result.issues);
    if(!result.issues.length && !bridge.ackLegacyPlaybooks?.())issues.push("已写入剧本库，旧版来源将在下次打开时再次核对。");
  }
  const status=bridge.getLegacyPlaybookStatus?.();
  if(status)issues.push(status);
  return {trees:await loadLibrary(),issues};
}
