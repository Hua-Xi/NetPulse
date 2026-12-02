// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useState } from "react";
import { Dialog } from "./Dialog";
import type { AdvancedAPI } from "./Advanced";
import {
  rescueAddresses,
  rescueRoute,
  type HostsState,
  type RescueAction,
  type RescueAddress,
  type RescueAPI,
  type RescueRequest,
  type RescueState,
} from "./netcardRescue";

type Adapter = Awaited<
  ReturnType<AdvancedAPI["NetcardInventory"]>
>["adapters"][number];
type Draft = Omit<RescueRequest, "id" | "index">;
type Pending = {
  request: RescueRequest;
  title: string;
  detail: string;
  scope: string;
};
const tabs = [
  "常用急救",
  "临时辅助 IP",
  "静态路由",
  "Hosts 文件",
  "网络与防火墙",
] as const;
type Tab = (typeof tabs)[number];

const quick: {
  action: RescueAction;
  label: string;
  detail: string;
  global?: boolean;
}[] = [
  {
    action: "release",
    label: "释放 DHCP 地址",
    detail:
      "此网卡将交还当前租约，远程桌面和正在传输的文件可能立即断开。请确保现场有人能重新获取地址。",
  },
  {
    action: "renew",
    label: "重新获取 DHCP 地址",
    detail: "向 DHCP 服务器重新申请租约。地址或网关变化可能中断现有连接。",
  },
  {
    action: "flushDNS",
    label: "刷新 DNS 缓存",
    detail: "清除 Windows DNS 客户端缓存，后续查询将重新解析域名。",
    global: true,
  },
  {
    action: "clearARP",
    label: "清空 ARP 表",
    detail:
      "清除所选网卡的动态 IPv4 邻居项。下次访问局域网设备时将重新解析 MAC 地址。",
  },
  {
    action: "netbios",
    label: "刷新 NetBIOS 缓存",
    detail:
      "清除 NetBIOS 名称缓存并重新载入 LMHOSTS 预加载项，影响本机的共享名称解析。",
    global: true,
  },
  {
    action: "disable",
    label: "禁用网卡",
    detail:
      "此网卡的全部连接会立即中断。若远程桌面经过这个接口，必须在本机或通过其他管理通道重新启用。",
  },
  {
    action: "enable",
    label: "重新启用网卡",
    detail: "Windows 将开启此接口并重新建立网络连接。",
  },
  {
    action: "winsock",
    label: "重置 Winsock",
    detail:
      "重置本机 Winsock 目录，可能影响 VPN 等网络组件。操作后请保存工作并重启电脑。",
    global: true,
  },
  {
    action: "tcpip",
    label: "重置 TCP/IP 栈",
    detail:
      "重置本机 TCP/IP 配置，可能影响所有网卡的静态地址、网关和远程连接。请先记录所需配置，执行后重启电脑。",
    global: true,
  },
];
const presets = [
  ["icmp", "ICMPv4 Ping"],
  ["snmp", "SNMP · UDP 161"],
  ["tftp", "TFTP · UDP 69"],
  ["http", "HTTP · TCP 8080"],
];
const categoryLabels: Record<string, string> = {
  Public: "公用",
  Private: "专用",
  DomainAuthenticated: "域网络",
};
const cidr = (a: RescueAddress) => a.ip + "/" + a.prefix;
const errorMessage = (e: unknown) =>
  e instanceof Error ? e.message : String(e);
