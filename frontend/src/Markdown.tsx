import { Fragment, useState, type ReactNode } from "react";
function inline(text: string): ReactNode[] {
  return text
    .split(/(`[^`\n]+`|\*\*[^*\n]+\*\*)/g)
    .map((s, i) =>
      s.startsWith("`") && s.endsWith("`") && s.length > 2 ? (
        <code key={i}>{s.slice(1, -1)}</code>
      ) : s.startsWith("**") && s.endsWith("**") && s.length > 4 ? (
        <strong key={i}>{s.slice(2, -2)}</strong>
      ) : (
        <Fragment key={i}>{s}</Fragment>
      ),
    );
}
function Code({ language, source }: { language: string; source: string }) {
  const [copied, setCopied] = useState("");
  return (
    <div className="md-code">
      <div>
        <span>{language || "代码"}</span>
        <button
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(source);
              setCopied("已复制");
            } catch {
              setCopied("请选择代码复制");
            }
          }}
        >
          {copied || "复制代码"}
        </button>
      </div>
      <pre>
        <code>{source}</code>
      </pre>
    </div>
  );
}
const list = /^\s*(?:(\d+)[.)、]|[-*+])\s+(.*)$/;
export function Markdown({ text }: { text: string }) {
  const lines = text.replace(/\r\n?/g, "\n").split("\n"),
    blocks: ReactNode[] = [];
  for (let i = 0; i < lines.length; ) {
    const k = i,
      s = lines[i++],
      f = /^\s*(`{3,}|~{3,})(.*)$/.exec(s),
      h = /^(#{1,6})\s+(.*)$/.exec(s),
      item = list.exec(s);
    if (!s.trim()) continue;
    if (f) {
      const body: string[] = [];
      while (i < lines.length && !lines[i].trim().startsWith(f[1]))
        body.push(lines[i++]);
      if (i < lines.length) i++;
      blocks.push(
        <Code key={k} language={f[2].trim()} source={body.join("\n")} />,
      );
      continue;
    }
    if (h) {
      const H = (["h3", "h3", "h4", "h4", "h5", "h6"] as const)[
        h[1].length - 1
      ];
      blocks.push(<H key={k}>{inline(h[2])}</H>);
      continue;
    }
    if (item) {
      const ordered = !!item[1],
        items = [item[2]];
      while (i < lines.length) {
        const m = list.exec(lines[i]);
        if (!m || !!m[1] !== ordered) break;
        items.push(m[2]);
        i++;
      }
      const children = items.map((v, j) => <li key={j}>{inline(v)}</li>);
      blocks.push(
        ordered ? (
          <ol key={k} start={Number(item[1])}>
            {children}
          </ol>
        ) : (
          <ul key={k}>{children}</ul>
        ),
      );
      continue;
    }
    if (/^>/.test(s)) {
      const b = [s.replace(/^>\s?/, "")];
      while (i < lines.length && /^>/.test(lines[i]))
        b.push(lines[i++].replace(/^>\s?/, ""));
      blocks.push(<blockquote key={k}>{inline(b.join("\n"))}</blockquote>);
      continue;
    }
    blocks.push(<p key={k}>{inline(s)}</p>);
  }
  return <div className="ai-markdown">{blocks}</div>;
}
