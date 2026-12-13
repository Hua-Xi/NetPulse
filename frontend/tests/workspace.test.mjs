import { checkNetworkFailures } from "./network-failures.mjs";
import { checkDesktopFailureStates, checkHistoryFailures, checkInventoryFailures } from "./desktop-failure-states.mjs";
import { checkRescueControls, checkRescueInputs } from "./netcard-rescue.mjs";
import assert from "node:assert/strict";
import { readFile, readdir } from "node:fs/promises";
import { createServer } from "vite";
import { chromium } from "playwright-core";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const releaseVersion = (await readFile(new URL("../../VERSION", import.meta.url), "utf8")).trim();
const packageInfo = JSON.parse(await readFile(new URL("../package.json", import.meta.url), "utf8"));
const wailsConfig = JSON.parse(await readFile(new URL("../../wails.json", import.meta.url), "utf8"));
assert.equal(packageInfo.version, releaseVersion);
assert.equal(wailsConfig.info.productVersion, releaseVersion);
const source = new URL("../src/", import.meta.url);
for (const file of await readdir(source)) {
  if (!/\.tsx?$/.test(file)) continue;
  const code = await readFile(new URL(file, source), "utf8");
  assert.doesNotMatch(
    code,
    /\b(?:window\s*\.\s*)?(?:confirm|alert)\s*\(|dangerouslySetInnerHTML/,
    file,
  );
}
const server = await createServer({
  optimizeDeps: { include: ["react", "react-dom", "react-dom/client", "react/jsx-runtime", "react/jsx-dev-runtime"] },
  server: { host: "127.0.0.1", port: 0, strictPort: false, hmr: false },
  logLevel: "error",
});
let browser;
try {
  globalThis.window = {};
  const load = (name) => server.ssrLoadModule("/src/" + name);
  await checkRescueInputs(load);
  const { layoutTree } = await load("TreeMap.tsx");
  const graph = layoutTree({start:"a", nodes:[
    {id:"a",routes:[{next:"a"},{next:"b"},{next:"b"},{next:"c"}]},
    {id:"b",choices:[{next:"a"},{next:"c"},{next:"gone"},{next:""}]},
    {id:"c"}, {id:"orphan",routes:[{next:"orphan"}]},
  ]});
  assert.deepEqual([...graph.links.get("b").keys()],["a","c"]);
  assert.equal(graph.links.get("a").size,3);
  assert.deepEqual([...graph.visited].sort(),["a","b","c"]);
  assert.ok(graph.positions.get("orphan").x > graph.positions.get("c").x);
  const noStart = layoutTree({start:"",nodes:[{id:"x"},{id:"y"}]});
  assert.equal(noStart.visited.size,0);
  assert.equal(noStart.positions.get("x").x,noStart.positions.get("y").x);
  assert.ok(Number.isFinite(layoutTree({start:"",nodes:[]}).width));
  const { parseDXF, drawingImage } = await load("cad.ts");
  const ent = (type, ...pairs) => [0, type, ...pairs];
  const dxf = [
    0,
    "SECTION",
    2,
    "ENTITIES",
    ...ent("LINE", 8, "Walls", 10, 0, 20, 0, 11, 6, 21, 7),
    ...ent(
      "LWPOLYLINE",
      8,
      "Walls",
      70,
      1,
      10,
      0,
      20,
      0,
      42,
      0.2,
      10,
      3,
      20,
      3,
    ),
    ...ent("POLYLINE", 8, "Walls"),
    ...ent("VERTEX", 10, 3, 20, 3),
    ...ent("VERTEX", 10, 6, 20, 6),
    ...ent("SEQEND"),
    ...ent("CIRCLE", 10, 2, 20, 4, 40, 1),
    ...ent("ARC", 10, 2, 20, 2, 40, 1, 50, 350, 51, 30),
    ...ent("TEXT", 8, "Notes", 10, 0, 20, 0, 40, 1, 1, "<valve>"),
    ...ent("MTEXT", 10, 2, 20, 2, 40, 2, 3, "rack", 1, "A"),
    0,
    "ENDSEC",
    0,
    "EOF",
  ].join("\n");
  const drawing = parseDXF(dxf);
  assert.deepEqual(
    drawing.shapes.map((v) => v.kind),
    ["line", "poly", "poly", "circle", "arc", "text", "text"],
  );
  assert.match(
    decodeURIComponent(drawingImage(drawing, false)),
    /&lt;valve&gt;/,
  );
  assert.doesNotMatch(
    decodeURIComponent(drawingImage({ ...drawing, hidden: ["Notes"] }, true)),
    /valve/,
  );
  assert.throws(() => parseDXF("0\nEOF"));
  assert.throws(() => parseDXF("0".repeat(4194305)));
  const office = await load("SymptomVerdict.tsx");
  assert.equal(office.toneLabels.idle, "提示");
  assert.equal(office.officeText("WLAN · MIMO Power Save Mode"), "无线网卡 · 多天线省电模式");
  const { estimateScan } = await load("estimate.ts");
  assert.match(
    estimateScan(
      "192.0.2.0/29,192.0.2.1",
      "192.0.2.2",
      "80,443,8000-8001",
      "8001",
      false,
    ),
    /5 台主机测 3 个 TCP 端口（约 15/,
  );
  assert.match(estimateScan("10.0.0.0/8", "", "80", "", false), /4096/);
  const { readAddresses } = await load("TableLinks.tsx");
  assert.deepEqual(readAddresses("192.0.2.3 00:11:22:33:44:55"), {
    ip: "192.0.2.3",
    mac: "00:11:22:33:44:55",
  });
  assert.equal(readAddresses("2001:db8::9").ip, "2001:db8::9");
  const { latencyTone } = await load("ScopeCursor.tsx");
  assert.deepEqual(
    [29.99, 30, 100, 100.01].map((x) => latencyTone(x)),
    ["accent", "warning", "warning", "danger"],
  );
  assert.equal(latencyTone(0, true), "danger");
  const { AIRoutes } = await load("AIRoutes.tsx");
  const html = renderToStaticMarkup(
    createElement(AIRoutes, {
      text: "工程宝发现 http://evil.invalid",
      jump() {},
    }),
  );
  assert.match(html, /前往「工程宝发现」/);
  assert(!html.includes("evil.invalid"));
  const { groups, toolGroups } = await load("navigation.ts");
  assert.equal(groups.length, 6);
  assert.equal(toolGroups.length, 4);
  assert.deepEqual(
    toolGroups.map((g) => g.items.length),
    [7, 8, 5, 6],
  );
  assert.deepEqual(toolGroups[0].items, ["netcard", "ports", "hosts", "traffic", "fieldserv", "remote", "lanlink"]);
  const { HostList, matchesHostFilter } = await load("AssetPage.tsx");
  const hosts = [
    {
      address: "10.0.0.1",
      state: "up",
      kind: "网关",
      name: "TL-XDR3010",
      services: [{ state: "open", port: 443 }],
    },
    { address: "10.0.0.2", state: "down", services: [] },
    { address: "10.0.0.3", state: "flapping", services: [] },
    { address: "10.0.0.4", state: "neighbor", services: [] },
  ];
  const view = renderToStaticMarkup(createElement(HostList, { hosts }));
  assert.match(view, /仅在线（1）/);
  assert.match(view, /TL-XDR3010/);
  assert.doesNotMatch(view, /10\.0\.0\.2/);
  assert.deepEqual(
    ["仅在线", "有开放端口", "无响应", "疑似休眠/抖动", "仅见 ARP 缓存", "全部"].map(
      (k) => hosts.filter((h) => matchesHostFilter(h, k)).length,
    ),
    [1, 1, 1, 1, 1, 4],
  );
  const { QR, FieldKit } = await load("FieldKit.tsx");
  assert.match(
    renderToStaticMarkup(createElement(QR, { url: "http://192.168.1.2:3000" })),
    /<path[^>]+M/,
  );
  for (const [mode, label] of [
    ["remote", "开启手机遥控"],
    ["morse", "开始闪灯寻线"],
    ["playbook", "一键执行剧本"],
    ["branchTree", "新建排障树"],
    ["selfcheck", "导入远端自检 JSON"],
  ]) {
    assert.match(
      renderToStaticMarkup(createElement(FieldKit, { mode, masked: false })),
      new RegExp(label),
    );
  }
  if (process.platform === "win32" || process.env.NETPULSE_TEST_BROWSER) {
    await server.listen();
    browser = await chromium.launch(
      process.env.NETPULSE_TEST_BROWSER
        ? { executablePath: process.env.NETPULSE_TEST_BROWSER, headless: true }
        : { channel: "msedge", headless: true },
    );
    const page = await browser.newPage({
      colorScheme:"dark",
      viewport: { width: 1440, height: 940 },
    });
    const errors = [];
    page.setDefaultTimeout(9000);
    page.on("pageerror", (e) => {
      errors.push(e.message);
      console.error(e.message);
    });
    await page.addInitScript((releaseVersion) => {
      const listeners={};window.runtime={ClipboardSetText:async text=>{window.copiedRequest=text;return true},EventsOnMultiple:(key,cb)=>{listeners[key]=cb;return ()=>{if(listeners[key]===cb)delete listeners[key]}},EventsOff:()=>{}};window.fieldVoice=key=>listeners["field:voice"]?.(key);
      window.spoken=[];Object.defineProperty(window,"speechSynthesis",{configurable:true,value:{getVoices:()=>window.voiceList||[],speak:u=>window.spoken.push(u.text),cancel:()=>{}}});
      Object.defineProperty(window,"SpeechSynthesisUtterance",{configurable:true,value:class {constructor(text){this.text=text}}});
      window.tones = [];
      window.AudioContext = class {
        state = "running";
        currentTime = 0;
        destination = {};
        async resume() {}
        async close() {
          this.state = "closed";
        }
        createGain() {
          return {
            connect() {},
            disconnect() {},
            gain: { setValueAtTime() {}, exponentialRampToValueAtTime() {} },
          };
        }
        createOscillator() {
          return {
            frequency: { value: 0 },
            connect() {},
            disconnect() {},
            start() {
              window.tones.push(this.frequency.value);
            },
            stop() {},
          };
        }
      };
      const map = document.createElement("canvas");
      map.width = 640;
      map.height = 300;
      const fixture = {
        NetcardInventory: { admin: true, adapters: [{ index: 7, id: "test-adapter", name: "以太网", wired: true, ipv4: true, dhcp: true, metrics: [], liveAddresses: ["192.168.1.40"] }], routes: [] },
        NetcardRescueState: { category: "Public", firewall: [], aliases: [], routes: [
          { index: 7, destination: "0.0.0.0/0", nextHop: "192.168.1.1" },
          { index: 7, destination: "192.168.20.0/24", nextHop: "192.168.1.1" },
        ] },
        NetcardHosts: { revision: "before", entries: [{ line: 0, ip: "192.168.1.20", names: "test.example", enabled: true }], canRestore: true },
        WirelessScan:{aps:[{ssid:"测试热点",bssid:"02:00:00:00:00:01",band:"2.4GHz",channel:1,rssi:-54,quality:91,interface:"Wi-Fi"}],channels:[{band:"2.4GHz",channel:1,count:1,load:91},{band:"2.4GHz",channel:6,count:0,load:0}],recommended24:6,locationDenied:false},
        RoamingView:{running:false,events:[]},FirewallStatus:{networks:[{name:"以太网",profile:"专用"}],profiles:[{name:"专用",enabled:true}],rules:[],conclusion:"选择要检查的端口"},
        ConfigBackups:[{id:"new",device:"192.0.2.2",vendor:"h3c",at:"2026-11-29T12:00:00Z"},{id:"old",device:"192.0.2.2",vendor:"h3c",at:"2026-11-28T12:00:00Z"}],
        CompareConfigs:{added:1,removed:1,lines:[{kind:"delete",text:"description old",old:2},{kind:"add",text:"description new",new:2}]},
        HandoverView:{project:"交付测试",assets:[{id:"NP-DEMO",name:"东门",ip:"192.0.2.10",mac:"02:00:00:00:00:10",state:"在线",area:"东区",port:"7"}],comparison:[{ip:"192.0.2.10",before:"离线",after:"在线",result:"新增上线"}],stageNote:"已对比"},
        SensitiveEvents:[{kind:"poe",summary:"端口重新供电",at:"2026-11-29T12:00:00Z",ok:true}],
        ExportHandover:"交付测试.zip",SecurityBudget:{videoMbps:64,gbMargin:876,tenGbMargin:9336,storageTB:20.74,disks4:6,disks8:3,disks16:2,poeW:228,poePercent:95,poeWarning:true},
        CameraEvidence:{target:"192.0.2.10",rtsp:"24 FPS",ping:"抖动 5 ms",port:"端口 7",conclusion:"近期读数已对齐"},
        TrayEnabled: false,
        BlackboxStatus: { mode: "stopped" },
        BlackboxEvents: [],
        FieldServiceState: { kind: "syslog", logs: [] },
        RunPerf: {
          protocol: "UDP",
          up: {
            mbps: 1.9,
            bytes: 240000,
            seconds: 1,
            sent: 201,
            received: 200,
            lossPercent: 0.498,
            jitterMs: 0.6,
            reordered: 1,
          },
        },
        ReadTraffic: {
          seconds: 2,
          lan: {
            note: "当前仅展示本机进程连接与网卡吞吐，安装 Npcap 后可解锁局域网主机流量 Top N",
          },
          interfaces: [
            { name: "现场以太网", rxMbps: 12, txMbps: 2, rxPps: 30, txPps: 15 },
          ],
          processes: [],
        },
        CameraRules: [
          { id: "gop", title: "关键帧间隔偏长", action: "核对 GOP" },
        ],
        AuditCameras: [
          {
            endpoint: "rtsp://192.0.2.80",
            transport: "TCP",
            tracks: [{ codec: "H264", width: 1920, height: 1080 }],
            metrics: {
              packets: 3,
              missing: 1,
              gaps: 1,
              lossPercent: 25,
              fps: 3,
              mbps: 0.01,
              keyframes: 1,
            },
            tips: [],
          },
        ],
        FiberSpecs:[{id:"1g-sm-10",name:"千兆单模 10 km · LX/LH"}],FiberEvidence:[],
        FiberCalculate:{grade:"healthy",conclusion:"收光健康",marginDB:8},
        FiberOpenTrace:{version:"2",wavelengthNM:1550,index:1.468,pulseNS:50,lengthM:1234,lengthKnown:true,totalLossDB:1.2,events:[{number:1,m:1234,kind:"光纤末端",lossDB:1,reflectionDB:-40,warning:true}],points:[{m:0,db:12},{m:1234,db:3}],warnings:[]},
        HealLatest:{report:{evidence:{index:7,adapter:"测试以太网",admin:true},plans:[{id:"test-plan",title:"刷新 DNS 缓存",tool:"heal_flush_dns",detail:"清理缓存后再解析",guarded:false,needsAdmin:true}]},source:"本机检查"},
        CurrentProject: "default",
        Projects: [{ id: "default", name: "默认现场" }],
        ReadIPAM: {
          cidr: "192.168.0.0/24",
          used: 216,
          free: 38,
          percent: 85.04,
          warning: true,
          cells: Array.from({ length: 254 }, (_, i) => ({
            ip: "192.168.0." + (i + 1),
            status: i < 216 ? "online" : "free",
            note: "",
            reserved: false,
          })),
        },
        PacketCapture: {
          packets: [
            {
              time: "2026-11-29T12:12:12Z",
              source: "192.0.2.1",
              destination: "192.0.2.2",
              protocol: "TCP",
              wire: 64,
              issue: "rst",
              explanation: "连接被对端重置",
            },
          ],
          issues: { rst: 1 },
          reason: "达到采集时限",
        },
        SwitchPorts: ["COM7"],
        SwitchConnect: { ready: true },
        SwitchRead: { text: "SW#", cursor: 3, closed: false },
        CameraLockedHosts:["192.0.2.49"],CameraLoginDetails:{blocked:true,clockSeconds:350,clockWarning:true,macs:["00:11:22:33:44:55 厂商甲","00:11:22:33:44:66 厂商乙"],note:"核对 NVR 旧通道"},
        ReadNVR:{channels:[{id:"2",name:"南门",state:"掉线",reason:"码流不兼容"}],disks:[{id:"1",state:"正常",capacityMB:2048}],notes:[]},
        CameraTemplates:[{ip:"192.0.2.60",name:"旧机东门",mask:"255.255.255.0",gateway:"192.0.2.1"}],
        BlackboxNight:{day:{offline:1,loss:0},night:{offline:3,loss:1},nightPercent:75,warning:"夜间集中掉线，建议核对 PoE 供电。"},
        SwitchApproval: true,
        RunRadar: {
          state: "complete",
          seconds: 5,
          frames: 12,
          broadcastPps: 2,
          multicastPps: 0,
          arpPps: 1,
          duplicatePps: 0,
          videoMbps: 0,
          multicastVideoMbps: 0,
          alerts: ["检测到多 DHCP / 疑似私接小路由器"],
          offers: [{ server: "192.0.2.3", mac: "74:39:89:22:9d:44" }],
        },
        RunSNMP: {
          target: "192.0.2.2",
          ports: [
            {
              index: "1",
              name: "GE1",
              up: true,
              speed: 100,
              flags: ["低速协商"],
            },
          ],
          cpu: [{ index: "1", level: "红牌", percent: 96 }],
          poe:{ports:[{group:"1",port:"7",state:"Delivering",class:0,note:"未开放单口实测瓦数"}],budgets:[{group:"1",percent:50,capacityW:120,usedW:60}]},
          ddm: "设备未开放标准 DDM 指标",
        },
        RunBlame: {
          target: "127.0.0.1",
          interface: "以太网",
          gateway: "192.168.0.1",
          local: { sent: 0 },
          remote: { sent: 0 },
          connected: true,
          http: 503,
          dnsMs: 0,
          tcpMs: 1,
          tlsMs: 0,
          ttfbMs: 2,
          conclusion: "已收到服务端 503",
        },
        TargetBookmarks: [],
        PhysicalProbeAddress: {
          source: "192.0.2.5",
          cidr: "192.0.2.0/24",
          interface: "以太网",
        },
        MACVendor: "TP-Link",
        Topology: { nodes: { "up":{id:"up",label:"192.168.1.1",ip:"192.168.1.1",parent:"fog",uplink:true}, "fog":{id:"fog",label:"未知连接设备（可能经普通交换机或 Wi-Fi 接入）",ip:"",mac:"",evidence:"当前网口",fog:true,parent:""}, "gw":{id:"gw",label:"测试网关",ip:"192.0.2.1",parent:""}, "peer":{id:"peer",label:"192.168.0.100",ip:"192.168.0.100",mac:"",evidence:"ARP",parent:"gw"} } },
        PhotoMap: {
          photo: map.toDataURL(),
          pins: [{ ip: "192.0.2.9", label: "摄像头", x: 0.25, y: 0.4 }],
        },
        PinStatus: [{ ip: "192.0.2.9", status: "success", ms: 12.34 }],
        StartPing: "fixture",
        GetSession: {
          id: "fixture",
          kind: "ping",
          state: "completed",
          target: "192.0.2.1",
          config: "{}",
          stats: {
            sent: 3,
            received: 3,
            minMs: 2,
            avgMs: 12,
            p95Ms: 23,
            jitterMs: 1,
            lossPercent: 0,
          },
          samples: [2, 11, 23].map((rttMs, i) => ({
            seq: i + 1,
            time: new Date(i * 1000).toISOString(),
            status: "success",
            rttMs,
            address: "192.0.2.1",
          })),
        },

        SwitchManual:[{id:"vlan",vendor:"huawei",title:"创建 VLAN",commands:["display vlan"],notes:"查看当前 VLAN",keywords:["VLAN"]}],
        SwitchManualFiles:[],
        PreviewCameraBatch:{ticket:"one-use",rows:[{ip:"192.0.2.50",name:"南门",changes:[{field:"点位名称",before:"南门",after:"东门",known:true}]}]},
        ApplyCameraBatch:[{ip:"192.0.2.50",ok:true,message:"设备已接收变更"}],
        OpenCameraStream:"http://127.0.0.1:19413/v/test",
        SaveCameraMosaic:"camera.png",
        GetVersion: releaseVersion,
        SocketSummary:{total:10,tcp:8,udp:2,states:{ESTABLISHED:4,LISTEN:3,TIME_WAIT:1},processes:[{name:"浏览器示例",count:4}],services:[{name:"TCP/443",count:4}],warnings:[]},
        TraceMAC:{conclusion:"落点为三楼 17 口",hops:[{switch:"192.0.2.10",port:"GE1/0/17",role:"接入口",count:1}],notes:[]},
        CompareDNS:[{source:"测试 DoH",ms:12,ips:["192.0.2.21"],note:"返回地址有差异"}],
        CheckCertificate:{host:"example.test",expires:"2026-12-01",issuer:"测试颁发者",matched:true,trusted:true,days:4,level:"danger",note:"证书将在 7 天内到期"},
        AuditSwitchConfigs:[{device:"lab.cfg",port:"",line:3,title:"发现测试配置隐患",action:"复核此行",level:"warning"}],
        ExportGhost:"test-capsule.html",Broadband:{download:{mbps:88.25,bytes:1000,seconds:1},upload:{mbps:43,bytes:500,seconds:1},note:"回环吞吐"},
        GhostFrames:{id:0,total:0,from:0,frames:[],config:{targets:[]}},
        CurrentWiFi:{index:8,gateway:"192.0.2.1"},
        DefaultNetwork:{name:"以太网",index:8,source:"192.0.2.5",gateway:"192.0.2.1",speed:1000},
        QuickHealthProgress:{running:false,ssid:"TP-LINK_5G_9D44",steps:["本机链路 / Wi-Fi","默认网关","系统代理与 Hosts","DNS","HTTPS"].map((title,i)=>({title,status:"ok",detail:i===0?"Wi-Fi · TP-LINK_5G_9D44 · 信号 81%":"检查通过"})),conclusion:"五项检查通过"},
        CheckEnvironment: {
          hostname: "FIELD-01",
          preferredLink: {name:"以太网",index:8,source:"192.0.2.5",gateway:"192.0.2.1",speed:1000},
          interfaces: [
            {
              up: true,
              index: 8,
              name: "以太网",
              gateways: ["192.0.2.1"],
              addresses: ["192.0.2.5"],
              linkSpeedMbps: 1000,
            },
          ],
          checks: [],
          capabilities: {},
        },
        GetGlossary: {},
        ListHistory: [],
        UIActivity: [],
        SentinelStatus: { running: false },
        AISettings: { active: "", presets: [] },
        AIInterfaces: ["现场有线", "手机热点"],
        AIView: {
          turnId: 1,
          state: "done",
          text: "请前往**工程宝发现**。",
          previous: [],
          cards: [],
          question: "看一下线路",
        },
        BranchTrees:[{name:"链路检查",start:"probe",nodes:[
          {id:"probe",type:"probe",title:"自动测网关",routes:[{next:"lamp"}]},
          {id:"lamp",type:"choice",title:"网口灯亮吗？",choices:[{label:"亮了",next:"yes"},{label:"没亮",next:"no"}]},
          {id:"yes",type:"ending",title:"链路灯已亮",steps:["保存记录"]},
          {id:"no",type:"ending",title:"看看跳线",steps:["检查跳线两头"]}
        ]}],
        TryBranchCard:{next:"done",status:"green",evidence:"示例端口已连接"},
        RunBranchProbe:{next:"lamp",status:"yellow",evidence:"网关暂未应答"},
        ListPlaybooks:[{name:"测试验收",steps:["health"]}],
        RecipeRecording:{active:false,steps:[]},RemoteState:{url:"",pin:"",paired:false},
        ImportSelfcheck:{schema:"netpulse.selfcheck/1",checkedAt:"2026-11-29T00:00:00Z",adapters:1,wifiSignal:82,proxy:"off",routes:4,defaultRoutes:1,gateway:{state:"ok",ms:3},dns:{state:"fail",ms:-1},internet:{state:"unknown",ms:-1}},
        RunPlaybook:{rows:[{step:"五步体检",status:"green",detail:"五项检查通过"}],brief:"五项检查通过"},
        RunMorse:{sent:12,replies:10},
        FieldOptions: {
          adapters: [
            { index: 7, name: "测试网口", prefixes: ["192.0.2.0/24"] },
          ],
          nmap: false,
          npcap: true,
        },
        ScannerOptions: { adapters: [] },
        DiscoveryLast: {},
        DiscoveryFor: {at:"2026-11-29T12:00:00Z", index:7, rounds:1, warnings:[], networks:[],devices:[
          {ip:"192.0.2.52",model:"南门摄像头",mac:"",vendor:"海康",protocols:["ONVIF"],sameSubnet:true},
          {ip:"192.0.2.53",model:"办公电脑",mac:"",vendor:"",protocols:["ARP"],sameSubnet:true}
        ]},
        LiveScanStatus: { running: false, progress: { done: 0, total: 0 } },
        MonitorGatewayExample: "192.0.2.1",
        WorkspaceNames: [],
        MonitorState: { running: false, frames: [], marks: [], events: [] },
        RecentScans: [],
        InventoryList: [],
        LocalPorts: [
          {
            protocol: "tcp",
            address: "127.0.0.1",
            port: 80,
            pid: 42,
            process: "demo",
          },
        ],
      };
      window.go = {
        main: {
          App: new Proxy(
            {},
            {
              get:
                (_, key) =>
                async (...args) => {
                  if (key === "CurrentProject" && !sessionStorage.getItem("boot-retried")) {
                    sessionStorage.setItem("boot-retried","yes");
                    throw Error("现场连接未就绪");
                  }
                  if (window.inventoryFixture) {
                    const data = window.inventoryFixture;
                    if (key === "InventoryList") {
                      if (data.assetFailure) throw Error("SQLite 不可用");
                      return [data.row];
                    }
                    if (key === "InspectionLogs" && data.logFailure) throw Error("本次巡检日志读取中断");
                    if (key === "RecentScans") return data.scans;
                    if (key === "InventoryEdit") {
                      ++data.writes;
                      data.row.name = args[0].name;
                      data.assetFailure = true;
                      return;
                    }
                    if (key === "InventoryDiff") {
                      if (data.diffFailure) throw Error("对照记录读取中断");
                      return {before:"a", after:"b", at:data.row.seen, changes:[{ip:"192.0.2.31",kind:"变化",detail:"早前的差异"}]};
                    }
                  }
                  if (key === "ListHistory" && window.historyFixture) {
                    const data = window.historyFixture;
                    data.reads++;
                    if (data.block) return new Promise(resolve => { data.finish = () => resolve([data.row]); });
                    if (data.failure) throw Error("本地历史数据库不可用");
                    return data.rows;
                  }
                  if (key === "GetHistory" && window.historyFixture) {
                    const data = window.historyFixture;
                    return new Promise(resolve => { data.finishDetails = () => resolve(data.row); });
                  }
                  if (key === window.networkReadFailure) throw Error("测试读取失败 " + key);
                  if (key === "QuickHealthProgress" && window.networkHealthRunning) return { running: true, steps: [] };
                  if (key === "UIActivity" && window.gatewayTask) return [{id:"routeload",kind:"routeload",startedAt:Date.now()}];
                  if (key === "RouteLoadStatus") return {addresses:["192.168.1.10"],client:window.gatewayTask ? {running:true,result:{method:"single"}} : {running:false}};
                  if (key === "LanBenchStatus") return {addresses:["192.168.1.10"], listener:window.testLanListener, client:{running:false,progress:{}}};
                  if (key === "LanBenchReceive") { window.testLanStarts=(window.testLanStarts||0)+1;window.testLanListener={address:"192.168.1.10:37932",port:37932,pin:"4321",busy:false};return; }
                  if (key === "LanBenchStopReceiver") { window.testLanListener=undefined;return; }
                  if (window.dropScenario) {
                    const drop=window.dropScenario;
                    if(key==="DropStart"){drop.active=true;drop.starts=(drop.starts||0)+1;return;}
                    if(key==="DropStop"){drop.active=false;drop.stops++;return;}
                    if(key==="DropOpenInbox"){drop.opens++;return;}
                    if(key==="DropStatus")return {active:drop.active,addresses:[],self:{pinHint:"1234"},peers:[],items:[],autoUntil:0};
                  }
                  if (window.apipaTree && key === "NetcardInventory") {
                    return {admin:true,adapters:[{...fixture.NetcardInventory.adapters[0],
                      index:12,id:"apipa-12",name:"临时网线",ipv4:true,dhcp:true,liveAddresses:["169.254.8.2"],
                      ipv4Evidence:[{ip:"169.254.8.2",prefix:16,classification:"automatic"}]}],routes:[]};
                  }
                  if (window.apipaTree && key === "BranchTrees") return [...fixture.BranchTrees,window.apipaTree];
                  if (window.apipaTree && key === "FieldOptions") return {...fixture.FieldOptions,adapters:
                    window.missingAPIPANic ? fixture.FieldOptions.adapters : [...fixture.FieldOptions.adapters,
                      {index:12,name:"临时网线",prefixes:["169.254.8.2/16"]}]};
                  if (window.apipaTree && key === "RunBranchProbe") {
                    window.apipaProbeArgs=args; return {next:"link_light",status:"yellow",evidence:"测试场景，需人工观察链路灯"};
                  }
                  if (key === "NetcardEngineeringProfiles") return [{key:"direct",name:"169.254 应急直连",dhcp:false,addresses:[{ip:"169.254.250.250",prefix:16,skip:false}]},...(window.savedEngineering ? [window.savedEngineering] : [])];
                  if (key === "NetcardSaveEngineeringProfile") {window.savedEngineering=args[0];return;}
                  if (key === "NetcardApplyEngineeringProfile") {window.engineeringRequest=args;return "已回读 169.254.250.250/16";}
                  if (key === "NetcardRescue") { (window.rescueCalls ||= []).push(args); return; }
                  if(key==="SupportSystem")return "Windows 11 (Build 26100)";
                  if(key==="AISettings"&&window.savedPreset)return {active:window.savedPreset.name,presets:[window.savedPreset]};
                  if(key==="AISavePreset"){window.savedPreset={...args[0],hasKey:!!args[1]};return}
                  if(key==="AIStart"){(window.sentHome??=[]).push(args[0]);return}
                  if(key==="AIPacket"&&args[0]==="environment")return "本轮环境快照";
                  if(key==="OpenSessionBench")return 3;
                  if(key==="CloseSessionBench"){window.benchClosed=args[0];return}
                  if(key==="SessionBenchStatus")return {sink:{running:false},probe:{
                    phase:window.benchActive?"probing":"idle",running:!!window.benchActive,total:8,samples:3,active:0,
                    failures:0,rttMillis:2,baselineMillis:2,gatewayState:"reachable",gatewayMillis:1}};
                  if(key==="StartSessionProbe"){window.benchStarted=args;window.benchActive=true;return}
                  if(key==="StopSessionProbe"){window.benchActive=false;return}
                  if(key==="SessionBaselineScenes")return [];
                  if(key==="SessionBaseline")return {scene:args[0],limit:0};
                  if(key==="SaveSessionBaseline")return {scene:args[0],source:args[1],limit:args[2],saved:"2026-12-02T00:00:00Z"};
                  if(key==="SessionCapacity")return {baseline:2000,used:1500,remaining:500,percent:25,risk:"偏紧"};
                  if(key==="SessionSimulation")return {peak:1900,steps:20,elapsedSeconds:40,fused:true,reason:"达到模拟容量"};
                  if(key==="StartQuickHealth"){window.homeChecks=(window.homeChecks||0)+1;return}
                  if(key==="PrinterGuide")return [{id:"P01",title:"共享驱动核对",codes:["0x00000709"],check:"先打测试页",action:"核对队列名",source:"微软",sources:[],keywords:[]}].filter(x=>!args[0]||x.codes.includes(args[0]));
                  if(key==="PrinterAudit"){window.lastPrinter=args[0];return {os:"Windows 10",bits:"64 位",spooler:"Running",managedDefault:false,queues:[{name:"接待打印机",jobs:2,oldestSeconds:200,port:"WSD-demo",portType:"WSD",driver:"测试驱动",driverType:"v4",isDefault:true}],events:[],ports:[],findings:[],supplies:[],matches:[],receipt:"打印现场 · 已取得三张测试页对照"}}
                  if(key==="PrinterRepair"){window.lastPrinterRepair=args[0];return}
                  if(key==="OfficeCheck" && window.officeClear)return {elapsedMs:10,findings:[{area:"smb",level:"ok",title:"共享端口",detail:"可连通"},{area:"power",level:"info",title:"节能",detail:"需要现场核对"}],sessions:[]};
                  if(key==="OfficeCheck")return {elapsedMs:22,findings:[{area:"smb",level:"warn",title:"已有共享连接",detail:"核对同一主机的旧会话"}],sessions:[{path:"共享测试路径"}]};
                  if(key==="DisconnectShare"){window.lastShare=args;return}
                  if(key==="AssetTimeline")return [{id:"t1",time:"2026-11-28T10:00:00Z",scope:"一楼",changes:[{kind:"新观察到高危端口",ip:"192.0.2.15",detail:"3389/tcp",alert:true}]}];
                  if(key==="UDPDiscover")return {detail:"观察到两个独立服务地址",alerts:["多个 DHCP 服务器"],offers:[]};
                  if(key==="StartGhost"){window.ghostMock=args[0];return 1}
                  if(key==="GhostFrames"&&window.ghostMock){const need=args[0]!==1||args[1]===0;return {id:1,total:1,from:need?0:1,config:window.ghostMock,frames:need?[{at:1720000000000,elapsedMs:3,event:"业务端点出现延迟尖峰",points:[{ok:true,rtt:2},{unknown:true},{unknown:true},{ok:true,rtt:120}]}]:[],note:"采集结束"}}
                  if(key==="StartFieldService" && args[0].kind==="ntp" && args[0].listen.endsWith(":123"))throw new Error("bind: address already in use");
                  if(key==="StartFieldService"){const c=args[0];return window.testFieldState={kind:c.kind,address:c.listen,logs:[]}}
                  if(key==="StopFieldService"){window.testFieldState=undefined;return}
                  if(key==="FieldServiceState"&&window.testFieldState?.kind===args[0])return window.testFieldState;
                  if(key==="FieldServiceState"&&window.hasSyslog)return {kind:"syslog",logs:[{sequence:87,time:"12:00:00",peer:"192.0.2.1",level:"Warn",text:"LINK/3/UPDOWN"}]};
                  if(key==="TranslateSwitchLines")return args[0].map(s=>({matched:s.includes("UPDOWN"),title:"链路变化测试",action:"核对网线"}));
                  if(key==="HealApply")window.healCalls=(window.healCalls||0)+1;
                  if(key==="WirelessScan"&&window.denyLocation)return {locationDenied:true,note:"请打开位置权限",aps:[],channels:[]};
                  if(key==="LocationSettings"){window.openedLocation=true;return}
                  if(key==="FirewallStatus"&&args[1]>0)return {networks:[],profiles:[],protocol:args[0],port:args[1],rules:[{name:"现场服务",action:"放行",conditional:true}],conclusion:"规则对程序有限制",guidance:"请核对服务程序"};
                  if(key==="StartRoaming"){fixture.RoamingView={running:true,events:[{at:"2026-11-29T12:00:00Z",kind:"roam",note:"切换接入点",quality:72}]};return}
                  if(key==="StopRoaming"){fixture.RoamingView.running=false;return}
                  if(key==="SwitchPoECycle"){window.poeCalls=(window.poeCalls||0)+1;return "已重新供电"}
                  if(key==="CameraLens"){window.lensAction=args[2];return}
                  if(key==="ImportVendorRecoveryMaterial")return {name:"ExportFile.xml",mime:"application/xml",digest:"0".repeat(64),payload:btoa("<Recovery/>")};
                  if(key==="SaveVendorRecoveryMaterial"){window.vendorSaved=args[2].payload;return "ExportFile.xml"}
                  if(key==="CameraCredentialStatus")return {site:!!window.cameraSiteCredential,device:!!window.cameraDeviceCredential?.[args[0].ip]};
                  if(key==="SaveCameraCredential"){
                    if(args[1]==="site")window.cameraSiteCredential=true;
                    else (window.cameraDeviceCredential ||= {})[args[0].ip]=true;
                    window.cameraVaultWrite=[args[0].ip,args[1]];
                    return;
                  }
                  if(key==="ClearCameraCredential"){
                    if(args[1]==="site")window.cameraSiteCredential=false;
                    else delete window.cameraDeviceCredential?.[args[0].ip];
                    return;
                  }
                  if(key==="CameraOffSubnet")return args[0].filter(ip=>ip==="192.0.2.50");
                  if(key==="CameraRecoveryCandidates")return [];
                  if(key==="CameraRecoveryQR"){window.recoveryLogin=args[2];return "TEST-ONLY-EMAIL"}
                  if(key==="CheckCameraRecoveryPNG"){window.checkedPNG=args[0];return}
                  if(key==="SaveCameraRecoveryPNG"){window.savedQRSource=args[1];window.savedQRBytes=args[0];return "selected.png"}
                  if(key==="CameraSADPRequest"){
                    window.wireCalls=(window.wireCalls || 0)+1;
                    window.wireArgs=args;
                    return {source:"wire",filename400:args[3].length>=16 ? args[3].slice(-9)+".xml" : "",note400:args[3].length<16?"完整序列号过短":"",qrText:"QUJD".repeat(window.variable400 ? 16+window.wireCalls : 44),questionsKnown:window.wireCalls!==3,
                      enabledQuestions:window.wireCalls===1?[2,11]:[]};
                  }
                  if(key==="CameraSADPReset"){
                    window.resetCalls=(window.resetCalls||0)+1;
                    window.resetTarget=args.slice(0,4);
                    if(args[4]!=="01234567"||args[5]!=="Fixture!234")throw Error("测试输入不匹配");
                    if(window.resetCalls===1)throw Error("结果待核对：回包超时，请先尝试使用新密码登录。");
                    return;
                  }
                  if(key==="SaveHik400Requests"){
                    window.saved400=args;window.file400Calls=(window.file400Calls||0)+1;
                    if(window.save400Mode==="error")throw Error("测试写入失败");
                    return window.save400Mode==="cancel" ? "" : "fixture";
                  }
                  if(key==="CameraSADPSDKRequest"){window.sdkRequests=(window.sdkRequests || 0)+1;return {source:"sdk",qrText:"TEST-ONLY-DEVICE-REQUEST"}}
                  if(key==="CheckRecoveryXML"){
                    const {serial,payload}=args[0], body=atob(payload);
                    const sn="DS-"+"X".repeat(24)+"D62346169";
                    if(body==="QUJD".repeat(44)+sn){
                      if(serial && serial!==sn)throw Error("文件序列号与所选设备不一致。");
                      return {format:"hikvision-400",size:212,serial:sn,challenge:body.slice(0,176)};
                    }
                    if(body==="<Receipt/>") return {format:"xml",root:"Receipt",size:body.length};
                    if(body==="<Challenge>test</Challenge>") return {format:"xml",root:"Challenge",size:body.length};
                    throw Error("无法识别材料格式。");
                  }
                  if(key==="SaveRecoveryRequests"){window.savedImport=args[0];return "fixture.zip"}
                  if(key==="ReadSADPExportFolder")return {ip:args[0],serial:args[1],source:"vendor-export",payload:btoa("<Challenge>test</Challenge>")};
                  if(key==="LANLinkStatus")return {session:{peer:"192.0.2.42",pin:"testpin",origin:"http://192.0.2.1:1234",until:"2027-01-01T00:00:00Z"}};
                  if(key==="ShareRecoveryLANLink"){(window.recoveryShares ||= []).push(args[0].kind);window.sharedOrigin=[args[0].vendor,args[0].source];return}
                  if(key==="ScanRecoveryCameras"){
                    const d={ip:"192.0.2.71",mac:"02:11:22:33:44:55",model:"测试门禁机",serial:"TESTMODEL0000TEST0000ABCDEFD62346169",firmware:"test-v1",activation:"true",protocols:["SADP"]};
                    const rows=[d];
                    if(window.variable400) for(const len of [33,38,9]) rows.push({...d,model:"测试 "+len,ip:"192.0.2."+len,mac:"02:11:22:33:44:"+String(len).padStart(2,"0"),serial:"X".repeat(len-9)+"D62346169"});
                    return rows.map(row=>({...row,index:7,protocol:"SADP",details:row}));
                  }
                  if(key==="CameraSADPReceiptSDKAvailable") return window.receiptSDK !== false;
                  if(key==="CameraSADPReceiptFormat"){
                    const plain=atob(args[0].payload);
                    if(plain==="<Receipt/>")return "xml";
                    if(plain==="QUJD".repeat(43))return "hikvision-receipt";
                    throw Error("unexpected fixture");
                  }
                  if(key==="CameraSADPPlainReceiptReset"){
                    (window.plainReceiptCalls ||= []).push(args);
                    return "";
                  }
                  if(key==="CameraSADPReceiptReset"){
                    (window.receiptResetCalls ||= []).push(args);
                    if(window.rejectReceipt) throw Error("设备明确拒绝了重置");
                    return "";
                  }
                  if(key==="InspectCameraSADP")return {message:"已匹配目标，请使用原厂 XML。",fields:["ProbeMatch/BootTime"]};
                  if(key==="DiscoveryFor")return window.discoveryStarted ? fixture.DiscoveryFor : {};
                  if(key==="Discover"){window.discoveryStarted=true;return fixture.DiscoveryFor}
                  if(key==="ImportMonitorIPs")return args[0].split(/\s+/).map(ip=>({ip,name:ip,protocol:"icmp",group:"未分组",port:0,role:""}));
                  if(key==="StartMonitor"){window.lastMonitorWorkspace=args[0];return}
                  if(key==="ApplyCameraBatch"){window.cameraApplies=(window.cameraApplies||0)+1;window.rebootApproved=args[1].confirmReboot;}
                  if(key==="CameraSnapshots" || key==="CameraExportFrames"){
                    const c=document.createElement("canvas");c.width=16;c.height=9;
                    return args[0].map(d=>({ip:d.ip,name:d.name,captured:"12:34:56",message:"",jpeg:c.toDataURL("image/jpeg")}));
                  }
                  if(key==="SaveCameraMosaic")window.cameraMosaic=args[0];
                  if (key === "ReadIPAM") window.lastIPAM=args[0];
                  if (key === "CreateProject")
                    fixture.Projects.push({ id: "site-2", name: args[0] });
                  if (key === "SaveIPAM")
                    Object.assign(
                      fixture.ReadIPAM.cells.find((c) => c.ip === args[0].ip),
                      args[0],
                      { status: "reserved" },
                    );
                  if (key === "CableEcho") {
                    window.cableCalls = (window.cableCalls || 0) + 1;
                    return {
                      online: window.cableCalls === 1 || !!window.restoreCable,
                      ms: 0.8,
                      observed: new Date().toISOString(),
                    };
                  }
                  if (key === "SaveCableNote") {
                    window.savedCable = args;
                    return;
                  }
                  if (key === "SaveInspectionPNG") {
                    window.inspectionImage = args[0];
                    return "inspection.png";
                  }
                  if (key === "SetTargetBookmark") {
                    const [target, note, star] = args;
                    fixture.TargetBookmarks = fixture.TargetBookmarks.filter(
                      (s) => s.target !== target,
                    );
                    if (star) fixture.TargetBookmarks.push({ target, note });
                    return;
                  }
                  if (key === "MountNode") {
                    const node=fixture.Topology.nodes[args[0]];
                    node.autoParent=node.parent;
                    node.parent=args[1]; node.manual=true;
                  }
                  if (key === "ResetTopologyMount") {
                    for(const node of Object.values(fixture.Topology.nodes)) {
                      if(node.manual && (args[1] || node.id===args[0])) {
                        node.parent=node.autoParent; node.manual=false;
                      }
                    }
                  }
                  if (key === "SavePhotoMap") fixture.PhotoMap = args[0];
                  return fixture[key] ?? [];
                },
            },
          ),
        },
      };
    }, releaseVersion);
    await page.goto(server.resolvedUrls.local[0]);
    assert.equal(await page.title(), "NetPulse · 网脉 · " + releaseVersion);
    await page.getByText("暂时无法读取当前现场").waitFor();
    assert.equal(await page.getByText("首页总览",{exact:true}).count(),0);
    await page.getByRole("button",{name:"重新读取现场"}).click();
    const openSourceNotice = page.getByRole("dialog", { name: "免费开源说明" });
    await openSourceNotice.getByText(/在原交易平台申请退款/).waitFor();
    await openSourceNotice.getByRole("button", { name: "知道了" }).click();
    const heading = (s) =>
      page.getByRole("heading", { name: s, exact: true }).first().waitFor();
    await heading("首页总览");
    const cards = await page.locator(".home-summary .panel").evaluateAll(nodes=>nodes.map(n=>Math.round(n.getBoundingClientRect().top)));
    assert.equal(cards.length,4);assert.equal(new Set(cards).size,1);
    assert.equal(
      await page
        .getByRole("navigation", { name: "主导航", exact: true })
        .getByRole("button")
        .count(),
      6,
    );
    if (process.env.NETPULSE_QA_SHOTS)
      await page.screenshot({
        path: process.env.NETPULSE_QA_SHOTS + "/home-dark.png",
      });
    await page.getByRole("button", { name: "切换至户外浅色" }).click();
    await page.reload();
    await heading("首页总览");
    assert.equal(await openSourceNotice.count(), 0);
    assert.equal(
      await page.locator("html").getAttribute("data-theme"),
      "light",
    );
    await page
      .getByRole("button", { name: "运维工具箱", exact: false })
      .first()
      .click();
    await heading("运维工具箱");
    assert.equal(await page.locator(".tool-group").count(), 4);
    await page.getByRole("textbox", { name: "搜索工具" }).fill("CIDR");
    assert.equal(await page.locator(".tool-group").count(), 1);
    await page.locator(".tool-group button").click();
    await heading("CIDR 计算");
    await page
      .getByRole("button", { name: "返回运维工具箱", exact: false })
      .click();
    async function captureUX(name, anchor) {
      if (!process.env.NETPULSE_UX_SHOTS) return;
      await anchor.evaluate(el=>el.scrollIntoView({block:"center",behavior:"instant"}));
      await page.screenshot({path:process.env.NETPULSE_UX_SHOTS+"/"+name+".png"});
    }
    async function jump(name) {
      await page.keyboard.press("Control+k");
      assert.equal(await page.getByRole("textbox",{name:"搜索功能或工具"}).evaluate(el=>document.activeElement===el),true);
      await page.getByRole("textbox", { name: "搜索功能或工具" }).fill(name);
      await page.keyboard.press("Enter");
      await heading(name);
    }
    await checkHistoryFailures(page, jump);
    await checkInventoryFailures(page, jump);
    await checkDesktopFailureStates(page, jump);
    await checkNetworkFailures(page, jump);
    await page.evaluate(()=>{window.dropScenario={active:false,opens:0,stops:0};});
    await page.keyboard.press("Control+k");
    await page.getByRole("textbox",{name:"搜索功能或工具"}).fill("局域网快传");
    await page.getByRole("dialog").getByRole("button",{name:/跨端直传（局域网快传）.*和手机/}).click();
    await heading("跨端直传");
    const inbox=page.getByRole("region",{name:"收件箱",exact:true});
    await inbox.getByText("对方发来的文字、链接、APK 或海康回执 XML 会显示在这里，收到后可点击接收、一键复制或另存。").waitFor();
    assert.equal(await page.getByRole("checkbox",{name:"切页后继续监听"}).isChecked(),true);
    await inbox.getByRole("button",{name:"打开接收文件夹"}).click();
    await page.waitForFunction(()=>window.dropScenario.opens===1);
    assert.equal(await page.evaluate(()=>window.dropScenario.starts||0),0);
    await page.getByRole("button",{name:"开启快传监听（发现附近设备并接收文件）",exact:true}).click();
    await page.waitForFunction(()=>window.dropScenario.starts===1&&window.dropScenario.active);
    await page.getByRole("button",{name:"同步现场包与图纸",exact:true}).click();
    assert.equal(await page.evaluate(()=>window.dropScenario.stops),0);
    await page.getByRole("button",{name:"局域网快传（传文字/文件）",exact:true}).click();
    await page.getByRole("checkbox",{name:"切页后继续监听"}).uncheck();
    await page.getByRole("button",{name:"同步现场包与图纸",exact:true}).click();
    await page.waitForFunction(()=>window.dropScenario.stops===1);
    await page.getByRole("button",{name:"局域网快传（传文字/文件）",exact:true}).click();
    await page.getByRole("checkbox",{name:"切页后继续监听"}).check();
    assert.equal(await page.evaluate(()=>window.dropScenario.starts),1);
    await page.getByRole("button",{name:"开启快传监听（发现附近设备并接收文件）",exact:true}).click();
    await page.getByRole("button",{name:"关闭快传监听",exact:true}).click();
    await page.waitForFunction(()=>window.dropScenario.stops===2);
    await page.evaluate(()=>{delete window.dropScenario});
    async function checkBox(pageName, label) {
      await jump(pageName);
      const box=page.getByRole("checkbox",{name:label}).first();
      const metrics=await box.evaluate(el=>{const b=el.getBoundingClientRect();const s=getComputedStyle(el.closest("label"));return [b.width,b.height,s.display,s.alignItems,s.flexDirection,s.gap]});
      assert.ok(metrics[0]>=13 && metrics[0]<=20 && metrics[1]>=13 && metrics[1]<=20,pageName+" "+metrics);
      assert.ok(["flex","inline-flex"].includes(metrics[2]));assert.deepEqual(metrics.slice(3),["center","row","8px"]);
    }
    await checkRescueControls(page, jump);
    await jump("摄像头 RTSP 体检");
    await page.getByText(/超过 5 分钟/).first().waitFor();
    await page.getByRole("button",{name:"NVR 体检",exact:true}).click();
    await page.getByLabel("录像机 IP",{exact:true}).fill("192.0.2.66");
    await page.getByLabel("管理员账号",{exact:true}).fill("site-fixture");
    await page.getByLabel("原密码",{exact:true}).fill("fixture-site-password");
    await page.getByLabel("记住到本机加密保险箱",{exact:true}).check();
    await page.getByRole("button",{name:"加密保存凭据",exact:true}).click();
    await page.getByText("本现场默认 · 已记住",{exact:false}).waitFor();
    assert.equal(await page.getByLabel("原密码",{exact:true}).inputValue(),"");
    assert.deepEqual(await page.evaluate(()=>window.cameraVaultWrite),["192.0.2.66","site"]);
    await page.getByLabel("管理员账号",{exact:true}).fill("device-fixture");
    await page.getByLabel("原密码",{exact:true}).fill("fixture-device-password");
    await page.getByLabel("记住到本机加密保险箱",{exact:true}).check();
    await page.getByLabel("保存范围",{exact:true}).selectOption("device");
    await page.getByRole("button",{name:"加密保存凭据",exact:true}).click();
    await page.getByText("此设备 · 已记住",{exact:false}).waitFor();
    assert.deepEqual(await page.evaluate(()=>window.cameraVaultWrite),["192.0.2.66","device"]);
    assert.equal(await page.getByLabel("原密码",{exact:true}).inputValue(),"");
    await page.getByRole("button",{name:"清除此设备凭据",exact:true}).click();
    await page.getByRole("dialog",{name:"确认操作"}).getByRole("button",{name:"确认执行"}).click();
    await page.getByText("此设备 · 已记住",{exact:false}).waitFor({state:"hidden"});
    await page.getByRole("button",{name:"读取录像机",exact:true}).click();
    await page.getByText("码流不兼容",{exact:true}).waitFor();
    await page.getByText(/覆盖天数未提供/).waitFor();
    await page.getByRole("button",{name:"监控批量配置",exact:true}).click();
    await page.getByText("本现场默认 · 已记住",{exact:false}).waitFor();
    assert.equal(await page.getByLabel("原密码",{exact:true}).inputValue(),"");
    await page.getByLabel("管理员账号",{exact:true}).fill("other-device");
    await page.getByLabel("原密码",{exact:true}).fill("not-the-recovery-camera");
    await page.getByRole("button",{name:"打开忘记密码",exact:true}).click();
    await heading("忘记密码");
    const recovery=page.locator("section.camera-recovery");
    assert.equal(await page.getByLabel("管理员账号",{exact:true}).count(),0);
    assert.equal(await page.getByLabel("原密码",{exact:true}).count(),0);
    assert.equal(await recovery.getByText("高级 / 手工模式",{exact:true}).count(),0);
    await recovery.getByText("已有材料 · 导入 XML 或粘贴申请原文",{exact:true}).click();
    const localFile = recovery.getByLabel("导入本地 XML");
    await localFile.setInputFiles({name:"empty.xml",mimeType:"application/xml",buffer:Buffer.alloc(0)});
    await recovery.getByText(/不超过 128 KiB 的非空 XML/).waitFor();
    await localFile.setInputFiles({name:"request.xml",mimeType:"application/xml",buffer:Buffer.from("<Challenge>test</Challenge>")});
    await recovery.getByText(/XML 根元素 Challenge/).waitFor();
    await recovery.getByLabel("粘贴申请原文").fill("LOCAL-FIXTURE");
    await recovery.getByRole("button",{name:"将原文绘制为二维码"}).click();
    const localImage = recovery.getByAltText("本地材料二维码");
    await localImage.waitFor();
    await recovery.getByLabel("粘贴申请原文").fill("changed");
    await localImage.waitFor({state:"detached"});
    await recovery.getByText("已有材料 · 导入 XML 或粘贴申请原文",{exact:true}).click();
    await recovery.getByRole("button",{name:"扫局域网设备",exact:true}).click();
    const wireButton = recovery.getByRole("button",{name:"一键获取重置二维码",exact:true});
    await wireButton.click();
    const wireQR = page.getByRole("dialog",{name:"设备找回二维码"});
    await wireQR.getByText(/海康威视ONLINE/).waitFor();
    await wireQR.getByText("已启用密保题号：2、11",{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>window.wireArgs),[7,"02:11:22:33:44:55","192.0.2.71","TESTMODEL0000TEST0000ABCDEFD62346169"]);
    assert.equal(await page.evaluate(()=>window.sdkRequests || 0),0);
    assert.equal(await wireQR.getByRole("button",{name:"保存请求 .xml 文件"}).count(),0);
    await wireQR.getByRole("button",{name:"复制原始串",exact:true}).click();
    await wireQR.getByText("已复制设备返回的原始串。").waitFor();
    assert.equal(await page.evaluate(()=>window.copiedRequest),"QUJD".repeat(44));
    await wireQR.getByRole("button",{name:"保存二维码 PNG"}).click();
    await wireQR.getByText("已保存 PNG。").waitFor();
    assert.equal(await page.evaluate(()=>window.savedQRSource),"wire");
    await wireQR.getByRole("button",{name:"关闭弹窗"}).click();
    await recovery.getByText("厂商专用通道（一般用户点上面一键二维码即可）",{exact:true}).click();
    await recovery.getByRole("button",{name:"一键导出 400 XML"}).click();
    await wireQR.getByText("已保存 400 申请文件。").waitFor();
    await wireQR.getByRole("button",{name:"关闭弹窗"}).click();
    assert.equal(await page.evaluate(()=>window.wireCalls),1);
    await recovery.getByRole("button",{name:"加入本轮 ZIP"}).click();
    await recovery.getByRole("button",{name:"导出 400 申请 ZIP"}).click();
    await recovery.getByText("已保存 400 申请 ZIP。",{exact:true}).waitFor();
    for (const [name,data] of [["Encrypt.xml","<Receipt/>"],["Encrypt_123.xml","QUJD".repeat(43)]]) {
      await recovery.getByLabel("选择回执 XML").setInputFiles({name,mimeType:"application/xml",buffer:Buffer.from(data)});
      await recovery.getByText("已选择 "+name,{exact:false}).waitFor();
      await recovery.getByLabel("新管理员密码",{exact:true}).fill("Fixture123!");
      await recovery.getByLabel("再次输入新密码",{exact:true}).fill("Fixture123!");
      await recovery.getByRole("button",{name:"重置所选设备密码"}).click();
      await page.getByRole("dialog",{name:"确认操作"}).getByRole("button",{name:"确认执行"}).click();
      await recovery.getByText(/192\.0\.2\.71 已受理/).waitFor();
    }
    assert.equal(await page.evaluate(()=>window.plainReceiptCalls.length),1);
    assert.equal(await page.evaluate(()=>window.receiptResetCalls.length),1);
    const receiptStep = recovery.getByRole("heading", {name:"3 · 设置新密码"});
    const resetCode = recovery.getByLabel("官方安全码", {exact:true});
    const newPassword = recovery.getByLabel("新管理员密码", {exact:true});
    const verifyPassword = recovery.getByLabel("再次输入新密码", {exact:true});
    const writePassword = recovery.getByRole("button", {name:"重置所选设备密码"});
    const fillReset = async () => {
      await resetCode.fill("01234567");
      await newPassword.fill("Fixture!234");
      await verifyPassword.fill("Fixture!234");
    };
    await fillReset();
    await resetCode.fill("ABCDEFGH");
    assert.equal(await writePassword.isEnabled(),true);
    await resetCode.fill("ＡBCDEFGH");
    assert.equal(await writePassword.isDisabled(),true);
    await resetCode.fill("01234567");
    await verifyPassword.fill("different");
    assert.equal(await writePassword.isDisabled(),true);
    await newPassword.fill("摄像头摄像头");
    await verifyPassword.fill("摄像头摄像头");
    assert.equal(await writePassword.isDisabled(),true);
    await fillReset();
    const devicePicker = recovery.getByLabel("发现的设备");
    const deviceValue = await devicePicker.inputValue();
    await devicePicker.selectOption("");
    await recovery.getByText("按序列号或 IP 批量匹配安全码",{exact:true}).click();
    await recovery.getByRole("textbox",{name:/每行填写完整序列号/}).fill("192.0.2.71 01234567");
    await recovery.getByRole("button",{name:"匹配当前设备"}).click();
    await recovery.getByRole("checkbox",{name:"为清单中的设备使用同一新密码"}).check();
    await recovery.getByLabel("共用新密码（8–16 位字母/数字/符号）",{exact:true}).fill("Fixture!234");
    await recovery.getByLabel("确认共用新密码",{exact:true}).fill("Fixture!234");
    await recovery.getByRole("button",{name:"填入此设备"}).click();
    assert.equal(await newPassword.inputValue(),"Fixture!234");
    assert.equal(await verifyPassword.inputValue(),"Fixture!234");
    assert.equal(await devicePicker.inputValue(),deviceValue);
    assert.equal(await resetCode.inputValue(),"01234567");
    assert.equal(await page.evaluate(()=>window.resetCalls||0),0);
    await devicePicker.selectOption("");
    await devicePicker.selectOption(deviceValue);
    assert.equal(await resetCode.inputValue(),"");
    assert.equal(await newPassword.inputValue(),"");
    await fillReset();
    await writePassword.click();
    const confirmReset = page.getByRole("dialog",{name:"确认操作"});
    await confirmReset.getByText(/192\.0\.2\.71.*02:11:22:33:44:55.*D62346169/).waitFor();
    await confirmReset.getByRole("button",{name:"取消",exact:true}).click();
    assert.equal(await page.evaluate(()=>window.resetCalls||0),0);
    await writePassword.click();
    await confirmReset.getByRole("button",{name:"确认执行"}).click();
    await recovery.getByText(/回包超时，请先尝试使用新密码登录/).waitFor();
    await recovery.getByText(/D62346169 · 结果待核对/).waitFor();
    assert.equal(await page.evaluate(()=>window.resetCalls),1);
    assert.equal(await resetCode.inputValue(),"");
    assert.equal(await newPassword.inputValue(),"");
    assert.equal(await verifyPassword.inputValue(),"");
    await fillReset();
    await writePassword.click();
    await confirmReset.getByRole("button",{name:"确认执行"}).click();
    await recovery.getByText(/192\.0\.2\.71 已受理/).waitFor();
    await recovery.getByText(/D62346169 · 已受理/).waitFor();
    assert.equal(await page.evaluate(()=>window.resetCalls),2);
    assert.deepEqual(await page.evaluate(()=>window.resetTarget),[7,"02:11:22:33:44:55","192.0.2.71","TESTMODEL0000TEST0000ABCDEFD62346169"]);
    assert.equal(await writePassword.isDisabled(),true);
    await captureUX("camera-recovery",receiptStep);
    const brand = recovery.getByLabel("设备品牌 / 产品线");
    for (const id of ["dahua","uniview","tplinkcn","mercury","xm","vigi","tapo"]) {
      await brand.selectOption(id);
      assert.equal(await recovery.getByText("3 · 设置新密码").count(),0);
      assert.equal(await recovery.getByRole("button",{name:"一键获取重置二维码"}).count(),0);
      assert.equal(await recovery.getByRole("button",{name:"查看此产品线官方说明"}).count(),1);
    }
    await brand.selectOption("dahua");
    const vendors = recovery;
    assert.equal(await vendors.getByRole("button",{name:"原样另存"}).count(),0);
    await vendors.getByLabel("设备 IPv4").fill("192.0.2.88");
    assert.ok(await vendors.getByRole("button",{name:"打开设备登录页"}).isEnabled());
    await jump("摄像头 RTSP 体检");
    await page.getByRole("button",{name:"监控批量配置",exact:true}).click();
    await page.getByLabel("设备 IP",{exact:true}).fill("192.0.2.50");
    await page.getByLabel("点位名",{exact:true}).fill("南门");
    await page.getByRole("button",{name:"加入列表"}).click();
    await page.getByText(/目标不在本机直连网段 · 192\.0\.2\.50/).waitFor();
    assert(await page.getByRole("button",{name:"打开工程网卡档案 / 加辅助 IP"}).isEnabled());
    const selectedCamera = page.getByRole("checkbox",{name:"本次下发 192.0.2.50"});
    await selectedCamera.uncheck();
    assert.equal(await page.getByRole("button",{name:"预览本批变更"}).isDisabled(), true);
    await page.getByRole("button",{name:"反选",exact:true}).click();
    assert.equal(await selectedCamera.isChecked(), true);
    await page.getByLabel("统一点位名").fill("东门");
    await page.getByRole("button",{name:"预览本批变更"}).click();
    const apply=page.getByRole("button",{name:"确认并下发"});
    await apply.click();await page.getByRole("dialog").getByRole("button",{name:"取消"}).click();
    assert.equal(await page.evaluate(()=>window.cameraApplies || 0),0);
    await apply.click();await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();
    await page.getByText(/设备已接收变更/).waitFor();
    assert.equal(await page.evaluate(()=>window.cameraApplies),1);
    await page.getByLabel("这次改什么").selectOption("reboot");
    await page.getByRole("button",{name:"预览本批变更"}).click();
    await apply.click();
    await page.getByRole("dialog").getByText(/确认重启/).waitFor();
    await page.getByRole("dialog").getByRole("button",{name:"取消"}).click();
    assert.equal(await page.evaluate(()=>window.cameraApplies),1);
    await apply.click();
    await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();
    await page.waitForFunction(()=>window.rebootApproved===true);
    await page.getByLabel("这次改什么").selectOption("encoder");
    await page.getByLabel("I 帧间隔 GOP").fill("50");
    await page.getByLabel("这次改什么").selectOption("clone");
    await page.getByLabel("从台账或配置快照选旧机").selectOption("192.0.2.60");
    await page.getByText(/没有编码快照/).waitFor();
    await page.getByRole("button",{name:"多宫格看图",exact:true}).click();
    await page.route("http://127.0.0.1:19413/**",r=>r.fulfill({contentType:"application/x-ndjson",headers:{"Access-Control-Allow-Origin":"*"},body:JSON.stringify({error:"H.265 当前无法解码"})+"\n"}));
    await page.getByLabel("看图方式").selectOption("live");
    await page.getByRole("button",{name:"开始看图"}).click();
    await page.getByText(/已切到抓图/).waitFor();
    await page.locator(".wall-grid img").waitFor();
    await page.locator(".lens-controls").getByRole("button",{name:"聚焦",exact:true}).click();
    assert.equal(await page.evaluate(()=>window.lensAction),"focus");
    await page.getByRole("button",{name:"停止",exact:true}).click();
    await page.getByRole("button",{name:"保存本页验收拼图 PNG"}).click();
    await page.getByText("拼图已保存").waitFor();
    assert.match(await page.evaluate(()=>window.cameraMosaic),/^iVBOR/);
    await checkBox("小白抓包",/DNS/);
    assert.equal(await page.locator(".capture-filters").evaluate(n=>getComputedStyle(n).columnGap),"16px");
    assert.equal(await page.locator(".panel.rel h2").count(),0);
    await checkBox("交换机终端",/加密保存/);
    await page.getByLabel("查命令或用途").fill("VLAN");
    await page.getByText("创建 VLAN",{exact:true}).click();
    await page.getByText("display vlan",{exact:true}).waitFor();
    await checkBox("工程宝发现",/同时读取本机 ARP/);
    assert.ok(await page.getByRole("button",{name:"在本网卡发现设备"}).evaluate(e=>e.classList.contains("primary")));
    await page.getByRole("button",{name:"在本网卡发现设备"}).click();
    await page.getByRole("button",{name:"继续补扫（累加合并）"}).waitFor();
    await page.getByRole("checkbox",{name:"选择设备 192.0.2.53"}).check();
    await page.getByText("仅支持海康 SADP / 大华 DHIP 设备",{exact:true}).waitFor();
    await captureUX("discovery",page.locator(".device-columns table").first());
    await page.getByRole("button",{name:"打不开监控画面？去摄像头体检 / 看图"}).click();
    await heading("摄像头 RTSP 体检");
    await jump("工程宝发现");
    await page.getByRole("checkbox",{name:"仅筛选摄像头"}).check();
    assert.equal(await page.getByRole("checkbox",{name:"选择设备 192.0.2.53"}).count(),0);
    await page.getByRole("checkbox",{name:"全选筛选结果"}).check();
    await page.getByRole("button",{name:"加入摄像头批量"}).click();
    await page.getByRole("checkbox",{name:"本次下发 192.0.2.52"}).waitFor();
    await jump("工程宝发现");
    await page.getByRole("checkbox",{name:"全选筛选结果"}).check();
    await page.getByRole("button",{name:"加入批量长 Ping"}).click();
    await page.getByRole("button",{name:"开始批量长 Ping"}).click();
    assert.deepEqual(await page.evaluate(()=>window.lastMonitorWorkspace.targets.map(t=>t.ip)),["192.0.2.52","192.0.2.53"]);
    await checkBox("现场网络拓扑",/展开外网路由路径/);
    await page.locator(".rel-canvas").getByText("未知连接设备",{exact:true}).waitFor();
    const node=page.locator(".rel-canvas text").filter({hasText:"可能经普通交换机或 Wi-Fi 接入"});
    await node.waitFor();
    assert.equal(await node.evaluate(el=>el.parentElement.getAttribute("overflow")),"hidden");
    await page.locator(".topology-pagination").scrollIntoViewIfNeeded();
    const pager=await page.locator(".topology-pagination").boundingBox();
    assert.ok(pager && pager.y>=0 && pager.y+pager.height<=await page.locator(".global-status").evaluate(el=>el.getBoundingClientRect().top+1));
    await jump("设备与端口扫描");
    const moreScan = page.locator("details").filter({has:page.getByText("多网段 / 进阶扫描",{exact:true})}).first();
    assert.ok(!await page.getByRole("button",{name:"导入 Nmap XML"}).isVisible());
    await moreScan.locator(":scope > summary").click();
    await moreScan.getByRole("button",{name:"导入 Nmap XML"}).click();
    await moreScan.getByLabel("报告文件").waitFor();
    await moreScan.locator(":scope > summary").click();
    await page.getByRole("button",{name:"填入当前网段"}).click();assert.equal(await page.getByLabel("扫描目标",{exact:true}).inputValue(),"192.0.2.0/24");
    await jump("端口闪灯寻线");
    const seconds=await page.getByLabel("持续秒数").boundingBox();assert.ok(seconds.width>=90 && seconds.width<=120);
    assert.ok(await page.locator("section.panel.field-kit").count());
    await page.getByLabel("设备 IP").fill("192.168.1.4");
    await page.getByRole("button",{name:"开始闪灯寻线"}).click();
    await page.getByText("寻线结束，发出 12 包，收到 10 个回复。").waitFor();
    await jump("远端自检报告");
    await page.getByRole("button",{name:"导入远端自检 JSON"}).click();
    await page.getByText("DNS 服务器 · 无响应").waitFor();
    await jump("分支排障树");
    assert.equal(await page.getByRole("button",{name:"一键执行剧本"}).count(),0);
    await page.getByRole("button",{name:"批量导入 JSON / ZIP"}).waitFor();
    await page.getByRole("button",{name:"新建排障树"}).click();
    assert.equal(await page.getByRole("button",{name:"开始自动排查"}).count(),0);
    const editor=page.locator(".branch-editor");
    await editor.getByLabel("检查工具").selectOption("port_check");
    await editor.getByLabel("TCP 端口",{exact:true}).fill("8443");
    await editor.getByRole("button",{name:"只试跑这一步"}).click();
    await editor.locator('.card-result[data-status="green"]').waitFor();
    assert.equal(await editor.locator("fieldset").first().evaluate(e=>getComputedStyle(e).display),"grid");
    assert.ok((await editor.getByRole("button",{name:"只试跑这一步"}).boundingBox()).height<50);
    await captureUX("branch-editor",editor.locator(".branch-card").first());
    await editor.locator(".branch-palette").getByRole("button",{name:"✨ AI 会诊"}).click();
    assert.equal(await editor.locator("article[data-kind=ai]").count(),1);
    const handoff = editor.locator("article[data-kind=ai]").getByLabel("提供 AI 会诊入口");
    assert.deepEqual(await handoff.evaluate((el) => {
      const style = getComputedStyle(el.closest("label"));
      return [style.flexDirection, style.alignItems];
    }), ["row", "center"]);
    const graph = editor.locator('.tree-map[data-mode="edit"]');
    const startCard = graph.getByRole("button",{name:"自动检查 1",exact:true});
    await editor.getByLabel("卡片标题").fill("甲方复核");
    assert.equal(await graph.getByRole("button",{name:"甲方复核",exact:true}).getAttribute("aria-pressed"),"true");
    await startCard.click();
    assert.equal(await editor.locator("article").count(),1);
    assert.equal(await graph.locator('path[data-active="true"]').count(),2);
    assert.equal(await editor.locator("article").first().getByLabel("跳到哪一步").first().locator("option").filter({hasText:"自动检查 1"}).count(),0);
    await graph.getByRole("button",{name:"甲方复核"}).click();
    await editor.getByRole("button",{name:"删除卡片"}).click();
    await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();
    assert.equal(await graph.getByRole("button",{name:"甲方复核"}).count(),0);
    assert.equal(await editor.getByLabel("跳到哪一步").first().inputValue(),"");
    assert.equal(await graph.locator("path").count(),1);
    await editor.locator(".branch-palette").getByRole("button",{name:"◉ 自动检查"}).click();
    const secondProbe = graph.getByRole("button",{name:"自动检查 3",exact:true});
    const chosenStart = await editor.getByLabel("从哪一步开始").inputValue();
    await editor.getByLabel("跳到哪一步").selectOption(chosenStart);
    assert.equal(await graph.getByRole("button",{name:"排查结论 2"}).getAttribute("data-orphan"),"true");
    await startCard.click();
    // Deleting the start chooses the remaining probe and clears its incoming route.
    await editor.getByRole("button",{name:"删除卡片"}).click();
    await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();
    assert.equal(await secondProbe.getAttribute("aria-pressed"),"true");
    assert.match(await secondProbe.innerText(),/起点/);
    assert.equal(await editor.getByLabel("跳到哪一步").inputValue(),"");
    await editor.getByLabel("检查工具").selectOption("port_check");
    await editor.getByLabel("TCP 端口",{exact:true}).fill("8443");
    const closeEditor = editor.getByRole("button",{name:"关闭编辑"});
    const discardDraft = page.getByRole("dialog",{name:"确认操作"});
    const continueEditing = discardDraft.getByRole("button",{name:"继续编辑",exact:true});
    const discardAndLeave = discardDraft.getByRole("button",{name:"放弃修改并离开",exact:true});
    await closeEditor.click();
    await continueEditing.click();
    await page.getByRole("button",{name:/返回远端自检报告/}).click();
    await continueEditing.click();
    const navHome = page.getByRole("navigation",{name:"主导航"}).getByRole("button",{name:/首页总览/});
    await navHome.click();
    await continueEditing.click();
    await page.keyboard.press("Control+k");
    await page.getByRole("textbox",{name:"搜索功能或工具"}).fill("排障剧本");
    await page.keyboard.press("Enter");
    await continueEditing.click();
    assert.equal(await editor.getByLabel("TCP 端口",{exact:true}).inputValue(),"8443");
    await closeEditor.click();
    await discardAndLeave.click();
    await page.getByRole("button",{name:"开始自动排查"}).click();
    await page.getByRole("button",{name:"没亮",exact:true}).click();
    await page.locator(".tree-evidence").getByText("检查跳线两头").waitFor();
    assert.equal(await page.locator(".tree-map [data-visited=true]").count(),3);
    const origSize = page.viewportSize();
    for (const width of [1024,1366,1680]) {
      await page.setViewportSize({width,height:768});
      const edges = await page.locator(".tree-map").evaluate(async el => {
        await new Promise(ok => requestAnimationFrame(() => requestAnimationFrame(ok)));
        const card = el.querySelector('button[aria-label="链路灯已亮"]').getBoundingClientRect();
        return {left:card.left, right:card.right, viewportRight:el.getBoundingClientRect().right, scrollLeft:el.scrollLeft};
      });
      assert.ok(edges.right > edges.left);
      console.log(`Tree column 3 at ${width}px: right ${edges.right.toFixed(1)}, viewport right ${edges.viewportRight.toFixed(1)}`);
      assert.ok(edges.scrollLeft===0 && edges.right<=Math.min(width,edges.viewportRight)+1,
        `third tree column at ${width}: ${JSON.stringify(edges)}`);
    }
    await page.setViewportSize(origSize);
    await page.locator(".tree-map").getByRole("button",{name:"网口灯亮吗？"}).click();
    await page.getByRole("button",{name:"亮了",exact:true}).click();
    await page.locator(".tree-evidence").getByText("保存记录").waitFor();
    assert.equal(await page.locator(".tree-evidence").getByText("检查跳线两头").count(),0);
    await page.getByRole("button",{name:"编辑剧本"}).click();
    const copyName = editor.getByLabel("剧本名称");
    await copyName.fill("未保存的现场副本");
    await page.getByRole("button",{name:/返回远端自检报告/}).click();
    await continueEditing.click();
    assert.equal(await copyName.inputValue(),"未保存的现场副本");
    await page.getByRole("button",{name:/返回远端自检报告/}).click();
    await discardAndLeave.click();
    await heading("远端自检报告");
    await jump("排障剧本");
    assert.equal(await page.getByRole("button",{name:"新建排障树"}).count(),0);
    await page.getByRole("button",{name:"一键执行剧本"}).click();
    await page.getByRole("button",{name:"复制验收简报"}).waitFor();
    await jump("手机扫码遥控");
    await page.getByRole("button",{name:"开启手机遥控"}).waitFor();
    await jump("首页总览");
    await page.locator(".quick-health summary").click();
    await page.locator(".quick-health").getByText(/TP-LINK_5G_9D44/).waitFor();
    assert.equal(await page.locator(".driver-links").count(),0);
    assert.equal(await page.getByLabel("快速探测目标").inputValue(),"192.0.2.1");
    assert.deepEqual((await page.locator(".quick-grid button strong").allTextContents()).slice(0,2),["上不了网 / 网页打不开","网很卡 / 偶发掉线"]);
    const names = await page.locator(".quick-grid button strong").allTextContents();
    assert.equal(names.length,9);
    assert.ok(names.includes("一键整网监控诊断"));
    assert.ok(names.includes("忘记密码"));
    assert.ok(names.includes("分支排障树"));
    const symptom=page.locator(".symptom-grid");
    const cardRows=await symptom.locator("button").evaluateAll(nodes=>nodes.map(n=>Math.round(n.getBoundingClientRect().top)));
    assert.deepEqual([...new Set(cardRows)].map(y=>cardRows.filter(v=>v===y).length),[3,3,3]);
    const whole=page.getByRole("region",{name:"一键整网监控诊断",exact:true});
    assert.equal(await page.getByText("一键整网监控诊断",{exact:true}).count(),1);
    await symptom.getByRole("button",{name:/一键整网监控诊断/}).click();
    await whole.waitFor();
    await whole.locator("summary").filter({hasText:"手动添加跨网段"}).click();
    const addressUnderEdit=whole.getByPlaceholder("192.168.10.168");
    await addressUnderEdit.fill("192.0.2.233");
    await page.keyboard.press("Control+k");
    await page.getByLabel("搜索功能或工具").fill("一键整网监控诊断");
    await page.keyboard.press("Enter");
    await page.getByLabel("搜索功能或工具").waitFor({state:"hidden"});
    assert.equal(await whole.count(),1);
    assert.equal(await addressUnderEdit.inputValue(),"192.0.2.233");
    await page.getByRole("button",{name:"返回首页工具"}).click();
    await whole.waitFor({state:"hidden"});
    await symptom.getByRole("button",{name:/打印机脱机/}).click();
    await heading("打印机与共享急救");await page.getByText("25 条常见现象速查",{exact:true}).click();await page.getByLabel("按现象或错误码搜索").fill("0x00000709");
    await page.getByText("共享驱动核对",{exact:false}).first().waitFor();
    await page.getByRole("button",{name:"读取打印现场"}).click();
    await page.locator("#printer-details>summary").click();
    await page.getByText("打印现场 · 已取得三张测试页对照").waitFor();
    const clear=page.getByRole("button",{name:"清空这条队列并重启服务"});
    await clear.click();await page.getByRole("button",{name:"取消",exact:true}).click();
    assert.equal(await page.evaluate(()=>window.lastPrinterRepair),undefined);
    await clear.click();await page.getByRole("button",{name:"确认执行",exact:true}).click();
    await page.waitForFunction(()=>window.lastPrinterRepair?.confirmed && window.lastPrinterRepair?.queue==="接待打印机");
    await page.getByRole("button",{name:/回首页选症状/}).click();
    await symptom.getByRole("button",{name:/共享无权限/}).click();
    await page.getByRole("button",{name:"开始办公网检查"}).click();
    await page.locator("#office-details>summary").click();
    await page.getByRole("button",{name:"断开这一条连接"}).click();await page.getByRole("button",{name:"取消",exact:true}).click();
    assert.equal(await page.evaluate(()=>window.lastShare),undefined);
    const officeCard=page.getByRole("region",{name:"办公网排障结论"});
    assert.equal(await officeCard.getAttribute("data-tone"),"warn");
    await page.evaluate(()=>{window.officeClear=true});
    await page.getByRole("button",{name:"按当前选项重新检查"}).click();
    await officeCard.getByText(/0 项异常，0 项需留意/).waitFor();
    assert.equal(await officeCard.getAttribute("data-tone"),"ok");

    await jump("多轮出席矩阵");await page.getByText("局域网变化时光机",{exact:true}).click();
    await page.getByText("新观察到高危端口",{exact:true}).waitFor();
    await jump("二层网络雷达");await page.getByText("免驱动查多台 DHCP",{exact:true}).click();
    await page.getByRole("button",{name:"开始免驱动探测"}).click();
    await page.getByText("观察到两个独立服务地址").waitFor();
    await jump("首页总览");
    await page.locator(".quick-health summary").click();
    const eye=page.getByRole("button",{name:"外发打码"});await eye.click();
    await page.locator(".quick-health").getByText(/Wi-Fi #1/).waitFor();
    assert.equal(await page.locator(".global-status [title='本机主机名']").innerText(),"本机");
    assert.ok(!(await page.locator("body").innerText()).match(/TP-LINK_5G_9D44|FIELD-01/));
    await eye.click();await page.locator(".quick-health").getByText(/TP-LINK_5G_9D44/).waitFor();
    await page.getByRole("button",{name:"Hosts 速查",exact:true}).click();await heading("Hosts 速查");await jump("首页总览");
    await page.getByRole("button", { name: "现场管理", exact: true }).click();
    await page.getByRole("button", { name: "新建", exact: true }).click();
    await page.getByLabel("现场名称").fill("乙现场");
    await page.getByRole("button", { name: "保存", exact: true }).click();
    await page
      .locator('select[aria-label="当前现场"] option[value="site-2"]')
      .waitFor({ state: "attached" });
    await jump("测速与质量");
    await page.getByRole("button",{name:"路由负载模拟",exact:true}).click();
    const load = page.getByRole("region",{name:"路由器混合负载测试"});
    assert.equal(await load.getByLabel("力度").inputValue(),"low");
    assert.equal(await load.getByRole("button",{name:"开始测试",exact:true}).isDisabled(),true);
    assert.equal(await load.getByRole("button",{name:"单机测",exact:true}).count(),0);
    await load.getByLabel("力度").selectOption("extreme");
    assert.equal(await load.getByRole("checkbox").isChecked(),false);
    await page.getByRole("button",{name:"内网对打测速（推荐）",exact:true}).click();
    await page.getByRole("button",{name:"外网 HTTP 测速",exact:true}).click();
    await page.getByRole("button",{name:"外网上下行测速",pressed:true}).waitFor();
    await page.getByRole("button",{name:"单机测速 + 网关带载",exact:true}).click();
    const gatewaySpeed = page.getByRole("region",{name:"单机测速 + 网关带载"});
    await gatewaySpeed.getByLabel("自有测速文件网址").waitFor();
    await page.evaluate(()=>{window.gatewayTask=true});
    await page.getByRole("button",{name:"路由负载模拟",exact:true}).click();
    await load.getByText("另一个测速入口有任务正在运行，可从任务栏返回或停止。").waitFor();
    const gatewayTaskBar = page.getByRole("complementary",{name:"运行中任务"});
    await gatewayTaskBar.getByRole("button",{name:/^路由负载测试/}).click();
    await gatewaySpeed.getByRole("button",{name:"立即停止"}).waitFor();
    await page.evaluate(()=>{window.gatewayTask=false});
    assert.equal(await gatewaySpeed.getByLabel("限速 Mbps（0 = 不限）").inputValue(),"50");
    assert.equal(await gatewaySpeed.getByLabel(/接收端 IP/).count(),0);
    await page.getByRole("button",{name:"外网上下行测速",exact:true}).click();
    await page.getByRole("button",{name:"开始带宽测速",exact:true}).waitFor();
    await page.getByRole("button",{name:"内网对打测速（推荐）",exact:true}).click();
    const startReceiver=page.getByRole("button",{name:"开启测速接收端",exact:true});
    await startReceiver.waitFor();
    assert.equal(await page.evaluate(()=>window.testLanStarts||0),0);
    await startReceiver.click();
    await page.getByText("192.168.1.10:37932",{exact:true}).waitFor();
    await page.getByRole("button",{name:"停止接收端",exact:true}).click();
    await startReceiver.waitFor();
    assert.equal(await page.evaluate(()=>window.testLanStarts),1);
    await page.getByText("旧版双端测速与链路检查",{exact:true}).click();
    await page.getByLabel("对端地址").fill("127.0.0.1:19520");
    await page.getByLabel("一次性口令", { exact: true }).fill("test-session");
    await page.getByRole("button", { name: "开始测速" }).click();
    await page.getByRole("cell", { name: "0.498%" }).waitFor();
    await page.getByRole("button",{name:"NAT / 会话容量"}).click();
    await page.getByLabel("接收端地址").fill("192.0.2.81:19110");
    await page.getByLabel("共享口令").fill("123456");
    await page.getByRole("button",{name:"开始诊断",exact:true}).click();
    await page.getByRole("dialog",{name:"确认操作"}).getByRole("button",{name:"取消"}).click();
    assert.equal(await page.evaluate(()=>window.benchStarted),undefined);
    await page.getByRole("button",{name:"开始诊断",exact:true}).click();
    await page.getByRole("dialog",{name:"确认操作"}).getByRole("button",{name:"确认执行"}).click();
    await page.getByText("金丝雀 RTT 2.0 ms",{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>window.benchStarted),[3,7,"192.0.2.0/24","192.0.2.81",19110,4,"123456"]);
    await page.getByRole("button",{name:"紧急停止",exact:true}).click();
    await page.getByLabel("基准上限（条）",{exact:true}).fill("2000");
    await page.getByRole("button",{name:"保存为空载基准上限"}).click();
    await page.getByLabel("会话数（条）",{exact:true}).fill("500");
    await page.getByText("剩余 25.0% · 偏紧",{exact:true}).waitFor();
    await page.getByText("离线阶梯模拟",{exact:true}).click();
    await page.getByRole("button",{name:"计算模拟台阶"}).click();
    await page.getByText(/模拟稳定峰值 1900/).waitFor();
    await jump("流量 Top N");
    assert.equal(await page.evaluate(()=>window.benchClosed),undefined,"navigation must leave backend tasks running");
    await page.getByRole("button", { name: "采集流量" }).click();
    await page.getByRole("cell", { name: "现场以太网" }).waitFor();
    await page.getByText(/安装 Npcap 后可解锁/).waitFor();
    await jump("摄像头 RTSP 体检");
    await page
      .getByLabel(/RTSP 视频地址/)
      .fill("rtsp://user:fake-secret@192.0.2.80/live");
    await page.getByRole("button", { name: "开始摄像头体检" }).click();
    await page.getByRole("cell", { name: "25%" }).waitFor();
    assert.ok(
      !(await page.getByLabel(/RTSP 视频地址/).inputValue()).includes(
        "fake-secret",
      ),
    );
    await page.getByText("离线监控避坑库（1 条）").click();
    await page.getByText("关键帧间隔偏长", { exact: true }).waitFor();
    await jump("IPAM 地址矩阵");
    await page.locator(".ipam-grid button").first().waitFor();
    assert.equal(await page.evaluate(()=>window.lastIPAM),"192.0.2.0/24");
    await eye.click();
    const last=page.locator(".ipam-grid .last-byte").last();
    assert.equal(await last.innerText(),"254");
    assert.ok(await last.evaluate(el=>parseFloat(getComputedStyle(el).fontSize)>=11 && getComputedStyle(el,"::after").content!=='"**"'));
    await eye.click();
    await page.getByText(/网段地址池即将耗尽/).waitFor();
    assert.equal(await page.locator(".ipam-grid button").count(), 254);
    await page.locator(".ipam-grid button").last().click();
    await page.getByLabel("手动预留", { exact: true }).check();
    await page.getByLabel("备注", { exact: true }).fill("打印机");
    await page.getByRole("button", { name: "保存", exact: true }).click();
    await page.locator('.ipam-grid button[data-state="reserved"]').click();
    assert.equal(
      await page.getByLabel("备注", { exact: true }).inputValue(),
      "打印机",
    );
    await page.getByRole("button", { name: "测延迟", exact: true }).click();
    await heading("单目标深度 Ping");
    assert.equal(
      await page.locator(".target-field input").inputValue(),
      "192.168.0.254",
    );
    await jump("二层网络雷达");
    await page.getByLabel("发送一次 DHCP Discover").check();
    await page.getByRole("button", { name: "开始采集" }).click();
    await page
      .getByText("检测到多 DHCP / 疑似私接小路由器", { exact: true })
      .waitFor();
    await page.getByRole("cell", { name: "192.0.2.3" }).waitFor();
    await jump("交换机端口体检");
    await page.getByLabel("交换机管理 IP").fill("192.0.2.2");
    await page.getByLabel("只读团体名").fill("test-local-key");
    await page.getByRole("button", { name: "读取交换机" }).click();
    await page.getByText("设备未开放标准 DDM 指标").waitFor();
    assert.equal(await page.locator(".jack-grid .jack").count(),24);await page.getByLabel("面板端口数").selectOption("48");assert.equal(await page.locator(".jack-grid .jack").count(),48);
    assert.equal(await page.getByLabel("只读团体名").inputValue(), "");
    await jump("IPAM 地址矩阵");
    await page.getByRole("button", { name: "查看地址矩阵" }).click();
    await page.locator(".ipam-grid button").last().click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "声光寻线" })
      .click();
    await heading("声光寻线");
    assert.equal(
      await page.getByLabel("目标 IP", { exact: true }).inputValue(),
      "192.168.0.254",
    );
    await page.getByLabel("声音", { exact: true }).selectOption("off");
    await page.getByRole("button", { name: "开始寻线" }).click();
    await page.getByText("● 目标失联", { exact: true }).waitFor();
    assert.deepEqual(await page.evaluate(() => window.tones), []);
    await page.getByLabel("声音", { exact: true }).selectOption("alarm");
    await page.waitForFunction(() => window.tones.includes(820));
    await page.evaluate(() => {
      window.restoreCable = true;
    });
    await page.getByText(/· 恢复/).waitFor();
    assert(!(await page.evaluate(() => window.tones.includes(320))));
    await page.getByLabel("声音", { exact: true }).selectOption("both");
    await page.waitForFunction(() => window.tones.includes(320));
    await page.getByRole("button", { name: "停止寻线" }).click();
    await page.getByRole("button", { name: "标记对应端口" }).first().click();
    await page.getByLabel("已确认对应端口备注").fill("机柜 7 口");
    await page.getByRole("button", { name: "写入 IPAM 备注" }).click();
    await page.waitForFunction(
      () => window.savedCable?.[0] === "192.168.0.254",
    );
    await jump("光纤与线缆体检");
    await page.getByLabel("实测收光 Rx (dBm)").fill("-12");
    await page.getByRole("button",{name:"计算光衰"}).click();
    await page.getByText("收光健康",{exact:true}).waitFor();
    await page.getByRole("button",{name:"打开 .sor 文件"}).click();
    await page.getByText(/光纤末端 · 损耗/).waitFor();
    const opticalCursor=page.getByLabel("逐点查看光纤曲线，左右方向键切换");await opticalCursor.focus();await opticalCursor.press("ArrowRight");
    await page.locator(".scope-layer").getByText("3.00 dB",{exact:true}).waitFor();
    await page.getByRole("button",{name:"送给 AI 研判"}).waitFor();
    await jump("首页总览");
    await page.getByRole("button",{name:"允许修复",exact:true}).click();
    await page.getByRole("dialog").getByRole("button",{name:"取消"}).click();
    assert.equal(await page.evaluate(()=>window.healCalls||0),0);
    await page.getByRole("button",{name:"允许修复",exact:true}).click();
    await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();
    await page.waitForFunction(()=>window.healCalls===1);
    await jump("网络与业务分锅诊断");
    await page.getByLabel(/目标 IP、域名/).fill("127.0.0.1");
    await page.getByRole("button", { name: "开始分层诊断" }).click();
    await page.getByText("已收到服务端 503").waitFor();
    await page.getByRole("button", { name: "复制微信群聊简报" }).waitFor();
    await jump("AI 指挥台");
    await page.getByRole("button",{name:"配置中心",exact:true}).click();
    for(const [name,base,model] of [["DeepSeek","https://api.deepseek.com/v1","deepseek-chat"],["智谱 GLM","https://open.bigmodel.cn/api/paas/v4","glm-4-flash"],["硅基流动","https://api.siliconflow.cn/v1","deepseek-ai/DeepSeek-V3"],["Lacanien 中转站","https://lacanien.com/v1","deepseek-chat"]]){
      await page.getByRole("button",{name,exact:true}).click();
      assert.equal(await page.getByLabel("Base URL",{exact:true}).inputValue(),base);
      assert.equal(await page.getByLabel("模型标识",{exact:true}).inputValue(),model);
      assert((await page.getByRole("link",{name:name+" 官网"}).getAttribute("href")).startsWith("https://"));
    }
    await page.getByRole("button",{name:"配置中心",exact:true}).click();
    await page
      .getByRole("button", { name: "翻译成发给客户/领导的汇报话术" })
      .click();
    const draft = await page
      .getByRole("textbox", { name: "现场问题或补充线索" })
      .inputValue();
    assert(draft.includes("实测证据"));
    await page.getByRole("button", { name: "前往「工程宝发现」" }).click();
    await heading("工程宝发现");
    await page.getByRole("button", { name: "AI 助手", exact: true }).click();
    assert.equal(
      await page
        .getByRole("textbox", { name: "现场问题或补充线索" })
        .inputValue(),
      draft,
    );
    await page.getByRole("button", { name: "收起诊断助手" }).click();
    await jump("多目标同屏监控");
    const ghostPanel = page.locator("details").filter({has: page.getByText("4 点同轴幽灵丢包取证", {exact:true})});
    const segmentPanel = page.locator("details").filter({has: page.getByText("按位置分组检查丢包", {exact:true})});
    const monitorTab = page.getByRole("navigation", {name:"功能子导航"}).getByRole("button", {name:"多目标同屏监控"});
    for (let repeat = 0; repeat < 8; repeat++) {
      await monitorTab.click();
      assert.equal(await ghostPanel.count(), 1, "重复打开监控页应只保留一个四点取证面板");
      assert.equal(await segmentPanel.count(), 1, "重复打开监控页应只保留一个分段检查面板");
    }
    for (const [query, target] of [["四点", ghostPanel], ["分段丢包诊断", segmentPanel], ["四点", ghostPanel]]) {
      await page.keyboard.press("Control+k");
      await page.getByLabel("搜索功能或工具").fill(query);
      await page.keyboard.press("Enter");
      await target.locator("summary").waitFor();
      await page.waitForFunction(label => Array.from(document.querySelectorAll("details[open] > summary"))
        .some(summary => summary.textContent === label), await target.locator("summary").textContent());
      assert.equal(await ghostPanel.count(), 1);
      assert.equal(await segmentPanel.count(), 1);
    }
    const csvExample = await page.locator("textarea[placeholder^='IP,名称']").getAttribute("placeholder");
    const csvRows = csvExample.split("\n").map(row => row.split(","));
    assert.deepEqual(csvRows[0], ["IP","名称","分组","协议","端口"]);
    assert.ok(csvRows.every(row => row.length === 5));
    await page
      .getByRole("button", { name: "精简挂机视图", exact: false })
      .click();
    await heading("监控挂机视图");
    assert.equal(await ghostPanel.count(), 0);
    assert.equal(await segmentPanel.count(), 0);
    assert.equal(await page.locator(".sidebar").isVisible(), false);
    await page.keyboard.press("Escape");
    await heading("多目标同屏监控");
    assert.equal(await ghostPanel.count(), 1);
    assert.equal(await segmentPanel.count(), 1);
    await jump("单目标深度 Ping");
    assert.equal(await ghostPanel.count(), 0);
    await page.getByRole("button", { name: "一键测默认网关" }).waitFor();
    await page.getByRole("button", { name: "一键测默认网关" }).click();
    const plot = page.locator(".scope-layer rect[tabindex]").first();
    await plot.hover();
    await page.locator(".scope-layer").getByText(/ms/).first().waitFor();
    await page.locator(".scope-layer > g > rect").waitFor();
    await jump("监听端口查进程");
    await page
      .getByRole("cell", { name: "127.0.0.1", exact: true })
      .click({ button: "right" });
    await page.getByRole("button", { name: "追路由 (MTR)" }).click();
    await heading("逐跳路由追踪");
    assert.equal(
      await page.locator(".target-field input").inputValue(),
      "127.0.0.1",
    );
    await jump("现场网络拓扑");
    await page.getByRole("button", { name: "放大拓扑" }).click();
    assert.match(
      await page.locator(".pan-canvas > g").getAttribute("transform"),
      /1.25/,
    );
    await page.getByRole("button", { name: "一键居中" }).click();
    assert.match(
      await page.locator(".pan-canvas > g").getAttribute("transform"),
      /scale\(1\)/,
    );
    await page.locator(".pan-canvas").getByText("↑ 上行 / 宽带出口",{exact:true}).waitFor();
    assert(await page.locator('.pan-canvas path[stroke="var(--info)"]:not([stroke-dasharray])').count()>0,"上行应使用独立实线");
    const label=page.locator(".pan-canvas text").filter({hasText:"未知连接设备"}).first();
    await label.scrollIntoViewIfNeeded();
    const box=await label.boundingBox(), canvasGroup=page.locator(".pan-canvas > g");
    const beforePan=await canvasGroup.getAttribute("transform");
    await page.mouse.move(box.x+3,box.y+box.height/2);
    await page.mouse.down();
    await page.mouse.move(box.x+55,box.y+box.height/2+9,{steps:8});
    await page.mouse.up();
    assert.notEqual(await canvasGroup.getAttribute("transform"),beforePan);
    assert.equal(await page.evaluate(()=>window.getSelection().toString()),"");
    await page.getByRole("button", { name: "现场底图", exact: true }).click();
    const pin = page.getByRole("button", { name: "调整标点 192.0.2.9" });
    await pin.scrollIntoViewIfNeeded();
    const b = await pin.boundingBox();
    await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2);
    await page.mouse.down();
    await page.mouse.move(b.x + b.width / 2 + 38, b.y + b.height / 2 - 13, {
      steps: 5,
    });
    await page.mouse.up();
    await page.waitForFunction(
      () => parseFloat(document.querySelector(".photo-pin").style.left) > 26,
    );
    await page.getByRole("button", { name: "导出巡检平面图 PNG" }).click();
    await page.waitForFunction(() =>
      window.inspectionImage?.startsWith("iVBORw0KGgo"),
    );
    await page.locator('input[type="file"]').setInputFiles({
      name: "hall.dxf",
      mimeType: "application/dxf",
      buffer: Buffer.from(dxf),
    });
    await page.getByRole("button", { name: "确认执行" }).click();
    await page.waitForFunction(() =>
      document
        .querySelector(".rel-photo img")
        ?.src.startsWith("data:image/svg+xml"),
    );
    await page.getByText(/图层 ·/).click();
    await page.getByLabel("Walls", { exact: true }).uncheck();
    await page.getByRole("button", { name: "放大", exact: true }).click();
    await page.getByText("150%", { exact: true }).waitFor();
    await page.getByRole("button", {name:"缩小",exact:true}).click();
    for (const [addr, x] of [["192.0.2.1",25],["192.168.0.100",230]]) {
      await page.getByLabel("从设备列表选点位").selectOption(addr);
      assert.equal(await page.getByLabel("绑定 IP",{exact:true}).inputValue(),addr);
      await page.locator(".rel-photo").click({position:{x,y:24}});
      await page.getByRole("button",{name:"调整标点 "+addr}).waitFor();
    }
    await page.getByLabel("在平面图叠加拓扑连线").check();
    assert.equal(await page.locator(".floor-edges line").count(),1);
    await page.getByRole("button",{name:"调整标点 192.168.0.100"}).click();
    await page.locator(".focused-device").filter({hasText:"192.168.0.100"}).waitFor();

    await page.getByLabel("上联父节点").selectOption("fog");
    await page.getByRole("button",{name:"确认现场挂载"}).click();
    await page.getByRole("button",{name:"取消人工挂载"}).click();
    await page.waitForFunction(()=>document.querySelector(".focused-device")?.textContent.includes("192.168.0.100"));
    await page.getByRole("button",{name:"确认现场挂载"}).click();
    await page.getByRole("button",{name:"清空全部人工挂载"}).click();
    await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();
    await page.waitForFunction(()=>Array.from(document.querySelectorAll("button")).some(b=>b.textContent==="清空全部人工挂载"&&b.disabled));
    await jump("临时现场服务");
    await page.getByRole("button", { name: "启动 SYSLOG" }).waitFor();
    await page.getByRole("button",{name:"NTP 校时",exact:true}).click();
    assert.equal(await page.getByLabel("端口",{exact:true}).inputValue(),"123");
    await page.getByRole("button",{name:"启动 NTP"}).click();
    const fallback=page.getByRole("button",{name:"改用 1123 端口"});
    await fallback.waitFor();
    await captureUX("ntp-123",fallback);
    await fallback.click();
    assert.equal(await page.getByLabel("端口",{exact:true}).inputValue(),"1123");
    await page.getByRole("button",{name:"网关 ARP 哨兵",exact:true}).click();
    await page.getByLabel("盯哪张网卡").waitFor();
    await page.getByLabel(/网关 MAC 变化时对比/).check();
    await page.getByRole("button",{name:"HTTP",exact:true}).click();
    await page.getByLabel("短路径").fill("/fw");
    assert.ok(await page.getByLabel("短路径").evaluate(n=>n.checkValidity()));
    assert.equal(await page.getByLabel("仅首次访问有效（单次锁权）").isChecked(),false);
    await captureUX("field-services", page.getByLabel("短路径"));
    await page.getByRole("button",{name:"SYSLOG",exact:true}).click();
    await page.getByRole("button",{name:"启动 SYSLOG"}).click();
    await page.getByRole("button",{name:"停止服务",exact:true}).click();
    await page.getByRole("button",{name:"启动 SYSLOG"}).waitFor();
    await page.getByRole("button", { name: "TFTP", exact: true }).click();
    assert.ok(
      await page.getByRole("button", { name: "启动 TFTP" }).isDisabled(),
    );
    await jump("小白抓包");
    await page.getByRole("checkbox", { name: "DNS", exact: true }).check();
    await page.getByRole("button", { name: "开始采集", exact: true }).click();
    await page.getByText("连接被对端重置", { exact: true }).waitFor();
    await page.getByRole("button", { name: "保存原始 PCAPNG" }).click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "取消" })
      .click();
    await jump("交换机终端");
    await page.getByLabel("连接方式").selectOption("serial");
    await page.getByRole("button", { name: "连接", exact: true }).click();
    await page.getByLabel("单行命令或登录应答").fill("reload");
    await page.getByRole("button", { name: "发送", exact: true }).click();
    await page
      .getByRole("dialog")
      .getByText(/reload/)
      .waitFor();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "取消" })
      .click();
    await page.getByLabel("单个物理口").fill("GigabitEthernet1/0/7");
    await page.getByRole("button",{name:"PoE 断电重启"}).click();
    await page.getByRole("dialog").getByRole("button",{name:"取消"}).click();
    assert.equal(await page.evaluate(()=>window.poeCalls||0),0);
    await page.getByRole("checkbox",{name:"需确认的操作前备份配置"}).uncheck();
    await page.getByRole("button",{name:"PoE 断电重启"}).click();
    await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();
    await page.getByText("已重新供电",{exact:true}).waitFor();
    await jump("故障黑匣子");
    const blackboxTargets = page.getByLabel("关键目标（1–8 个 IP）");
    assert.ok((await blackboxTargets.boundingBox()).width >= 260);
    await page.getByText(/夜间占全部断线的 75%/).waitFor();
    await page.getByText("此时段没有故障记录").waitFor();
    await jump("监听端口查进程");await page.getByRole("img",{name:"TCP 状态与 UDP 端点分布"}).waitFor();await page.getByText("浏览器示例",{exact:true}).waitFor();
    await jump("测速与质量");await page.getByRole("button",{name:"外网 HTTP 测速",exact:true}).click();await page.getByRole("button",{name:"开始带宽测速"}).click();await page.getByText("下行 88.25 Mbps",{exact:true}).waitFor();
    await jump("单目标深度 Ping");await page.getByLabel("探测协议").selectOption("dns");await page.getByText("多 DNS / DoH 并发比武",{exact:true}).click();await page.getByLabel("要对照的域名").fill("example.test");await page.getByRole("button",{name:"同时查四路 DNS"}).click();await page.getByText("测试 DoH",{exact:true}).waitFor();
    await page.getByText("HTTPS / SSL 证书到期体检",{exact:true}).click();await page.getByLabel("域名或主机:端口").fill("example.test");await page.getByRole("button",{name:"读取证书",exact:true}).click();await page.getByText("剩余 4 天",{exact:true}).waitFor();await page.getByLabel("探测协议").selectOption("icmp");
    await jump("交换机终端");await page.getByText("MAC 物理口溯源",{exact:true}).click();await page.getByLabel("终端 IP 或 MAC").fill("02:00:00:00:00:44");await page.getByRole("button",{name:"追到交换机端口"}).click();await page.getByText("落点为三楼 17 口").waitFor();
    await page.getByText("交换机配置排雷",{exact:true}).click();await page.getByLabel("导入配置（.cfg / .txt）").setInputFiles({name:"lab.cfg",mimeType:"text/plain",buffer:Buffer.from("hostname lab")});await page.getByRole("button",{name:"检查所选配置"}).click();await page.getByText("发现测试配置隐患").waitFor();
    await jump("故障黑匣子");await page.getByText("4 点同轴幽灵丢包取证",{exact:true}).click();await page.getByRole("button",{name:"开始同轴取证"}).click();await page.getByText(/业务端点出现延迟尖峰/).waitFor();await page.getByRole("button",{name:"导出交互式 HTML 时间胶囊"}).click();await page.getByText(/已保存 test-capsule.html/).waitFor();
    await page.evaluate(()=>{window.hasSyslog=true});await jump("临时现场服务");await page.getByRole("checkbox",{name:"英文日志人话翻译"}).check();await page.getByRole("cell",{name:"链路变化测试 · 核对网线",exact:true}).waitFor();
    await page.evaluate(()=>window.fieldVoice("roam"));assert.equal(await page.evaluate(()=>window.spoken.length),0);
    await page.getByRole("button",{name:"语音播报关"}).click();await page.evaluate(()=>window.fieldVoice("roam"));assert.equal(await page.evaluate(()=>window.spoken.length),0);
    await page.evaluate(()=>{window.voiceList=[{lang:"zh-CN",localService:true}];window.fieldVoice("roam");window.fieldVoice("roam")});assert.deepEqual(await page.evaluate(()=>window.spoken),["无线接入点已切换"]);await page.getByRole("button",{name:"语音播报开"}).click();
    await jump("Wi-Fi 信道雷达");
    await page.getByRole("button",{name:"扫描附近 Wi-Fi"}).click();
    await page.getByText("建议先试信道 6").waitFor();await page.getByText("测试热点",{exact:true}).waitFor();
    await page.getByRole("button",{name:"开始漫游记录"}).click();await page.getByText("切换接入点",{exact:true}).waitFor();
    await page.getByRole("button",{name:"停止漫游记录"}).click();
    await page.evaluate(()=>window.denyLocation=true);await page.getByRole("button",{name:"扫描附近 Wi-Fi"}).click();await page.getByRole("button",{name:"打开 Windows 位置权限设置"}).click();assert.equal(await page.evaluate(()=>window.openedLocation),true);
    await jump("监听端口查进程");await page.getByRole("button",{name:"检查入站规则"}).click();await page.getByText("规则对程序有限制",{exact:true}).waitFor();
    await jump("现场交付");await page.getByText("新增上线",{exact:true}).waitFor();
    await page.getByRole("button",{name:"A4 资产二维码打印单"}).click();await page.waitForFunction(()=>document.querySelector(".asset-paper footer")?.textContent.match(/[a-f0-9]{64}/));assert.equal(await page.locator(".asset-paper svg").count(),1);await page.getByLabel("关闭弹窗").click();
    await page.getByRole("button",{name:"导出甲方交付包 ZIP"}).click();if(await page.getByRole("dialog").count())await page.getByRole("dialog").getByRole("button",{name:"确认执行"}).click();await page.getByText(/已保存到 交付测试.zip/).waitFor();
    await jump("摄像头 RTSP 体检");await page.getByText("安防三合一算账器 · 带宽、硬盘与供电",{exact:true}).click();await page.getByRole("button",{name:"计算用量"}).click();await page.getByText("20.74 TB",{exact:true}).waitFor();
    await page.getByText("同一台摄像头 · 视频、网络与端口对照",{exact:true}).click();await page.getByLabel("摄像头 IP",{exact:true}).fill("192.0.2.10");await page.getByRole("button",{name:"查看三段实测"}).click();await page.getByText("近期读数已对齐",{exact:true}).waitFor();
    await jump("交换机终端");await page.getByRole("button",{name:"查看配置备份与对比"}).click();await page.getByRole("button",{name:"对比两份配置"}).click();await page.getByText("新增 1 行 · 删除 1 行").waitFor();assert.equal(await page.locator(".config-diff [data-kind=delete]").count(),1);await page.getByLabel("关闭弹窗").click();
    await page.getByRole("button",{name:"设置与关于",exact:true}).click();
    await heading("关于 NetPulse 网脉 · V" + releaseVersion);
    assert.equal(
      await page
        .getByRole("checkbox", { name: "关闭主窗口时最小化到系统托盘" })
        .isChecked(),
      false,
    );
    await page.getByText("查看完整开源许可证").click();
    await page
      .locator("pre")
      .filter({ hasText: "GNU GENERAL PUBLIC LICENSE" })
      .waitFor();
    await jump("单目标深度 Ping");
    await page
      .getByRole("textbox", { name: "目标地址", exact: true })
      .fill("ｈｔｔｐｓ：／／１９２．１６８．１．９／路由器");
    await page.locator(".target-menu summary").click();
    await page.getByPlaceholder("例如：机房主路由").fill("机房路由");
    await page.getByRole("button", { name: "☆ 收藏当前目标" }).click();
    await page.waitForFunction(() =>
      document
        .querySelector('.target-menu option[value="192.168.1.9"]')
        ?.textContent.includes("机房路由"),
    );
    await jump("网段批量 Ping");
    await page.getByRole("button", { name: "自动填入本机所在网段" }).click();
    assert.equal(
      await page.locator(".target-field textarea").inputValue(),
      "192.0.2.0/24",
    );
    await jump("MAC 互转");
    await page.getByPlaceholder("00:11:22:33:44:55").fill("7439-8900-0001");
    await page.getByText("厂商 · TP-Link").waitFor();
    await jump("首页总览");
    await page.setViewportSize({ width: 720, height: 720 });
    if (process.env.NETPULSE_QA_SHOTS)
      await page.screenshot({
        path: process.env.NETPULSE_QA_SHOTS + "/home-light-720.png",
      });
    const sizes = await page.evaluate(() => {
      const n = document.querySelector(".sidebar nav"),
        p = document.querySelector(".content");
      return [n.clientHeight, n.scrollHeight, p.clientWidth, p.scrollWidth];
    });
    assert(sizes[1] <= sizes[0] + 1, "小屏导航溢出 " + sizes);
    assert(sizes[3] <= sizes[2] + 1, "小屏首页横向溢出 " + sizes);
    await jump("单目标深度 Ping");
    assert(await page.getByLabel("目标地址",{exact:true}).evaluate(el=>parseFloat(getComputedStyle(el).paddingLeft)>=34));
    assert(await page.getByLabel("导出格式",{exact:true}).evaluate(el=>el.getBoundingClientRect().width>=96));
    await jump("首页总览");
    assert(await page.locator(".heal-panel").evaluate(el=>parseFloat(getComputedStyle(el).paddingLeft)>=16));
    const promptBox=page.getByPlaceholder("直接说你遇到的问题，交给 AI 多步自动排查…");
    await promptBox.fill("打开网页慢");await promptBox.press("Enter");
    const setup=page.getByRole("dialog",{name:"选平台，贴 Key，就能开始排查"});
    await setup.waitFor();
    assert.equal(await setup.getByRole("button",{name:"DeepSeek",exact:true}).getAttribute("aria-pressed"),"true");
    assert.equal(await setup.getByLabel("Base URL",{exact:true}).isVisible(),false);
    assert.equal(await setup.getByLabel("API Key",{exact:true}).inputValue(),"");
    const gap=await setup.getByLabel("API Key",{exact:true}).evaluate(el=>el.getBoundingClientRect().top-el.previousElementSibling.getBoundingClientRect().bottom);
    assert.equal(gap,6,"API Key 标签间距");

    assert.equal(await page.evaluate(()=>window.sentHome?.length||0),0);
    await setup.getByRole("button",{name:"智谱 GLM",exact:true}).click();
    await setup.getByText("高级接口参数", {exact:true}).click();
    const egress = setup.getByRole("combobox",{name:"AI 出口网卡", exact:true});
    assert.equal(await egress.inputValue(),"");
    await egress.selectOption("手机热点");
    await setup.getByText("高级接口参数", {exact:true}).click();
    await setup.getByLabel("API Key",{exact:true}).fill("local-test-placeholder");
    await setup.getByRole("button",{name:"保存并启用"}).click();
    await page.waitForFunction(()=>window.sentHome?.length===1);
    assert.equal(await page.evaluate(()=>window.savedPreset.egressInterface),"手机热点");
    const first=await page.evaluate(()=>window.sentHome[0]);
    assert.equal(first.mode,"agent");assert.equal(first.evidence,"本轮环境快照");assert.equal(first.prompt,"打开网页慢");
    await jump("首页总览");
    await promptBox.fill("偶尔掉线");await page.getByRole("button",{name:"交给 AI 查"}).click();
    await page.waitForFunction(()=>window.sentHome?.length===2);assert.equal(await setup.count(),0);
    await jump("AI 指挥台");
    await eye.click();
    await page.getByText("仅发送脱敏文字，不附带现场记录。",{exact:true}).waitFor();
    await page.getByLabel("现场问题或补充线索",{exact:true}).fill("MAC:02009CEEFF04 IP_192.0.2.66 延迟 38.5 ms");
    await page.getByRole("button",{name:"发送问题",exact:true}).click();
    await page.waitForFunction(()=>window.sentHome?.length===3);
    const summaryOnly=await page.evaluate(()=>window.sentHome[2]);
    assert.ok(summaryOnly.handoff && summaryOnly.mode==="teach" && !summaryOnly.evidence && !summaryOnly.allRead);
    assert.deepEqual(summaryOnly.scope,[]);
    assert.doesNotMatch(summaryOnly.prompt,/02009C|192\.0\.2/);
    assert.match(summaryOnly.prompt,/38\.5 ms/);
    await eye.click();
    await jump("首页总览");await page.locator(".symptom-grid").getByRole("button",{name:/上不了网/}).click();
    await page.waitForFunction(()=>window.homeChecks===1);
    const help=page.getByRole("button",{name:/还是不会修/});
    await page.evaluate(()=>Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async s=>window.helpCopy=s}}));
    await help.click();const brief=await page.evaluate(()=>window.helpCopy);
    assert(brief.split("\n").length<=5 && brief.includes("Windows 11")&&!/TP-LINK|FIELD-01|192\.0\.2\.1/.test(brief));
    for(const [query,headingName,tab] of [["四点","多目标同屏监控",""],["宽带","测速与质量","外网 HTTP 测速"],["CGNAT","测速与质量","NAT / 会话容量"],["xlsx","现场交付",""],["NVR","摄像头 RTSP 体检","NVR 体检"],["254","IPAM 地址矩阵",""]]){
      await page.keyboard.press("Control+k");await page.getByLabel("搜索功能或工具").fill(query);
      await page.keyboard.press("Enter");await heading(headingName);
      if (tab) await page.getByRole("button", {name:tab, exact:true, pressed:true}).first().waitFor();
    }
    await page.setViewportSize({width:1440,height:940});
    for(const [route,label,button] of [
      ["测速与质量","采样秒数","开始测速"],["Wi-Fi 信道雷达","采样间隔（秒）","开始漫游记录"],
      ["摄像头 RTSP 体检","采样秒数","开始摄像头体检"],["IPAM 地址矩阵","IPv4 /24 网段","查看地址矩阵"],["现场交付","IPAM 网段","刷新交付明细"]
    ]){
      await jump(route);
      if(route==="测速与质量") await page.getByText("旧版双端测速与链路检查",{exact:true}).click();
      const field=await page.getByLabel(label,{exact:true}).boundingBox();
      const action=await page.getByRole("button",{name:button,exact:true}).boundingBox();
      assert(field&&action&&[field.height,action.height].every(n=>n>=36 && n<=38),route+" 控件高度 "+JSON.stringify([field,action]));
      if(action.x>field.x+field.width)assert(Math.abs(field.y+field.height-action.y-action.height)<=1,route+" 表单未对齐");
    }
    await jump("光纤与线缆体检");

    const spec=page.locator(".fiber-spec-field select");
    assert.equal(await spec.locator("option:checked").textContent(),"千兆单模 10 km · LX/LH");
    assert(await spec.evaluate(el=>{
      const ctx=document.createElement("canvas").getContext("2d"),style=getComputedStyle(el);
      ctx.font=style.font;
      const space=el.clientWidth-parseFloat(style.paddingLeft)-parseFloat(style.paddingRight)-24;
      return el.clientWidth>=210 && space>=ctx.measureText(el.selectedOptions[0].textContent).width;
    }),"光模块型号显示不全");
    for(const name of ["计算光衰","打开 .sor 文件","刷新记录"]){
      const h=(await page.getByRole("button",{name,exact:true}).boundingBox()).height;
      assert(h>=36 && h<=38,name+" 高度 "+h);
    }
    const apipaTree = JSON.parse(await readFile(new URL("../../playbooks/04-apipa-169.netpulse-playbook.json", import.meta.url), "utf8"));
    await page.evaluate(tree => { window.apipaTree=tree; },apipaTree);
    await jump("工程宝网卡管家");
    // The previously selected adapter was unplugged. Choose the new physical interface explicitly.
    await page.getByLabel("档案目标网卡").selectOption("12");
    await page.getByRole("button",{name:"进入 169.254 排障树"}).click();
    await page.getByLabel("选择排障树").getByRole("option",{name:apipaTree.name}).waitFor({state:"attached"});
    assert.equal(await page.getByLabel("选择排障树").inputValue(),apipaTree.name);
    assert.equal(await page.getByLabel("现场网卡",{exact:true}).inputValue(),"12");
    await page.getByRole("button",{name:"开始自动排查"}).click();
    await page.getByText("所接网口的链路灯亮吗？",{exact:true}).last().waitFor();
    assert.deepEqual(await page.evaluate(()=>window.apipaProbeArgs),[apipaTree.name,"local","",12]);
    await page.evaluate(()=>{window.missingAPIPANic=true;});
    await jump("工程宝网卡管家");
    await page.getByRole("button",{name:"进入 169.254 排障树"}).click();
    await page.getByText("刚才所选网卡已不可用，请重新选择当前现场网卡。").waitFor();
    assert.equal(await page.getByRole("button",{name:"开始自动排查"}).isDisabled(),true);
    await page.getByLabel("现场网卡",{exact:true}).selectOption("7");
    assert.equal(await page.getByRole("button",{name:"开始自动排查"}).isEnabled(),true);
    assert.deepEqual(errors, []);
    console.log(
      "PASS Edge · themes, six navigation groups, shortcuts, home AI setup and resume, masked help, 720px layout and six form baselines",
    );
  }
  console.log(
    "PASS safe UI, address parsing, scan estimates, latency thresholds, internal route cards",
  );
} finally {
  await browser?.close();
  await server.close();
}
