import { useCallback, useEffect, useRef, useState } from "react";
import { message, request } from "./api";
import type { MeasureStatus } from "./measureModel";
export default function useMeasures() {
  const [status, setStatus] = useState<MeasureStatus | null>(null),
    [problem, setProblem] = useState("");
  const sequence = useRef(0),
    mounted = useRef(false);
  const refresh = useCallback(async () => {
    const id = ++sequence.current;
    try {
      const next = await request<MeasureStatus>("measure/status");
      if (mounted.current && id === sequence.current) {
        setStatus(next);
        setProblem("");
      }
    } catch (e) {
      if (mounted.current && id === sequence.current) setProblem(message(e));
    }
  }, []);
  useEffect(() => {
    mounted.current = true;
    let timer = 0,
      alive = true;
    async function poll() {
      await refresh();
      if (alive) timer = window.setTimeout(poll, 1200);
    }
    void poll();
    return () => {
      alive = false;
      mounted.current = false;
      window.clearTimeout(timer);
    };
  }, [refresh]);
  return { status, problem, refresh };
}
