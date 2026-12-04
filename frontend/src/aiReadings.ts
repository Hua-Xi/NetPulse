// SPDX-License-Identifier: GPL-3.0-only

const measurable = /^(?:count|total|devices|online|offline|sent|received|attempts|lost|unknown|timeout|loss|success|failed|open|closed|up|down|alerts|warnings|errors|new|added|removed|changed|before|after|repeated|unlisted|missing|conflicts|conflictcount|interfaces|defaultRoutes|routeCount|frames|events|marks|nodes|links|edges|hops|ports|neighbors|rows|samples|devicestotal|avg|p90|p95|avgms|rttms|minms|maxms|p95ms|p90ms|latencyms|jitterms|losspercent|lossrate|ms|mbps|bytes|w|lengthm|opticalbudget|mtu|payloadsize|ceilingReached|verified|prefix|addresses|rtt|days|trusted|matched|httpstatus|mask|bits|packetloss|responses|reachable|rounds|active|speedmbps|gatewayms|temperaturec|poew|retentiondays|videombps|freeslots|usedslots)$/i;
const trackedEnum = /^(?:ok|passed|up|down|error|failed|warn|warning|unknown|skipped|cancelled|completed|offline|online|running|timeout|open|closed|filtered|flapping|refused|reachable|icmp|tcp|udp|dns|http|https|arp|snmp|tls|onvif|rtsp|true|false)$/i;

// Summarize the public measurement packet structurally. Keys form a small allowlist.
// Never forward free text, arbitrary keys, credentials, configured identifiers or packet excerpts.
export function summarizeReadings(value: unknown): string {
  const rows: string[] = [];
  function visit(item: unknown, label: string, depth: number) {
    if (rows.length >= 28 || depth > 6 || item == null) return;
    if (Array.isArray(item)) {
      if (!label || measurable.test(label)) rows.push((label || "结果条目") + " · " + item.length + " 项");
      item.slice(0, 4).forEach(v => visit(v, label, depth+1));
    } else if (typeof item === "object") {
      ["stats","result","data","devices","changes","interfaces","results","metrics","summary"].forEach(key=>{
        if (Object.prototype.hasOwnProperty.call(item,key)) visit((item as Record<string,unknown>)[key],key,depth+1);
      });
      Object.keys(item).filter(key=>measurable.test(key) &&
        ["devices","interfaces"].indexOf(key)<0).forEach(key=>visit((item as Record<string,unknown>)[key],key,depth+1));
    } else if (measurable.test(label) &&
        (typeof item === "boolean" || (typeof item === "number" && Number.isFinite(item)) || (typeof item === "string" && trackedEnum.test(item)))) {
      rows.push(label + " · " + String(item));
    }
  }
  visit(value,"",0);
  return rows.join("\n");
}
