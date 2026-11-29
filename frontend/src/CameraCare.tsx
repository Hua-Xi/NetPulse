import { useEffect, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { cameradesk, cctvprov, main } from "../wailsjs/go/models";
import { useDecision } from "./Dialog";
import { presentedText } from "./sharePrivacy";
const endpoints = new Map<string, string>();
export function noteCameraEndpoint(d: cctvprov.Device) {
  try {
    const u = new URL(d.baseURL || "http://" + d.ip);
    if (
      u.hostname === d.ip &&
      ["http:", "https:"].includes(u.protocol) &&
      !u.username &&
      !u.password
    )
      endpoints.set(d.ip, u.origin);
  } catch {}
}
function camera(ip: string, vendor: string, baseURL = "") {
  return new cctvprov.Device({ ip, vendor, baseURL });
}
export function LoginAlerts() {
  const [rows, set] = useState<
      { ip: string; v?: cctvprov.LoginReport; err?: string }[]
    >([]),
    [msg, say] = useState("");
  const decide = useDecision();
  useEffect(() => {
    let live = true,
      t = 0;
    const cache = new Map<
      string,
      { ip: string; v?: cctvprov.LoginReport; err?: string }
    >();
    async function poll() {
      try {
        const ips = (await api.CameraLockedHosts()) || [];
        for (const ip of cache.keys()) if (!ips.includes(ip)) cache.delete(ip);
        for (const ip of ips) {
          if (!live) return;
          if (cache.has(ip)) continue;
          try {
            cache.set(ip, {
              ip,
              v: await api.CameraLoginDetails(
                camera(ip, "onvif", endpoints.get(ip)),
              ),
            });
          } catch (e) {
            cache.set(ip, { ip, err: String(e) });
          }
        }
        if (live) set(Array.from(cache.values()));
      } catch (e) {
        if (live) say(String(e));
      } finally {
        if (live) t = window.setTimeout(poll, 1400);
      }
    }
    void poll();
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, []);
  if (!rows.length) return msg ? <p role="status">{msg}</p> : null;
  return (
    <section className="login-alerts">
      <h3>设备拒绝登录，已暂停请求</h3>
      {rows.map(({ ip, v, err }) => (
        <article key={ip}>
          <b>{presentedText(ip)}</b>
          <dl>
            <dt>设备时钟</dt>
            <dd className={v?.clockWarning ? "audit-alert" : ""}>
              {v?.clockSeconds == null
                ? "设备未公开时钟，请在本机或录像机上核对时间。"
                : "相差 " +
                  Math.abs(v.clockSeconds) +
                  " 秒" +
                  (v.clockWarning
                    ? "，超过 5 分钟。请先校时，再试 ONVIF 登录。"
                    : "")}
            </dd>
            <dt>同 IP 的设备</dt>
            <dd className={(v?.macs?.length || 0) > 1 ? "audit-alert" : ""}>
              {(v?.macs?.length || 0) > 1
                ? "发现不同 MAC，可能撞 IP 或更换过设备。"
                : "这次没有发现两个不同 MAC。"}{" "}
              {presentedText((v?.macs || []).join(" / "))}
            </dd>
            <dt>录像机旧通道</dt>
            <dd>{v?.note || "核对 NVR 是否还在拿旧密码重连。"}</dd>
          </dl>
          {err && <p>{err}</p>}
          <button
            onClick={async () => {
              if (
                await decide(
                  "已核对这台设备的密码、时钟与旧通道？解除后，正在运行的看图任务可以重新登录。",
                )
              ) {
                try {
                  await api.CameraResumeLogin(ip, true);
                  set((r) => r.filter((x) => x.ip !== ip));
                } catch (e) {
                  say(String(e));
                }
              }
            }}
          >
            已核对，解除暂停
          </button>
        </article>
      ))}
      {msg && <p role="status">{msg}</p>}
    </section>
  );
}
export function NVRPanel() {
  const [ip, target] = useState(""),
    [vendor, brand] = useState("hikvision"),
    [base, url] = useState(""),
    [user, account] = useState(""),
    [password, secret] = useState(""),
    [remember, keep] = useState(false),
    [busy, wait] = useState(false),
    [msg, say] = useState(""),
    [r, set] = useState<Awaited<ReturnType<typeof api.ReadNVR>>>();
  useEffect(
    () => () => {
      void api.StopFieldAudit("nvr");
    },
    [],
  );
  return (
    <section>
      <h2>录像机体检</h2>
      <form
        className="camera-fields"
        onSubmit={async (e) => {
          e.preventDefault();
          const d = camera(ip.trim(), vendor, base.trim());
          noteCameraEndpoint(d);
          wait(true);
          say("");
          set(undefined);
          try {
            set(
              await api.ReadNVR(
                d,
                new cameradesk.Login({ user, password, remember }),
              ),
            );
          } catch (err) {
            say(String(err));
          } finally {
            wait(false);
            secret("");
          }
        }}
      >
        <label>
          录像机 IP
          <input required value={ip} onChange={(e) => target(e.target.value)} />
        </label>
        <label>
          录像机厂商
          <select value={vendor} onChange={(e) => brand(e.target.value)}>
            <option value="hikvision">海康</option>
            <option value="dahua">大华</option>
          </select>
        </label>
        <label>
          管理地址（可选）
          <input
            value={base}
            onChange={(e) => url(e.target.value)}
            placeholder="例如 https://192.168.1.8"
          />
        </label>
        <label>
          账号
          <input
            autoComplete="off"
            value={user}
            onChange={(e) => account(e.target.value)}
          />
        </label>
        <label>
          密码
          <input
            type="password"
            autoComplete="off"
            value={password}
            onChange={(e) => secret(e.target.value)}
            placeholder="留空使用已保存的凭据"
          />
        </label>
        <label>
          <input
            type="checkbox"
            checked={remember}
            onChange={(e) => keep(e.target.checked)}
          />
          读到结果后加密记住
        </label>
        <button className="primary" disabled={busy}>
          {busy ? "读取中…" : "读取录像机"}
        </button>
      </form>
      {busy && (
        <button onClick={() => api.StopFieldAudit("nvr")}>停止读取</button>
      )}
      {msg && <p role="alert">{msg}</p>}
      {r && (
        <>
          <h3>通道 · {r.channels?.length || 0} 路</h3>
          {!!r.channels?.length && (
            <table>
              <thead>
                <tr>
                  <th>通道</th>
                  <th>点位</th>
                  <th>状态</th>
                  <th>原因</th>
                </tr>
              </thead>
              <tbody>
                {r.channels.map((c) => (
                  <tr key={c.id}>
                    <td>{c.id}</td>
                    <td>{presentedText(c.name)}</td>
                    <td>{c.state}</td>
                    <td>{c.reason || "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <h3>硬盘 · {r.disks?.length || 0} 块</h3>
          {r.disks?.map((d) => (
            <p key={d.id}>
              盘 {d.id} · {d.state} ·{" "}
              {d.capacityMB == null
                ? "容量未提供"
                : (d.capacityMB / 1024).toFixed(1) + " GiB"}{" "}
              ·{" "}
              {d.coverageDays == null
                ? "覆盖天数未提供"
                : "录像覆盖 " + d.coverageDays + " 天"}
            </p>
          ))}
          {r.notes?.map((s) => (
            <small key={s}>{s} </small>
          ))}
        </>
      )}
    </section>
  );
}
export const defaultEncoder = () =>
  new cctvprov.EncoderSettings({
    codec: "H.264",
    width: 1920,
    height: 1080,
    fps: 25,
    gop: 50,
    kbps: 4096,
    mode: "",
  });
export function EncoderFields({
  value,
  change,
}: {
  value: cctvprov.EncoderSettings;
  change: (v: cctvprov.EncoderSettings) => void;
}) {
  function set(k: string, v: string | number) {
    change(new cctvprov.EncoderSettings({ ...value, [k]: v }));
  }
  return (
    <div className="camera-fields">
      <label>
        编码格式
        <select
          value={value.codec}
          onChange={(e) => set("codec", e.target.value)}
        >
          {["H.264", "H.265"].map((k) => (
            <option key={k}>{k}</option>
          ))}
        </select>
      </label>
      {(
        [
          ["宽度", "width"],
          ["高度", "height"],
          ["帧率 FPS", "fps"],
          ["I 帧间隔 GOP", "gop"],
          ["码率上限 kbps", "kbps"],
        ] as const
      ).map(([label, k]) => (
        <label key={k}>
          {label}
          <input
            type="number"
            min="1"
            value={value[k] || ""}
            onChange={(e) => set(k, +e.target.value)}
          />
        </label>
      ))}
      <label>
        码率模式
        <select
          value={value.mode}
          onChange={(e) => set("mode", e.target.value)}
        >
          <option value="">保持原设置</option>
          <option>CBR</option>
          <option>VBR</option>
        </select>
      </label>
    </div>
  );
}
export function CloneFields({
  dev,
  login,
  old,
  pick,
  copyIP,
  network,
  revision,
}: {
  dev?: cctvprov.Device;
  login: cameradesk.Login;
  old: string;
  pick: (v: string) => void;
  copyIP: boolean;
  network: (v: boolean) => void;
  revision: number;
}) {
  const [rows, set] = useState<cameradesk.Template[]>([]),
    [msg, say] = useState(""),
    [busy, wait] = useState(false);
  const refresh = () =>
    api
      .CameraTemplates()
      .then((r) => set(r || []))
      .catch((e) => say(String(e)));
  useEffect(() => {
    void refresh();
  }, [revision]);
  const chosen = rows.find((r) => r.ip === old);
  return (
    <div>
      <p>
        旧机还能连接时，先选中它并保存配置。换机当天，把列表换成替换机，再从本现场选旧机。
      </p>
      <button
        disabled={!dev || busy}
        onClick={async () => {
          if (!dev) return;
          wait(true);
          try {
            await api.SaveCameraTemplate(dev, login);
            await refresh();
            say("已保存这台设备能读到的设置");
          } catch (e) {
            say(String(e));
          } finally {
            wait(false);
          }
        }}
      >
        保存所选设备的配置快照
      </button>
      <label>
        从台账或配置快照选旧机
        <select value={old} onChange={(e) => pick(e.target.value)}>
          <option value="">选择旧机</option>
          {rows
            .filter((r) => r.ip !== dev?.ip)
            .map((r) => (
              <option key={r.ip} value={r.ip}>
                {presentedText(r.ip + " · " + (r.name || "未命名"))}
              </option>
            ))}
        </select>
      </label>
      {chosen && (
        <p>
          {presentedText(
            "掩码 " +
              (chosen.mask || "未记录") +
              " · 网关 " +
              (chosen.gateway || "未记录"),
          )}{" "}
          ·{" "}
          {chosen.encoder
            ? chosen.encoder.codec + " / " + chosen.encoder.fps + " FPS"
            : "没有编码快照"}{" "}
          · {chosen.at || "来自资产台账"}
        </p>
      )}
      <label>
        <input
          type="checkbox"
          checked={copyIP}
          onChange={(e) => network(e.target.checked)}
        />
        旧机已断开，复用它的 IP、掩码和网关
      </label>
      {msg && <p role="status">{msg}</p>}
    </div>
  );
}
export function CameraAssist({
  dev,
  value,
  set,
}: {
  dev?: cctvprov.Device;
  value?: main.CameraLink;
  set: (v?: main.CameraLink) => void;
}) {
  const [site, update] = useState<main.CameraSite>(),
    [nic, select] = useState(""),
    [prefix, bits] = useState(24),
    [msg, say] = useState("");
  useEffect(() => {
    let live = true;
    set(undefined);
    update(undefined);
    select("");
    say("");
    if (dev)
      api
        .CameraSiteInfo(dev.ip)
        .then(async (s) => {
          if (!live || !s?.index) return;
          update(s);
          if (s.mask) {
            const n = s.mask
              .split(".")
              .reduce(
                (n, v) => n + (Number(v).toString(2).match(/1/g) || []).length,
                0,
              );
            bits(n);
          }
          if (s.crossSubnet) {
            const inv = await api.NetcardInventory();
            if (live)
              select(
                inv?.adapters?.find((n) => n.index === s.index && n.wired)
                  ?.id || "",
              );
          }
        })
        .catch((e) => {
          if (live) say(String(e));
        });
    return () => {
      live = false;
    };
  }, [dev?.ip]);
  if (!site || !dev) return msg ? <p>{msg}</p> : null;
  if (site.inactive)
    return (
      <p className="audit-warn">
        这台摄像头尚未激活。请先到厂商工具完成激活，再回来设置。
      </p>
    );
  if (!site.crossSubnet) return null;
  return (
    <div className="audit-warn">
      <b>摄像头在另一个网段</b>
      <label>
        摄像头网段前缀
        <input
          type="number"
          min="24"
          max="30"
          value={prefix}
          onChange={(e) => {
            bits(+e.target.value);
            set(undefined);
          }}
        />
      </label>
      <label>
        <input
          type="checkbox"
          disabled={!nic || prefix < 24 || prefix > 30}
          checked={!!value}
          onChange={(e) =>
            set(
              e.target.checked
                ? new main.CameraLink({
                    index: site.index,
                    id: nic,
                    target: dev.ip,
                    prefix,
                    confirmed: false,
                  })
                : undefined,
            )
          }
        />
        本次配置临时加辅助 IP，结束后撤销
      </label>
      <small>
        使用发现设备的网口。请先核对掩码，需要管理员权限和已配置静态 IPv4
        的有线网卡。
      </small>
    </div>
  );
}
