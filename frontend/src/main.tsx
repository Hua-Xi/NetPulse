import "./communityTree.css";
import "./device-identity.css";
import { createRoot } from "react-dom/client";
import { AppShell } from "./AppShell";
import { applyTheme, getTheme } from "./preferences";
import "./tokens.css";
import "./style.css";
import "./alpha.css";
import "./shell.css";
import "./desktop-release.css";
applyTheme(getTheme(), false);
const root = createRoot(document.getElementById("root")!);
function Startup({ failure }: { failure?: string }) {
  return <main className="np-startup">
    <section>
      <strong>NetPulse · 网脉</strong>
      <h1 role={failure ? "alert" : "status"}>{failure || "正在读取当前现场…"}</h1>
      {failure && <>
        <p>为避免把不同现场的设备和探测设置混在一起，已暂停打开工作台。请重试，仍无法读取时请重启网脉。</p>
        <button type="button" className="button primary" onClick={()=>void mount()}>重新读取现场</button>
      </>}
    </section>
  </main>;
}

// Preferences and pending device selections are scoped by the current site.
// Showing an unscoped workspace after a bridge failure would use the default site.
let attempt = 0;
async function mount() {
  const read = ++attempt;
  const app = window.go?.main?.App as unknown as {CurrentProject?: () => Promise<string>} | undefined;
  if (!app) { // Vite's UI-only development preview.
    root.render(<AppShell />);
    return;
  }
  root.render(<Startup />);
  let timeout = 0;
  let expired = false;
  try {
    const id = await Promise.race([
      app.CurrentProject?.(),
      new Promise<never>((_, reject) => {
        timeout = window.setTimeout(() => {expired = true; reject(Error("timeout"));}, 5000);
      }),
    ]);
    if (read !== attempt) return;
    if (typeof id !== "string" || !id.trim()) throw Error("invalid site");
    document.documentElement.dataset.siteID = id;
    root.render(<AppShell />);
  } catch {
    if (read === attempt)
      root.render(<Startup failure={expired ? "读取当前现场超时" : "暂时无法读取当前现场"} />);
  } finally {
    clearTimeout(timeout);
  }
}
void mount();
