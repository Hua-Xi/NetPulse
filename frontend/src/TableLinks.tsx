import { rawDisplayText, presentedText } from "./sharePrivacy";
import { useEffect, useState } from "react";
import { BrowserOpenURL } from "../wailsjs/runtime/runtime";
import type { Mode } from "./types";
type Row = { ip: string; mac: string };
export function readAddresses(text: string): Row {
  const mac =
    text.match(
      /\b(?:[\da-f]{2}[:-]){5}[\da-f]{2}\b|\b[\da-f]{4}(?:[.-][\da-f]{4}){2}\b/i,
    )?.[0] || "";
  const rest = text.replace(mac, "");
  const ipv4 = rest
    .match(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g)
    ?.find((s) => s.split(".").every((v) => Number(v) <= 255));
  const ipv6 = rest.split(/[^\da-f:]+/i).find((s) => {
    if (!s.includes(":")) return false;
    try {
      return new URL("http://[" + s + "]/").hostname.length > 2;
    } catch {
      return false;
    }
  });
  return { ip: ipv4 || ipv6 || "", mac };
}
export function TableLinks({
  action,
}: {
  action: (page: Mode, ip: string, mac: string) => void;
}) {
  const [menu, setMenu] = useState<Row & { x: number; y: number }>(),
    [toast, setToast] = useState("");
  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(() => setToast(""), 1800);
    return () => clearTimeout(timer);
  }, [toast]);
  useEffect(() => {
    function cell(target: EventTarget | null) {
      return target instanceof Element &&
        !target.closest("button,a,input,label,select,textarea")
        ? target.closest<HTMLElement>("td,th,.asset-host summary")
        : null;
    }
    function click(e: MouseEvent) {
      const node = cell(e.target);
      if (!node || e.button !== 0 || window.getSelection()?.toString()) return;
      const value = readAddresses(rawDisplayText(node));
      if (!value.ip && !value.mac) return;
      const doc = document as Document & {
          caretRangeFromPoint?: (x: number, y: number) => Range | null;
        },
        caret = doc.caretRangeFromPoint?.(e.clientX, e.clientY);
      let exact = "";
      if (caret?.startContainer.nodeType === Node.TEXT_NODE) {
        const str = rawDisplayText(caret.startContainer),
          off = caret.startOffset;
        for (const match of str.matchAll(/[a-f\d:.\-]+/gi)) {
          if (match.index! <= off && off <= match.index! + match[0].length) {
            const r = readAddresses(match[0]);
            exact = r.ip || r.mac;
            break;
          }
        }
      }
      if (!exact && ((value.ip && value.mac) || node.tagName === "SUMMARY"))
        return;
      e.stopPropagation();
      void navigator.clipboard
        .writeText(presentedText(exact || value.ip || value.mac))
        .then(() => setToast("已复制 " + (exact || value.ip || value.mac)))
        .catch(() => setToast("复制失败，请选择地址手动复制"));
    }
    function show(e: MouseEvent) {
      const node = cell(e.target);
      if (!node) return;
      const row = node.closest("tr,summary");
      if (!row) return;
      const v = readAddresses(
        Array.from(row.children).map(rawDisplayText).join(" ") ||
          row.textContent ||
          "",
      );
      if (!v.ip && !v.mac) return;
      e.preventDefault();
      setMenu({
        ...v,
        x: Math.max(8, Math.min(e.clientX, innerWidth - 225)),
        y: Math.max(8, Math.min(e.clientY, innerHeight - 292)),
      });
    }
    document.addEventListener("click", click, true);
    document.addEventListener("contextmenu", show);
    return () => {
      document.removeEventListener("click", click, true);
      document.removeEventListener("contextmenu", show);
    };
  }, []);
  useEffect(() => {
    if (!menu) return;
    function close(e: PointerEvent) {
      if (!(e.target as Element)?.closest("[data-row-menu]"))
        setMenu(undefined);
    }
    function escape(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopImmediatePropagation();
        setMenu(undefined);
      }
    }
    document.addEventListener("pointerdown", close);
    window.addEventListener("keydown", escape, true);
    return () => {
      document.removeEventListener("pointerdown", close);
      window.removeEventListener("keydown", escape, true);
    };
  }, [menu]);
  const actions: [Mode, string][] = [
    ["ping", "测延迟 (Ping)"],
    ["cable", "声光寻线"],
    ["mtr", "追路由 (MTR)"],
    ["monitor", "盯盘 (监控)"],
    ["wol", "唤醒 (WoL)"],
    ["ai", "问 AI"],
  ];
  return (
    <>
      {toast && (
        <div className="copy-toast" role="status">
          {toast}
        </div>
      )}
      {menu && (
        <div
          role="group"
          aria-label="设备快捷操作"
          data-row-menu
          className="row-menu"
          style={{ top: menu.y, left: menu.x }}
        >
          <strong>{menu.ip || menu.mac}</strong>
          {actions.map(([k, s]) => (
            <button
              key={k}
              disabled={k === "wol" ? !menu.mac : k !== "ai" && !menu.ip}
              onClick={() => {
                action(k, menu.ip, menu.mac);
                setMenu(undefined);
              }}
            >
              {s}
            </button>
          ))}
          <button
            disabled={!menu.ip}
            onClick={() => {
              const ip = menu.ip;
              setMenu(undefined);
              BrowserOpenURL(
                "http://" + (ip.includes(":") ? "[" + ip + "]" : ip) + "/",
              );
            }}
          >
            浏览器打开管理后台 ↗
          </button>
        </div>
      )}
    </>
  );
}
