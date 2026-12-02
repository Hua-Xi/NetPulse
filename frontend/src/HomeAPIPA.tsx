// SPDX-License-Identifier: GPL-3.0-only
import { useCallback, useEffect, useRef, useState } from "react";
import { advancedAPI } from "./Advanced";
import { APIPANotice } from "./APIPANotice";

type Inventory = Awaited<ReturnType<NonNullable<typeof advancedAPI>["NetcardInventory"]>>;

export function HomeAPIPA({ preferredID, activeIndex, openTree }: {
  preferredID?: string; activeIndex?: number; openTree: (index: number) => void;
}) {
  const [inventory, setInventory] = useState<Inventory>();
  const revision = useRef(0);
  const refresh = useCallback(async () => {
    if (!advancedAPI || document.hidden) return;
    const request = ++revision.current;
    try {
      const next = await advancedAPI.NetcardInventory();
      if (request === revision.current) setInventory(next);
    } catch {
      // A previously observed address cannot authorize a change after a failed refresh.
      if (request === revision.current) setInventory(undefined);
    }
  }, []);
  useEffect(() => {
    void refresh();
    const timer = window.setInterval(refresh, 30000);
    window.addEventListener("focus", refresh);
    return () => {
      ++revision.current;
      window.clearInterval(timer);
      window.removeEventListener("focus", refresh);
    };
  }, [refresh]);

  const adapters = inventory?.adapters || [];
  const adapter = preferredID ? adapters.find(a => a.id === preferredID)
    : adapters.find(a => a.index === activeIndex && a.ipv4)
      || adapters.find(a => a.ipv4 && a.wired && a.status === "Up")
      || adapters.find(a => a.ipv4 && a.status === "Up");
  if (!advancedAPI || !inventory || !adapter) return null;
  return <APIPANotice key={adapter.id} api={advancedAPI} adapter={adapter} admin={!!inventory.admin}
    openTree={openTree} refresh={refresh} />;
}
