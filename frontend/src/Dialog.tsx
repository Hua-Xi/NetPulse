import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
export function Dialog({
  title,
  close,
  children,
}: {
  title: string;
  close: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null),
    id = useId();
  useLayoutEffect(() => {
    const el = ref.current!,
      prior = document.activeElement;
    el.showModal();
    el.querySelector<HTMLElement>("[data-initial-focus]")?.focus();
    return () => {
      el.close();
      if (prior instanceof HTMLElement && prior.isConnected) prior.focus();
    };
  }, []);
  return (
    <dialog
      ref={ref}
      className="np-dialog"
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      onClick={(e) => {
        if (e.target === ref.current) {
          const r = ref.current!.getBoundingClientRect();
          if (
            e.clientX < r.left ||
            e.clientX > r.right ||
            e.clientY < r.top ||
            e.clientY > r.bottom
          )
            close();
        }
      }}
    >
      <header>
        <h2 id={id}>{title}</h2>
        <button aria-label="关闭弹窗" onClick={close}>
          ×
        </button>
      </header>
      {children}
    </dialog>
  );
}
const Context = createContext<(message: string) => Promise<boolean>>(
  async () => false,
);
export const useDecision = () => useContext(Context);
export function DecisionProvider({ children }: { children: ReactNode }) {
  const [question, ask] = useState("");
  const pending = useRef<(value: boolean) => void>();
  const decide = useCallback((v: boolean) => {
    pending.current?.(v);
    pending.current = undefined;
    ask("");
  }, []);
  const request = useCallback(
    (q: string) =>
      new Promise<boolean>((resolve) => {
        if (pending.current) {
          resolve(false);
          return;
        }
        pending.current = resolve;
        ask(q);
      }),
    [],
  );
  useEffect(
    () => () => {
      pending.current?.(false);
    },
    [],
  );
  return (
    <Context.Provider value={request}>
      {children}
      {question && (
        <Dialog title="确认操作" close={() => decide(false)}>
          <p>{question}</p>
          <footer>
            <button autoFocus onClick={() => decide(false)}>
              取消
            </button>
            <button className="button primary" onClick={() => decide(true)}>
              确认执行
            </button>
          </footer>
        </Dialog>
      )}
    </Context.Provider>
  );
}
