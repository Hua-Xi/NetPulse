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
type DecisionLabels = { cancel: string; confirm: string };
type LeaveCheck = () => Promise<boolean>;
const PageExit = createContext<{ current: LeaveCheck | null } | null>(null);
export const usePageExit = () => useContext(PageExit);
const Context = createContext<(message: string, labels?: DecisionLabels) => Promise<boolean>>(
  async () => false,
);
export const useDecision = () => useContext(Context);
export function DecisionProvider({ children }: { children: ReactNode }) {
  const exit = useRef<LeaveCheck | null>(null);
  const [question, ask] = useState<{ message: string; labels?: DecisionLabels }>();
  const pending = useRef<(value: boolean) => void>();
  const decide = useCallback((v: boolean) => {
    pending.current?.(v);
    pending.current = undefined;
    ask(undefined);
  }, []);
  const request = useCallback(
    (message: string, labels?: DecisionLabels) =>
      new Promise<boolean>((resolve) => {
        if (pending.current) {
          resolve(false);
          return;
        }
        pending.current = resolve;
        ask({ message, labels });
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
      <PageExit.Provider value={exit}>{children}</PageExit.Provider>
      {question && (
        <Dialog title="确认操作" close={() => decide(false)}>
          <p>{question.message}</p>
          <footer>
            <button autoFocus onClick={() => decide(false)}>
              {question.labels?.cancel || "取消"}
            </button>
            <button className="button primary" onClick={() => decide(true)}>
              {question.labels?.confirm || "确认执行"}
            </button>
          </footer>
        </Dialog>
      )}
    </Context.Provider>
  );
}
