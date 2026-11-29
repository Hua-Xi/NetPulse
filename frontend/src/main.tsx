import { createRoot } from "react-dom/client";
import { AppShell } from "./AppShell";
import { applyTheme, getTheme } from "./preferences";
import "./tokens.css";
import "./style.css";
import "./alpha.css";
import "./shell.css";
applyTheme(getTheme());
createRoot(document.getElementById("root")!).render(<AppShell />);
