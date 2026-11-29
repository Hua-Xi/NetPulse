import { useLayoutEffect } from "react";

// Match complete addresses. Keep timestamps, version strings and ordinary identifiers intact.
const macPattern =
  /(?<![\da-f:])(?:[\da-f]{2}(?:[:-][\da-f]{2}){5}|[\da-f]{4}(?:[.-][\da-f]{4}){2}|[\da-f]{12})(?![\da-f:])/gi;
const ipv4Pattern = /(?<!\d)(?:\d{1,3}\.){3}\d{1,3}(?!\d)/g;
const ipv6Pattern =
  /(?<![a-z\d:.])(?:[a-f\d]{0,4}:){2,}(?:[a-f\d:.]*[a-f\d]|:)?(?:%[\w.-]+)?(?![a-z\d:])/gi;
export function maskAddresses(value: string): string {
  return value
    .replace(/\\\\[^\\\s]+\\[^\\\s]+/g,"共享主机/共享目录")
    .replace(
      macPattern,
      (mac) =>
        mac
          .replace(/[^a-f\d]/gi, "")
          .slice(0, 6)
          .match(/../g)!
          .join(":") + ":**:**:**",
    )
    .replace(ipv6Pattern, (ip) => {
      const host = ip.split("%")[0];
      try {
        const canonical = new URL("http://[" + host + "]/").hostname.slice(
          1,
          -1,
        );
        const prefix = canonical.split(":");
        return (prefix[0] || "0") + ":" + (prefix[1] || "0") + ":*:*";
      } catch {
        return ip;
      }
    })
    .replace(ipv4Pattern, (ip) =>
      ip.split(".").every((n) => +n <= 255)
        ? ip.split(".").slice(0, 2).join(".") + ".*.*"
        : ip,
    );
}

type Pair = { raw: string; masked: string };
const textCache = new WeakMap<Text, Pair>();
export function rawDisplayText(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) {
    const pair = textCache.get(node as Text);
    return pair && pair.masked === node.nodeValue
      ? pair.raw
      : node.nodeValue || "";
  }
  return Array.from(node.childNodes, rawDisplayText).join("");
}
export function presentedText(s: string) {
  return document.documentElement.dataset.shareMask === "on"
    ? maskAddresses(s)
    : s;
}

const formSelector =
  "input:not([type=password]):not([type=checkbox]):not([type=radio]):not([type=file]),textarea";
