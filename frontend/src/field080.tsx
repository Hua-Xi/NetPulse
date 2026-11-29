import { useEffect, useRef, useState, type ReactNode } from "react";
import { StopFieldAudit } from "../wailsjs/go/main/App";

// Stop user-started network work when its controls leave the page.
export function useFieldTask<T>(job?: string) {
  const alive = useRef(true),
    active = useRef(false);
  const [result, set] = useState<T>(),
    [busy, pending] = useState(false),
    [error, fail] = useState("");
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      if (active.current && job) void StopFieldAudit(job).catch(() => {});
    };
  }, [job]);
  async function run(task: () => Promise<T>) {
    if (active.current) return;
    active.current = true;
    pending(true);
    fail("");
    set(undefined);
    try {
      const value = await task();
      if (alive.current) set(value);
    } catch (e) {
      if (alive.current) fail(String(e));
    } finally {
      active.current = false;
      if (alive.current) pending(false);
    }
  }
  return { result, busy, error, run };
}
export function FieldBox({
  expanded, title,
  children,
}: {
  title: string;
  children: ReactNode;
  expanded?:boolean;
}) {
  return (
    <details open={expanded || undefined} className="panel rel field080">
      <summary>{title}</summary>
      {children}
    </details>
  );
}
export function TaskButtons({
  busy,
  job,
  title,
  error,
}: {
  busy: boolean;
  job?: string;
  title: string;
  error: string;
}) {
  return (
    <>
      <button className="primary" disabled={busy}>
        {busy ? "正在读取…" : title}
      </button>
      {busy && job && (
        <button
          type="button"
          onClick={() => void StopFieldAudit(job).catch(() => {})}
        >
          停止本次检查
        </button>
      )}
      {error && <p role="alert">{error}</p>}
    </>
  );
}
