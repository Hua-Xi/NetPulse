// SPDX-License-Identifier: GPL-3.0-only
import { normalizeNetworkInput, normalizeCIDRInput, networkTextInput } from "./networkInput";
import { useEffect, useState } from "react";
import { request } from "./api";
import { Field, Notice, useJob } from "./ui";
import { interfaceSubnet } from "./scanObservation";
import type { Adapter } from "./types";

type Alias = { nic: string; cidr: string };
type AliasState = { interfaces: string[]; aliases: Alias[] };
export const ROOT_ALIAS_CHANGE = "netpulse-root-alias-change";

async function aliases(action: string, values: { nic?: string; cidr?: string; targetIP?: string } = {}) {
  return request<AliasState>("root/aliases", { action, ...values });
}

export function useRootAliases(enabled: boolean) {
  const [state, setState] = useState<AliasState>();
  useEffect(() => {
    if (!enabled) { setState(undefined); return; }
    let live = true;
    async function refresh() {
      try {
        const status = await request<{enabled:boolean}>("root/status");
        const view = status.enabled ? await aliases("list_aliases") : undefined;
        if (live) setState(view);
      } catch { if (live) setState(undefined); }
    }
    void refresh();
    window.addEventListener(ROOT_ALIAS_CHANGE, refresh);
    return () => { live = false; window.removeEventListener(ROOT_ALIAS_CHANGE, refresh); };
  }, [enabled]);
  return state;
}

export function attachAlias(nic: string, value: string) {
  return aliases("add_alias", value.indexOf("/") >= 0 ? { nic, cidr:value } : { nic, targetIP:value });
}

export function mayAttachAlias(state: AliasState | undefined, adapter: Adapter | undefined, ip: string) {
  if (!state || !adapter || state.interfaces.indexOf(adapter.name) < 0 ||
      adapter.transport === "cellular" || adapter.transport === "vpn") return false;
  if (!/^\d{1,3}(\.\d{1,3}){3}$/.test(ip)) return false;
  const parts = ip.split(".").map(Number);
  if (parts.some(n => n > 255)) return false;
  const [a,b] = parts;
  if (!(a === 10 || a === 172 && b >= 16 && b <= 31 || a === 192 && b === 168 || a === 169 && b === 254)) return false;
  const primary = interfaceSubnet(adapter);
  if (primary && primary === interfaceSubnet({...adapter, ip})) return false;
  return !state.aliases.some(alias => {
    if (alias.nic !== adapter.name) return false;
    const [address,bits] = alias.cidr.split("/");
    const info = {...adapter, ip:address, prefix:Number(bits)};
    return interfaceSubnet(info) === interfaceSubnet({...info, ip});
  });
}

export function RootAliases({ adapter, masked }: { adapter?: Adapter; masked: boolean }) {
  const state = useRootAliases(true);
  const [choice, setChoice] = useState("");
  const [target, setTarget] = useState("");
  const [notice, setNotice] = useState("");
  const job = useJob();
  const names = state?.interfaces || [];
  const nic = names.indexOf(choice) >= 0 ? choice :
    adapter?.transport === "ethernet" && names.indexOf(adapter.name) >= 0 ? adapter.name :
    names.indexOf("eth0") >= 0 ? "eth0" : names.find(name => /^eth\d/.test(name)) ||
    (adapter && names.indexOf(adapter.name) >= 0 ? adapter.name : names[0] || "");
  async function apply(action: () => Promise<AliasState>, note: string) {
    await job.run(async () => {
      setNotice("");
      await action();
      setNotice(note);
      window.dispatchEvent(new Event(ROOT_ALIAS_CHANGE));
    });
  }
  return <section aria-label="临时辅助 IP">
    <h3>临时辅助 IP（对齐目标网段）</h3>
    {masked ? <p>关闭外发打码后可管理临时辅助地址。</p> : <>
      <Field label="现场网卡"><select value={nic} disabled={job.busy || !names.length} onChange={e => setChoice(e.currentTarget.value)}>
        {!names.length && <option value="">未取得网卡</option>}
        {names.map(name => <option key={name}>{name}</option>)}
      </select></Field>
      <Field label="目标设备 IP 或辅助地址 CIDR"><input {...networkTextInput} value={target} disabled={job.busy}
        placeholder="192.168.50.199 或 192.168.50.240/24" onChange={e => setTarget(normalizeNetworkInput(e.currentTarget.value))} /></Field>
      <small>自动挑选会避开目标和本机已有地址。挂载前请确认候选地址未被现场其他设备使用。</small>
      <div className="buttons">
        <button className="primary" disabled={!nic || !target.trim() || job.busy}
          onClick={() => void apply(() => attachAlias(nic, normalizeCIDRInput(target)), "已对齐目标网段")}>一键挂同网段 IP</button>
        {!!state?.aliases.length && <button disabled={job.busy}
          onClick={() => void apply(() => aliases("clear_aliases"), "已撤销本次辅助地址")}>全部撤销</button>}
      </div>
      {state?.aliases.map(alias => <div className="buttons" key={alias.nic + alias.cidr}>
        <span>{alias.nic} · {alias.cidr}</span>
        <button disabled={job.busy}
          onClick={() => void apply(() => aliases("del_alias", alias), "已撤销辅助地址")}>撤销</button>
      </div>)}
      <Notice>{job.error || notice}</Notice>
    </>}
  </section>;
}
