import { useEffect, useRef, useState } from "react";

export type ScanIdentity = { ip: string; mac?: string; serial?: string };

export function rowKey(device: ScanIdentity) {
  const mac = (device.mac || "").trim().toLowerCase().replace(/-/g, ":");
  const valid = /^(?:[a-f0-9]{2}:){5}[a-f0-9]{2}$/.test(mac)
    && mac !== "00:00:00:00:00:00" && (parseInt(mac.slice(0, 2), 16) & 1) === 0;
  return device.ip + "|" + (valid ? mac : (device.serial || "").trim());
}

export function conflictingIPs(rows: ScanIdentity[]) {
  const identities = new Map<string, string>();
  const conflicts = new Set<string>();
  for (const device of rows) {
    const key = rowKey(device);
    if (!device.ip || key === device.ip + "|") continue;
    if (identities.has(device.ip) && identities.get(device.ip) !== key) conflicts.add(device.ip);
    identities.set(device.ip, key);
  }
  return conflicts;
}

type View = { available: boolean; baselineAt?: string; labels?: Record<string, string> };
type API = { ScanArrivalView(id: string, mark: boolean): Promise<View> };

export function useScanArrivals(id?: string) {
  const [saved, save] = useState<{ id: string; view: View }>();
  const [only, select] = useState(false);
  const [error, say] = useState("");
  const request = useRef(0);
  const api = window.go?.main?.App as unknown as API | undefined;

  useEffect(() => {
    const ticket = ++request.current;
    say("");
    if (api && id) {
      api.ScanArrivalView(id, false)
        .then(view => { if (ticket === request.current) save({ id, view }); })
        .catch(e => { if (ticket === request.current) say(String(e)); });
    }
    return () => { request.current++; };
  }, [api, id]);

  const view = saved?.id === id ? saved?.view : undefined;
  const active = !!view?.available && !!view.baselineAt;
  const label = (device: ScanIdentity) => active ? view?.labels?.[rowKey(device)] : "";

  async function mark() {
    if (!id || !api) return;
    const ticket = ++request.current;
    try {
      const view = await api.ScanArrivalView(id, true);
      if (ticket === request.current) {
        save({ id, view });
        select(false);
        say("");
      }
    } catch (e) {
      if (ticket === request.current) say(String(e));
    }
  }

  const controls = id && <div className="rel-toolbar">
    <button disabled={!view?.available} onClick={() => void mark()}>记为当前基线</button>
    <label>
      <input type="checkbox" disabled={!active} checked={active && only}
        onChange={e => select(e.target.checked)} />只看刚接入设备
    </label>
    {active && <small>基线时间 {new Date(view!.baselineAt!).toLocaleString()}</small>}
    {error && <small role="status">{error}</small>}
  </div>;

  return {
    controls, label, only: active && only,
    matches: (device: ScanIdentity) => !active || !only || label(device) === "刚接入"
  };
}
