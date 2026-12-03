import { useEffect, useRef, type ReactNode } from "react";
import "./cctv.css";

export default function Confirmation({
  title,
  children,
  cancel,
  submit,
  cancelLabel = "取消",
  submitLabel = "确认执行",
}: {
  title: string;
  children: ReactNode;
  cancel: () => void;
  submit?: () => void;
  cancelLabel?: string;
  submitLabel?: string;
}) {
  const box = useRef<HTMLDivElement>(null);
  const cancelRef = useRef(cancel);
  cancelRef.current = cancel;
  useEffect(() => {
    const old = document.activeElement;
    box.current?.querySelector("button")?.focus();
    const handle = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        cancelRef.current();
      }
      if (e.key === "Tab") {
        const buttons = box.current?.querySelectorAll("button");
        if (!buttons?.length) return;
        const next = e.shiftKey ? buttons[buttons.length - 1] : buttons[0];
        const last = e.shiftKey ? buttons[0] : buttons[buttons.length - 1];
        if (document.activeElement === last) {
          e.preventDefault();
          next.focus();
        }
      }
    };
    document.addEventListener("keydown", handle);
    return () => {
      document.removeEventListener("keydown", handle);
      if (old instanceof HTMLElement) old.focus();
    };
  }, []);
  return (
    <div className="cctv-shade">
      <div
        className="cctv-dialog"
        ref={box}
        role="dialog"
        aria-modal="true"
        aria-label={title}
      >
        <h3>{title}</h3>
        {children}
        <div className="cctv-wrap">
          <button onClick={cancel}>{cancelLabel}</button>
          {submit && <button onClick={submit}>{submitLabel}</button>}
        </div>
      </div>
    </div>
  );
}