function RescueTable({
  headings,
  children,
}: {
  headings: string[];
  children: React.ReactNode;
}) {
  return (
    <div className="table-scroll">
      <table>
        <thead>
          <tr>
            {headings.map((h) => (
              <th key={h} scope="col">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}

export function NetcardRescue({
  api,
  adapter,
  admin,
  busy,
  run,
  refresh,
}: {
  api: RescueAPI;
  adapter?: Adapter;
  admin: boolean;
  busy: boolean;
  run: (fn: () => Promise<void>) => Promise<void>;
  refresh: () => Promise<void>;
}) {
  const [tab, setTab] = useState<Tab>("常用急救");
  const [state, setState] = useState<RescueState>();
  const [hosts, setHosts] = useState<HostsState>();
  const [readError, setReadError] = useState("");
  const [result, setResult] = useState("");
  const [actionError, setActionError] = useState("");
  const [revision, reload] = useState(0);
  const [pending, setPending] = useState<Pending>();
  const [acknowledged, setAcknowledged] = useState(false);
  const [addresses, setAddresses] = useState("");
  const [checked, setChecked] = useState<string[]>([]);
  const [network, setNetwork] = useState("");
  const [mask, setMask] = useState("255.255.255.0");
  const [nextHop, setNextHop] = useState("");
  const [hostIP, setHostIP] = useState("");
  const [names, setNames] = useState("");
  const [hostEnabled, setHostEnabled] = useState(true);
  const index = adapter?.index ?? 0,
    id = adapter?.id ?? "";
  const writable = admin && !busy;
  const canChangeAdapter = writable && !!id;

  useEffect(() => {
    let live = true;
    setReadError("");
    if (tab === "Hosts 文件") {
      setHosts(undefined);
      api
        .NetcardHosts()
        .then((h) => {
          if (live) setHosts(h);
        })
        .catch((e) => {
          if (live) setReadError(errorMessage(e));
        });
    } else if (tab !== "常用急救" && id) {
      setState(undefined);
      api
        .NetcardRescueState(index, id)
        .then((s) => {
          if (!live) return;
          setState(s);
          const existing = new Set((s.aliases || []).map(cidr));
          setChecked((v) => v.filter((k) => existing.has(k)));
        })
        .catch((e) => {
          if (live) setReadError(errorMessage(e));
        });
    }
    return () => {
      live = false;
    };
  }, [api, index, id, tab, revision, adapter]);

  function stage(title: string, detail: string, draft: Draft, global = false) {
    if (!writable || (!global && !id)) return;
    setActionError("");
    setResult("");
    setAcknowledged(false);
    setPending({
      title,
      detail,
      scope: global ? "整台电脑" : "网卡 " + adapter?.name,
      request: { ...draft, index, id },
    });
  }
  function execute(p: Pending) {
    setPending(undefined);
    void run(async () => {
      try {
        await api.NetcardRescue(p.request, true);
        if (p.request.action === "aliasAdd") setAddresses("");
        if (p.request.action.startsWith("alias")) setChecked([]);
        if (p.request.action === "hostsAdd") {
          setHostIP("");
          setNames("");
        }
        const reboot = ["winsock", "tcpip"].includes(p.request.action);
        setResult(
          "已" + p.title + "。" + (reboot ? "请重启电脑使变更生效。" : ""),
        );
      } catch (e) {
        setActionError(errorMessage(e));
      } finally {
        // Refresh after failures too. Windows may already have changed some state.
        reload((n) => n + 1);
        await refresh();
      }
    });
  }
  function addAliases() {
    try {
      const values = rescueAddresses(addresses);
      stage(
        "添加临时辅助 IPv4",
        "将添加 " +
          values.map(cidr).join("、") +
          "。请确认各地址在目标网段内可用。",
        {
          action: "aliasAdd",
          addresses: values,
        },
      );
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }
  function addRoute() {
    try {
      const route = rescueRoute(network, mask, nextHop);
      stage(
        "添加静态路由",
        route.destination +
          " 的流量将经 " +
          route.nextHop +
          " 转发。此路由仅用于本次系统会话。",
        {
          action: "routeAdd",
          ...route,
        },
      );
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }
  const aliases = state?.aliases || [],
    routes = state?.routes || [];
  const selected = aliases.filter((a) => checked.includes(cidr(a)));
  const staticRoutes = routes.filter(
    (r) => r.index === index && !r.destination.endsWith("/0"),
  );
  const categories = state?.category || "";
  const canSetCategory =
    canChangeAdapter && ["Public", "Private"].includes(categories);
  const dhcpUnavailable = (a: RescueAction) =>
    (a === "release" || a === "renew") && !adapter?.dhcp;
  return (
    <section className="panel alpha-panel" aria-label="本机网络急救台">
      <h2 className="panel-title">
        本机网络急救台{adapter && " · " + adapter.name}
      </h2>
      <div className="alpha-controls" role="group" aria-label="选择急救工具">
        {tabs.map((t) => (
          <button
            key={t}
            aria-pressed={tab === t}
            className={tab === t ? "alpha-selected" : ""}
            disabled={busy}
            onClick={() => {
              setTab(t);
              setActionError("");
              setResult("");
            }}
          >
            {t}
          </button>
        ))}
      </div>
      {!admin && (
        <p className="subtle">
          修改网络设置需要管理员权限。可在上方「网口物理链路」以管理员身份重启。
        </p>
      )}
      {tab === "常用急救" && (
        <div className="alpha-controls">
          {quick.map((q) => (
            <button
              key={q.action}
              disabled={!canChangeAdapter || dhcpUnavailable(q.action)}
              title={
                dhcpUnavailable(q.action) ? "需要已开启 DHCP 的网卡" : q.detail
              }
              onClick={() =>
                stage(q.label, q.detail, { action: q.action }, q.global)
              }
            >
              {q.label}
            </button>
          ))}
        </div>
      )}
      {tab !== "常用急救" && (
        <div className="alpha-controls">
          <button disabled={busy} onClick={() => reload((n) => n + 1)}>
            重新读取{tab}
          </button>
          {tab !== "Hosts 文件" && !adapter && (
            <span>请先从网口列表选择网卡。</span>
          )}
        </div>
      )}
      {readError && (
        <p role="alert" className="banner warning">
          {readError}
        </p>
      )}
      {tab !== "常用急救" &&
        !readError &&
        (tab === "Hosts 文件" ? !hosts : !!id && !state) && (
          <p role="status" className="subtle">
            正在读取当前配置…
          </p>
        )}
      {tab === "临时辅助 IP" && state && (
        <>
          <p>
            保留网卡当前的主地址和 DHCP 设置。每行填一个 IPv4
            地址和前缀，可一次处理 16 个。
          </p>
          <label className="alpha-block">
            辅助 IPv4 地址
            <textarea
              rows={2}
              disabled={busy}
              value={addresses}
              placeholder={"192.168.1.250/24\n192.168.0.250/24"}
              onChange={(e) => setAddresses(e.target.value)}
            />
          </label>
          <div className="alpha-controls">
            <button
              disabled={!canChangeAdapter || !addresses.trim()}
              onClick={addAliases}
            >
              添加临时辅助 IP
            </button>
            <button
              disabled={!canChangeAdapter || !selected.length}
              onClick={() =>
                stage(
                  "移除所选辅助 IP",
                  "将移除 " +
                    selected.map(cidr).join("、") +
                    "。使用这些地址的连接会中断。",
                  { action: "aliasRemove", addresses: selected },
                )
              }
            >
              移除所选（{selected.length}）
            </button>
            <button
              disabled={!canChangeAdapter || !aliases.length}
              onClick={() =>
                stage(
                  "清理所有临时辅助 IP",
                  "将清理此网卡由急救台添加的全部辅助地址：" +
                    aliases.map(cidr).join("、") +
                    "。",
                  { action: "aliasClear" },
                )
              }
            >
              清理所有临时辅助 IP
            </button>
          </div>
          {aliases.length ? (
            <div className="alpha-controls">
              {aliases.map((a) => {
                const value = cidr(a);
                return (
                  <label key={value} className="alpha-toggle">
                    <input
                      type="checkbox"
                      checked={checked.includes(value)}
                      disabled={!canChangeAdapter}
                      onChange={(e) =>
                        setChecked(
                          e.target.checked
                            ? [...checked, value]
                            : checked.filter((k) => k !== value),
                        )
                      }
                    />
                    {value}
                  </label>
                );
              })}
            </div>
          ) : (
            <p className="subtle">此网卡暂无急救台添加的临时地址。</p>
          )}
        </>
      )}
      {tab === "静态路由" && state && (
        <>
          <div className="alpha-controls">
            <label>
              目标网段{" "}
              <input
                value={network}
                placeholder="192.168.20.0"
                onChange={(e) => setNetwork(e.target.value)}
              />
            </label>
            <label>
              掩码或前缀长度{" "}
              <input value={mask} onChange={(e) => setMask(e.target.value)} />
            </label>
            <label>
              下一跳{" "}
              <input
                value={nextHop}
                placeholder="192.168.1.1"
                onChange={(e) => setNextHop(e.target.value)}
              />
            </label>
            <button
              disabled={
                !canChangeAdapter ||
                !network.trim() ||
                !nextHop.trim() ||
                !mask.trim()
              }
              onClick={addRoute}
            >
              添加静态路由
            </button>
          </div>
          {staticRoutes.length ? (
            <RescueTable headings={["目标网段", "下一跳", "网卡", "操作"]}>
              {staticRoutes.map((r) => (
                <tr key={r.destination + "@" + r.nextHop}>
                  <td>{r.destination}</td>
                  <td>{r.nextHop}</td>
                  <td>{adapter?.name}</td>
                  <td>
                    <button
                      disabled={!canChangeAdapter}
                      onClick={() =>
                        stage(
                          "删除静态路由",
                          "将移除 " +
                            r.destination +
                            " 经 " +
                            r.nextHop +
                            " 的路由及其对应持久项。到该网段的通信可能中断。",
                          {
                            action: "routeRemove",
                            destination: r.destination,
                            nextHop: r.nextHop,
                          },
                        )
                      }
                    >
                      删除路由
                    </button>
                  </td>
                </tr>
              ))}
            </RescueTable>
          ) : (
            <p className="subtle">此网卡暂无可管理的非默认 IPv4 静态路由。</p>
          )}
        </>
      )}
      {tab === "Hosts 文件" && hosts && (
        <>
          <p>修改会影响本机名称解析。每次写入前自动备份当前文件。</p>
          <div className="alpha-controls">
            <label>
              IP 地址{" "}
              <input
                disabled={busy}
                value={hostIP}
                placeholder="192.168.1.20"
                onChange={(e) => setHostIP(e.target.value)}
              />
            </label>
            <label>
              主机名{" "}
              <input
                disabled={busy}
                value={names}
                placeholder="多个名称用空格分隔"
                onChange={(e) => setNames(e.target.value)}
              />
            </label>
            <label className="alpha-toggle">
              <input
                type="checkbox"
                disabled={busy}
                checked={hostEnabled}
                onChange={(e) => setHostEnabled(e.target.checked)}
              />
              新增时启用
            </label>
            <button
              disabled={!writable || !hostIP.trim() || !names.trim()}
              onClick={() =>
                stage(
                  "添加 Hosts 条目",
                  (hostEnabled ? "启用" : "注释") +
                    "映射 " +
                    names.trim() +
                    " → " +
                    hostIP.trim() +
                    "。",
                  {
                    action: "hostsAdd",
                    revision: hosts.revision,
                    ip: hostIP.trim(),
                    names: names.trim(),
                    enabled: hostEnabled,
                  },
                  true,
                )
              }
            >
              添加 Hosts 条目
            </button>
            <button
              disabled={!writable || !hosts.canRestore}
              onClick={() =>
                stage(
                  "还原上次 Hosts 备份",
                  "将用上次备份替换本机 Hosts 文件。现有文件会先备份。",
                  { action: "hostsRestore", revision: hosts.revision },
                  true,
                )
              }
            >
              还原上次备份
            </button>
          </div>
          {hosts.entries?.length ? (
            <RescueTable headings={["启用", "IP 地址", "主机名", "操作"]}>
              {hosts.entries.map((h) => (
                <tr key={h.line}>
                  <td>
                    <input
                      type="checkbox"
                      aria-label={"启用映射 " + h.names}
                      disabled={!writable}
                      checked={h.enabled}
                      onChange={() =>
                        stage(
                          h.enabled ? "注释 Hosts 条目" : "启用 Hosts 条目",
                          h.names +
                            " → " +
                            h.ip +
                            (h.enabled ? " 将被注释。" : " 将生效。"),
                          {
                            action: "hostsToggle",
                            line: h.line,
                            revision: hosts.revision,
                            enabled: !h.enabled,
                          },
                          true,
                        )
                      }
                    />
                  </td>
                  <td>{h.ip}</td>
                  <td>{h.names}</td>
                  <td>
                    <button
                      disabled={!writable}
                      onClick={() =>
                        stage(
                          "删除 Hosts 条目",
                          "将删除 " + h.names + " → " + h.ip + "。",
                          {
                            action: "hostsRemove",
                            line: h.line,
                            revision: hosts.revision,
                          },
                          true,
                        )
                      }
                    >
                      删除条目
                    </button>
                  </td>
                </tr>
              ))}
            </RescueTable>
          ) : (
            <p className="subtle">当前 Hosts 文件没有可编辑的映射。</p>
          )}
        </>
      )}
      {tab === "网络与防火墙" && state && (
        <>
          <div className="alpha-controls">
            <span>当前网络类别 · {categoryLabels[categories] || "未识别"}</span>
            <button
              disabled={!canSetCategory || categories === "Private"}
              onClick={() =>
                stage(
                  "切换为专用网络",
                  "Windows 将应用专用网络的防火墙和发现策略。请确认当前网络可信。",
                  { action: "private" },
                )
              }
            >
              切为专用网络
            </button>
            <button
              disabled={!canSetCategory || categories === "Public"}
              onClick={() =>
                stage(
                  "切换为公用网络",
                  "Windows 将应用公用网络策略。现有的共享或设备发现可能受限。",
                  { action: "public" },
                )
              }
            >
              切为公用网络
            </button>
            <button
              disabled={!canChangeAdapter}
              onClick={() =>
                stage(
                  "关闭网卡省电",
                  "将关闭「允许电脑关闭此设备以节约电源」。更改网卡设置可能短暂中断连接。",
                  { action: "powerOff" },
                )
              }
            >
              关闭网卡省电
            </button>
          </div>
          <p>防火墙快捷规则仅放行本地子网经所选网卡发往本机的流量。</p>
          <RescueTable headings={["入站协议", "急救台规则", "操作"]}>
            {presets.map(([key, name]) => {
              const open = (state.firewall || []).includes(key);
              const verb = open ? "撤销放行" : "放行";
              return (
                <tr key={key}>
                  <td>{name}</td>
                  <td>{open ? "已添加" : "未添加"}</td>
                  <td>
                    <button
                      disabled={!canChangeAdapter}
                      aria-label={verb + " " + name}
                      onClick={() =>
                        stage(
                          verb + " " + name,
                          open
                            ? "将删除急救台为此协议创建的入站防火墙规则。"
                            : "将允许本地子网从此网卡访问本机的 " + name + "。",
                          {
                            action: open ? "firewallRemove" : "firewallAdd",
                            preset: key,
                          },
                        )
                      }
                    >
                      {verb}
                    </button>
                  </td>
                </tr>
              );
            })}
          </RescueTable>
        </>
      )}
      {actionError && (
        <p role="alert" className="banner warning">
          {actionError}
        </p>
      )}
      {result && (
        <p role="status" className="banner success">
          {result}
        </p>
      )}
      {pending && (
        <Dialog title={pending.title} close={() => setPending(undefined)}>
          <p>
            作用范围 · <strong>{pending.scope}</strong>
          </p>
          <p>{pending.detail}</p>
          {pending.request.action === "disable" && (
            <label className="alpha-toggle">
              <input
                type="checkbox"
                checked={acknowledged}
                onChange={(e) => setAcknowledged(e.target.checked)}
              />
              我已确认能在本机或通过其他通道重新启用网卡
            </label>
          )}
          <footer>
            <button data-initial-focus onClick={() => setPending(undefined)}>
              取消
            </button>
            <button
              className="button primary"
              disabled={
                busy || (pending.request.action === "disable" && !acknowledged)
              }
              onClick={() => execute(pending)}
            >
              确认执行
            </button>
          </footer>
        </Dialog>
      )}
    </section>
  );
}
