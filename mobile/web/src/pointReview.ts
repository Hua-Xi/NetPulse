export type PointRow = {
  ip?:string; serial?:string; name?:string; lookup?:string;
  state:string; deviceIndex:number; media:boolean;
};
export type PointResult = { rows:PointRow[]; extra:number[] };
export type PointIssue = { label:string; reason:string };
export type DisplayDevice = { ip:string; serial?:string; name?:string };

function displayPoint(d:DisplayDevice) {
  return [d.name,d.ip,d.serial].filter(Boolean).join(" · ");
}

export function reviewSummary(result:PointResult, devices:DisplayDevice[], confirmed:boolean[], masked:boolean) {
  const issues:PointIssue[]=[];
  let matched=0, missing=0, conflict=0, unconfirmed=0;
  result.rows.forEach((row,i)=>{
    const label=masked ? "清单第 "+(i+1)+" 行" :
      displayPoint({ip:row.ip || "",name:row.name,serial:row.serial}) || row.lookup || "清单第 "+(i+1)+" 行";
    if(row.state==="已匹配") {
      matched++;
      if (!row.media && !confirmed[row.deviceIndex]) {
        unconfirmed++;
        issues.push({label,reason:"媒体未确认"});
      }
    } else {
      const reason=row.state==="未发现" ? "未发现" : "身份冲突";
      if(reason==="未发现") missing++; else conflict++;
      issues.push({label,reason});
    }
  });
  for(const i of result.extra) {
    if(devices[i]) issues.push({label:masked ? "本轮设备 "+(i+1) : displayPoint(devices[i]),reason:"额外发现"});
  }
  const counts="清单 "+result.rows.length+" 行 · 已匹配 "+matched+" · 未发现 "+missing+" · 身份冲突 "+conflict+
    "。清单外额外发现 "+result.extra.length+" 台。已匹配设备中 "+unconfirmed+" 台媒体未确认。";
  return {counts,issues,copy:[counts,...issues.map(v=>v.reason+" · "+v.label)].join("\n")};
}
