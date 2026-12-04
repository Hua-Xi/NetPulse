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
async function mount() {
  try {
    const id = await (
      window.go?.main?.App as unknown as {
        CurrentProject?: () => Promise<string>;
      }
    )?.CurrentProject?.();
    if (typeof id === "string") document.documentElement.dataset.siteID = id;
  } catch {}
  createRoot(document.getElementById("root")!).render(<AppShell />);
}
void mount();
