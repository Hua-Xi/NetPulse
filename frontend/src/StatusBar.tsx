import { presentedText } from "./sharePrivacy";
import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import type { Environment } from "./types";
import { Dialog } from "./Dialog";
import { Icon } from "./Icon";
import { SentinelToggle } from "./Netcard";
import { routes } from "./navigation";
export type Activity = { id: string; kind: string; target: string };
import {VoiceToggle} from "./VoiceToggle";
export function useActivity() {
  const [rows, set] = useState<Activity[]>([]);
  useEffect(() => {
    if (!window.go?.main?.App) return;
    let live = true,
      t = 0;
    async function poll() {
      try {
        const v = await api.UIActivity();
        if (live) set(v || []);
      } catch {
      } finally {
        if (live) t = window.setTimeout(poll, 1800);
      }
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, []);
  return rows;
}
export function StatusBar({
  masked,
  env,
  rows,
  command,
  notify,
}: {
  masked: boolean;
  env?: Environment;
  rows: Activity[];
  command: string;
  notify: (s: string, error?: boolean) => void;
}) {
  const [opened, open] = useState(false),
    [showCmd, cmd] = useState(false);
  const nic =
    env?.interfaces.find((n) => n.up && n.gateways?.length) ||
    env?.interfaces.find((n) => n.up && n.linkSpeedMbps);
  async function stop(r: Activity) {
    try {
      switch (r.kind) {
        case "ghostloss":await api.StopFieldAudit("ghostloss");break;
        case "discovery":
          await api.StopDiscovery();
          break;
        case "scanner":
          await api.CancelServiceCheck();
          break;
        case "monitor":
          await api.StopMonitor();
          break;
        case "ai":
          await api.AIControl(Number(r.id), "stop", "");
          break;
        default:
          await api.StopSession(r.id);
      }
      notify("已请求停止任务", false);
    } catch (e) {
      notify(String(e));
    }
  }
  return (
    <footer className="global-status">
      <span className="ready-status">
        <i />
        离线就绪
      </span>
      <span title="本机主机名">{masked ? "本机" : env?.hostname || "主机待检测"}</span>
      <span className="active-nic" title={nic?.name}>
        {nic?.name || "网卡待检测"}
        {nic?.linkSpeedMbps ? " · " + nic.linkSpeedMbps + " Mbps" : ""}
      </span>
      <button className="status-tasks" onClick={() => open(true)}>
        <Icon name="pulse" size={14} />
        {rows.length} 个任务
      </button>
      <button aria-expanded={showCmd} onClick={() => cmd(!showCmd)}>
        <Icon name="terminal" size={14} />
        命令预览
      </button>
      <VoiceToggle/><SentinelToggle />
      {showCmd && (
        <div className="command-pop">
          <code>{command || "等待填写本页参数"}</code>
          <button
            onClick={() =>
              void navigator.clipboard
                .writeText(presentedText(command))
                .then(() => notify("已复制命令", false))
                .catch((e) => notify(String(e)))
            }
          >
            复制
          </button>
          <button aria-label="关闭命令预览" onClick={() => cmd(false)}>
            ×
          </button>
        </div>
      )}
      {opened && (
        <Dialog title="后台运行任务" close={() => open(false)}>
          {rows.length ? (
            rows.map((r) => (
              <div className="task-line" key={r.kind + r.id}>
                <span>
                  <strong>
                    {routes[r.kind as keyof typeof routes]?.title || r.kind}
                  </strong>
                  <small>{r.target}</small>
                </span>
                <button onClick={() => void stop(r)}>停止</button>
              </div>
            ))
          ) : (
            <p>当前没有运行中的任务。</p>
          )}
        </Dialog>
      )}
    </footer>
  );
}