const attrs = ["title", "placeholder", "aria-label", "alt"] as const;
type Field = HTMLInputElement | HTMLTextAreaElement;
function escapeXML(s: string) {
  return s
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

// Form values stay in React and the native controls. Only their painted text changes.
function paintField(field: Field) {
  const text = maskAddresses(field.value);
  if (text === field.value) {
    field.removeAttribute("data-masked-field");
    field.style.removeProperty("--masked-value");
    return;
  }
  const style = getComputedStyle(field),
    height = parseFloat(style.lineHeight) || 20;
  const lines = text.split(/\r?\n/).slice(0, 60);
  const svg =
    '<svg xmlns="http://www.w3.org/2000/svg" width="1800" height="' +
    Math.ceil(height * lines.length + 4) +
    '"><g fill="' +
    style.getPropertyValue("--ink").trim() +
    '" font-family="Segoe UI,Microsoft YaHei,sans-serif" font-size="' +
    parseFloat(style.fontSize) +
    '">' +
    lines
      .map(
        (line, i) =>
          '<text x="0" y="' +
          height * (i + 0.77) +
          '">' +
          escapeXML(line) +
          "</text>",
      )
      .join("") +
    "</g></svg>";
  field.setAttribute("data-masked-field", "");
  field.style.setProperty(
    "--masked-value",
    'url("data:image/svg+xml,' + encodeURIComponent(svg) + '")',
  );
}
export function useSharePrivacy(on: boolean) {
  useLayoutEffect(() => {
    if (!on) return;
    const root = document.documentElement;
    root.dataset.shareMask = "on";
    const titles = new WeakMap<Element, Map<string, Pair>>();
    const implicit = new WeakMap<HTMLOptionElement, string>();
    const lists = new WeakMap<HTMLInputElement, string>();
    const fieldValues = new WeakMap<Field, string>();
    const fields = new Set<Field>();
    const presentation = (
      el: Element,
      key: string,
      raw: string,
      previous?: Pair,
    ) => {
      if (previous && previous.masked === raw) return previous;
      const masked = maskAddresses(raw);
      if (masked === raw) return;
      el.setAttribute(key, masked);
      return { masked, raw };
    };
    function processElement(el: Element) {
      for (const key of attrs) {
        const raw = el.getAttribute(key);
        if (raw == null) continue;
        const old = titles.get(el);
        const pair = presentation(el, key, raw, old?.get(key));
        if (pair) {
          const map = old || new Map<string, Pair>();
          map.set(key, pair);
          titles.set(el, map);
        } else old?.delete(key);
      }
      if (el instanceof HTMLInputElement && el.hasAttribute("list")) {
        lists.set(el, el.getAttribute("list")!);
        el.removeAttribute("list");
      }
      if (el.matches(formSelector)) {
        const field = el as Field;
        fields.add(field);
        const signature = field.value + "|" + root.dataset.theme;
        if (fieldValues.get(field) !== signature) {
          paintField(field);
          fieldValues.set(field, signature);
        }
      }
    }
    function processText(text: Text) {
      if (
        !text.parentElement ||
        text.parentElement.closest("script,style,textarea")
      )
        return;
      const raw = text.data,
        previous = textCache.get(text);
      if (previous?.masked === raw) return;
      const masked = maskAddresses(raw);
      if (raw === masked) {
        textCache.delete(text);
        return;
      }
      const option = text.parentElement;
      if (
        option instanceof HTMLOptionElement &&
        !option.hasAttribute("value")
      ) {
        implicit.set(option, option.value);
        option.value = option.value;
      }
      textCache.set(text, { raw, masked });
      text.data = masked;
    }
    function walk(node: Node) {
      if (node.nodeType === Node.TEXT_NODE) {
        processText(node as Text);
        return;
      }
      if (!(node instanceof Element)) return;
      processElement(node);
      const walker = document.createTreeWalker(
        node,
        NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
      );
      while (walker.nextNode()) {
        const n = walker.currentNode;
        if (n instanceof Element) processElement(n);
        else processText(n as Text);
      }
    }
    walk(document.body);
    const observer = new MutationObserver((events) => {
      for (const e of events) {
        if (e.type === "childList") e.addedNodes.forEach(walk);
        else if (e.type === "characterData") processText(e.target as Text);
        else processElement(e.target as Element);
      }
    });
    observer.observe(document.body, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: [...attrs, "value", "list"],
    });
    const sync = (e: Event) => {
      if (e.target instanceof Element) processElement(e.target);
    };
    document.addEventListener("input", sync, true);
    // React and WebView2 can set a control's value property without a DOM mutation.
    function refreshFields() {
      for (const f of fields) {
        if (!f.isConnected) {
          fields.delete(f);
          continue;
        }
        const signature = f.value + "|" + root.dataset.theme;
        if (signature !== fieldValues.get(f)) processElement(f);
      }
    }
    const theme = new MutationObserver(refreshFields);
    theme.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
    const timer = window.setInterval(refreshFields, 250);
    return () => {
      observer.disconnect();
      theme.disconnect();
      clearInterval(timer);
      fields.clear();
      document.removeEventListener("input", sync, true);
      delete root.dataset.shareMask;
      const walker = document.createTreeWalker(
        document.body,
        NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
      );
      while (walker.nextNode()) {
        const n = walker.currentNode;
        if (n instanceof Text) {
          const p = textCache.get(n);
          if (p && n.data === p.masked) n.data = p.raw;
          textCache.delete(n);
        } else if (n instanceof Element) {
          titles.get(n)?.forEach((p, k) => {
            if (n.getAttribute(k) === p.masked) n.setAttribute(k, p.raw);
          });
          if (
            n instanceof HTMLOptionElement &&
            implicit.has(n) &&
            n.value === implicit.get(n)
          )
            n.removeAttribute("value");
          if (n instanceof HTMLInputElement && lists.has(n))
            n.setAttribute("list", lists.get(n)!);
          if (n instanceof HTMLElement && n.hasAttribute("data-masked-field")) {
            n.removeAttribute("data-masked-field");
            n.style.removeProperty("--masked-value");
          }
        }
      }
    };
  }, [on]);
}
