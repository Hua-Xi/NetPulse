import { useEffect, useRef, useState, type ReactNode } from "react";
export function ChartFrame({
  title,
  controls,
  children,
}: {
  title: string;
  controls?: ReactNode;
  children: ReactNode;
}) {
  const root = useRef<HTMLElement>(null),
    button = useRef<HTMLButtonElement>(null);
  const [expanded, setExpanded] = useState(false),
    [fallback, setFallback] = useState(false);
  useEffect(() => {
    const change = () => {
      setExpanded(document.fullscreenElement === root.current);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setFallback(false);
        button.current?.focus();
      }
    };
    document.addEventListener("fullscreenchange", change);
    if (fallback) window.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("fullscreenchange", change);
      window.removeEventListener("keydown", esc);
    };
  }, [fallback]);
  async function toggle() {
    if (fallback) {
      setFallback(false);
      return;
    }
    if (document.fullscreenElement === root.current) {
      await document.exitFullscreen();
      return;
    }
    try {
      await root.current!.requestFullscreen();
    } catch {
      setFallback(true);
    }
  }
  return (
    <section
      ref={root}
      className={"chart-frame" + (fallback ? " chart-maximized" : "")}
      aria-label={title}
    >
      <header>
        <strong>{title}</strong>
        <div>
          {controls}
          <button
            ref={button}
            className="alpha-switch"
            aria-pressed={expanded || fallback}
            onClick={() => void toggle()}
          >
            {expanded || fallback ? "退出全屏" : "放大全屏"}
          </button>
        </div>
      </header>
      {children}
    </section>
  );
}
