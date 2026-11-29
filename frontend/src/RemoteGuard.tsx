import { Dialog } from "./Dialog";
import { useEffect, useRef, useState } from "react";
import {
  ConfirmNetworkNormal,
  NetcardGuardStatus,
} from "../wailsjs/go/main/App";

type Guard = Awaited<ReturnType<typeof NetcardGuardStatus>>;

export function RemoteGuard({
  refresh,
  revision,
}: {
  refresh: () => Promise<void>;
  revision: number;
}) {
  const [guard, setGuard] = useState<Guard>(),
    [error, setError] = useState(""),
    [confirming, setConfirming] = useState(false);
  const [dismissed, setDismissed] = useState("");
  const [now, setNow] = useState(Date.now);
  const previous = useRef<Guard>(),
    reload = useRef(refresh);
  reload.current = refresh;
  useEffect(() => {
    let mounted = true,
      timer = 0;
    async function poll() {
      let delay = 1400;
      try {
        const latest = await NetcardGuardStatus();
        if (!mounted) return;
        setGuard(latest);
        setNow(Date.now());
        setError("");
        if (latest?.state === "pending") delay = 350;
        if (
          previous.current?.state === "pending" &&
          latest?.state === "restored"
        )
          void reload.current().catch((e) => setError(String(e)));
        previous.current = latest;
      } catch (e) {
        if (mounted) setError(String(e));
      }
      if (mounted) timer = window.setTimeout(poll, delay);
    }
    void poll();
    return () => {
      mounted = false;
      clearTimeout(timer);
    };
  }, [revision]);
  if (!guard?.backupId && !error) return null;
  const waiting = guard?.state === "pending";
  const seconds = waiting
    ? Math.max(0, Math.ceil((guard.deadlineMs - now) / 1000))
    : 0;
  const controls = waiting && (
    <>
      <p>
        {guard.adapter} · {seconds} 秒后将还原修改前的配置。
      </p>
      <button
        disabled={confirming || !seconds}
        onClick={async () => {
          setConfirming(true);
          try {
            await ConfirmNetworkNormal(guard.backupId);
            setGuard(await NetcardGuardStatus());
            setError("");
          } catch (e) {
            setError(String(e));
          } finally {
            setConfirming(false);
          }
        }}
      >
        确认网络正常
      </button>
    </>
  );
  return (
    <>
      <section
        className={
          "overview-bar " +
          (waiting || guard?.state === "failed" ? "warn" : "info")
        }
        aria-label="防失联保护"
      >
        {waiting ? (
          <>
            <strong>防失联保护已开启</strong>
            {dismissed === guard.backupId && controls}
          </>
        ) : guard?.state === "confirmed" ? (
          <strong>网络已确认，当前配置已保留</strong>
        ) : (
          <strong>{guard?.detail}</strong>
        )}
        {error && <span role="alert">{error}</span>}
      </section>
      {waiting && dismissed !== guard.backupId && (
        <Dialog
          title="远程连接是否正常？"
          close={() => setDismissed(guard.backupId)}
        >
          {controls}
          <button onClick={() => setDismissed(guard.backupId)}>
            等待自动还原
          </button>
        </Dialog>
      )}
    </>
  );
}
