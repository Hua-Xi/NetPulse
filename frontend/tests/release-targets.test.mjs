import assert from "node:assert/strict";
import { createServer } from "vite";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
const server = await createServer({
  server: { middlewareMode: true, watch: null },
  optimizeDeps: { noDiscovery: true, include: [] },
  logLevel: "error",
});
try {
  globalThis.window = {};
  const {ActiveTaskBar}=await server.ssrLoadModule("/src/StatusBar.tsx");
  const now=Date.now(),rows=[{id:"17",kind:"ping",target:"192.0.2.4",progress:"已探测 9 次",startedAt:now-65050}];
  const strip=(mode,currentID,masked=false)=>renderToStaticMarkup(createElement(ActiveTaskBar,{rows,mode,currentID,masked,go(){},notify(){}}));
  assert.match(strip("home"),/Ping · 192\.0\.2\.4（已探测 9 次） · 已运行 01:05/);
  assert.equal(strip("ping","17"),"");
  assert.match(strip("ping","18"),/停止Ping/);
  assert.doesNotMatch(strip("home",undefined,true),/192\.0\.2\.4/);
  const { commandHits } = await server.ssrLoadModule("/src/navigation.ts");
  assert.equal(commandHits("忘记密码")[0]?.page, "recovery");
  assert.equal(commandHits("分支排障树")[0]?.page, "branchTree");
  const { cleanTarget, cleanTargetList, ipLabel } =
    await server.ssrLoadModule("/src/targets.ts");
  assert.equal(
    cleanTarget(
      "　ｈｔｔｐｓ：／／１９２．１６８．１．１：４４３／管理　",
      "tcp",
    ),
    "192.168.1.1",
  );
  assert.equal(
    cleanTarget("http://[2001:db8::1]:8080/path", "icmp"),
    "2001:db8::1",
  );
  assert.equal(cleanTarget(" example.org/admin ", "icmp"), "example.org");
  assert.equal(
    cleanTarget(" https://example.org/a?b=c ", "http"),
    "https://example.org/a?b=c",
  );
  assert.equal(cleanTarget(" 192 . 168 . 2 . 1 ", "icmp"), "192.168.2.1");
  assert.equal(
    cleanTargetList(
      "　１９２．１６８．１．１－２５４；\t10.0.0.0 / 28，https://example.org/admin",
    ),
    "192.168.1.1-254\n10.0.0.0/28\nexample.org",
  );
  for (const [ip, expected] of [
    ["100.64.0.0", "运营商 CGNAT"],
    ["100.127.255.255", "运营商 CGNAT"],
    ["100.128.0.0", undefined],
    ["172.16.0.1", "私有局域网"],
    ["172.32.0.1", undefined],
    ["198.19.255.255", "代理虚拟网卡候选"],
    ["198.20.0.1", undefined],
    ["223.5.5.5", "阿里公共 DNS"],
    ["119.29.29.29", "腾讯公共 DNS"],
    ["fd02:39::1", "私有局域网"],
    ["::1", "本机回环"],
  ])
    assert.equal(ipLabel(ip)?.label, expected, ip);
  const {mergeDevices,isCamera,toBatchCamera,lastBatchCameras} = await server.ssrLoadModule("/src/DeviceSelection.tsx");
  assert.deepEqual(mergeDevices([{ip:""},{ip:"10.0.0.1",name:"old"},{ip:"10.0.0.1",name:"new"}]),[{ip:"10.0.0.1",name:"new"}]);
  const { rowKey, conflictingIPs } = await server.ssrLoadModule("/src/scanArrivals.tsx");
  const a={ip:"192.0.2.64",mac:"02-00-00-00-00-01"}, b={...a,mac:"02:00:00:00:00:02"};
  assert.equal(rowKey(a),"192.0.2.64|02:00:00:00:00:01");
  assert.equal(mergeDevices([a,b,{...a,mac:"02:00:00:00:00:01"}]).length,2);
  assert.deepEqual([...conflictingIPs([a,b])],[a.ip]);
  const {physicalHosts}=await server.ssrLoadModule("/src/AssetPage.tsx");
  const observed=physicalHosts([{address:a.ip,state:"up",services:[{port:80,state:"open"}],cameraConflict:true,cameraIdentities:[a,b]}]);
  assert.equal(observed.length,3);
  assert.deepEqual(observed.map(h=>h.services.length),[0,0,1]);
  assert.equal(observed[2].mac,undefined);
  assert.equal(isCamera({ip:"10.0.0.2",hints:"RTSP"}),true);
  assert.equal(isCamera({ip:"10.0.0.3",name:"办公电脑"}),false);
  for (const protocol of ["TDP","Xiongmai","Uniview"]) {
    const cam = {ip:"192.0.2.9",mac:"00:11:22:33:44:55",model:"IPC",vendor:"宇视",protocols:[protocol],urls:["http://192.0.2.88:81/", "http://192.0.2.9:80/", "http://192.0.2.9:81/onvif/device_service"]};
    const handoff = toBatchCamera({ip:cam.ip, vendor:"海康",details:cam});
    assert.equal(handoff.vendor,"onvif"); assert.equal(handoff.baseURL,"http://192.0.2.9:81");
    assert.deepEqual(lastBatchCameras([cam]),[handoff]);
    assert.deepEqual(lastBatchCameras([cam,{...cam,mac:"00:11:22:33:44:66"}]),[]);
  }
  assert.equal(toBatchCamera({ip:"192.0.2.9",vendor:"Not Hikvision"}).vendor,"onvif");
  assert.equal(toBatchCamera({ip:"192.0.2.9",details:{ip:"192.0.2.9",protocols:["DHIP"],httpPort:"8181"}}).vendor,"dahua");
  const { IPBadge, DomesticAdvice } = await server.ssrLoadModule(
    "/src/TargetControls.tsx",
  );
  const markup = (component, props) =>
    renderToStaticMarkup(createElement(component, props));
  assert.match(markup(IPBadge, { value: "100.88.0.3" }), /运营商 CGNAT/);
  assert.equal(markup(IPBadge, { value: "bad input" }), "");
  const s = { samples: [{ protocol: "dns", answers: ["198.19.0.4"] }] };
  assert.match(markup(DomesticAdvice, { session: s }), /代理接管 DNS/);
  const tcp = {
    config: JSON.stringify({ port: 443 }),
    samples: [{ protocol: "tcp", status: "timeout" }],
  };
  assert.match(markup(DomesticAdvice, { session: tcp }), /安全狗/);
  assert.equal(
    markup(DomesticAdvice, { session: { ...tcp, config: '{"port":80}' } }),
    "",
  );
  console.log(
    "PASS target cleaning, abbreviated ranges, offline IPv4/IPv6 badges, DNS and TCP advice",
  );
} finally {
  await server.close();
}
