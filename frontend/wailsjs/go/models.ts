export namespace ai {
	
	export class Card {
	    id: number;
	    name: string;
	    risk: string;
	    args: string;
	    status: string;
	    summary: string;
	    durationMs: number;
	    page: string;
	    sessionId: string;
	
	    static createFrom(source: any = {}) {
	        return new Card(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.risk = source["risk"];
	        this.args = source["args"];
	        this.status = source["status"];
	        this.summary = source["summary"];
	        this.durationMs = source["durationMs"];
	        this.page = source["page"];
	        this.sessionId = source["sessionId"];
	    }
	}
	export class Exchange {
	    prompt: string;
	    answer: string;
	
	    static createFrom(source: any = {}) {
	        return new Exchange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.prompt = source["prompt"];
	        this.answer = source["answer"];
	    }
	}
	export class Preset {
	    egressInterface?: string;
	    voice: string;
	    systemPrompt: string;
	    name: string;
	    protocol: string;
	    baseUrl: string;
	    model: string;
	    timeout: number;
	    maxSteps: number;
	    cooldown: number;
	    mask: boolean;
	    hasKey: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Preset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.egressInterface = source["egressInterface"];
	        this.voice = source["voice"];
	        this.systemPrompt = source["systemPrompt"];
	        this.name = source["name"];
	        this.protocol = source["protocol"];
	        this.baseUrl = source["baseUrl"];
	        this.model = source["model"];
	        this.timeout = source["timeout"];
	        this.maxSteps = source["maxSteps"];
	        this.cooldown = source["cooldown"];
	        this.mask = source["mask"];
	        this.hasKey = source["hasKey"];
	    }
	}
	export class Settings {
	    active: string;
	    presets: Preset[];
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.presets = this.convertValues(source["presets"], Preset);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Turn {
	    prompt: string;
	    mode: string;
	    evidence: string;
	    scope: string[];
	    allRead: boolean;
	    automatic: boolean;
	    handoff?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Turn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.prompt = source["prompt"];
	        this.mode = source["mode"];
	        this.evidence = source["evidence"];
	        this.scope = source["scope"];
	        this.allRead = source["allRead"];
	        this.automatic = source["automatic"];
	        this.handoff = source["handoff"];
	    }
	}
	export class View {
	    startedAt?: number;
	    question: string;
	    turnId: number;
	    state: string;
	    paused: boolean;
	    text: string;
	    error: string;
	    cards: Card[];
	    previous: Exchange[];
	    handoff?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startedAt = source["startedAt"];
	        this.question = source["question"];
	        this.turnId = source["turnId"];
	        this.state = source["state"];
	        this.paused = source["paused"];
	        this.text = source["text"];
	        this.error = source["error"];
	        this.cards = this.convertValues(source["cards"], Card);
	        this.previous = this.convertValues(source["previous"], Exchange);
	        this.handoff = source["handoff"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace auditlog {
	
	export class Event {
	    at: string;
	    kind: string;
	    summary: string;
	    ok: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.kind = source["kind"];
	        this.summary = source["summary"];
	        this.ok = source["ok"];
	    }
	}

}

export namespace autoheal {
	
	export class Evidence {
	    index: number;
	    adapterId: string;
	    adapter: string;
	    exit: string;
	    admin: boolean;
	    dhcp: boolean;
	    addresses: string[];
	    staticPrefixes: string[];
	    gateway: string;
	    dns: string[];
	    office: boolean;
	    badNeighbor: boolean;
	    metricConflict: boolean;
	    proxy?: string;
	    proxyRefused: boolean;
	    gatewayTest: string;
	    dnsTest: string;
	    connectivity: string;
	    fallbackDNS: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Evidence(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.adapterId = source["adapterId"];
	        this.adapter = source["adapter"];
	        this.exit = source["exit"];
	        this.admin = source["admin"];
	        this.dhcp = source["dhcp"];
	        this.addresses = source["addresses"];
	        this.staticPrefixes = source["staticPrefixes"];
	        this.gateway = source["gateway"];
	        this.dns = source["dns"];
	        this.office = source["office"];
	        this.badNeighbor = source["badNeighbor"];
	        this.metricConflict = source["metricConflict"];
	        this.proxy = source["proxy"];
	        this.proxyRefused = source["proxyRefused"];
	        this.gatewayTest = source["gatewayTest"];
	        this.dnsTest = source["dnsTest"];
	        this.connectivity = source["connectivity"];
	        this.fallbackDNS = source["fallbackDNS"];
	    }
	}
	export class Plan {
	    id: string;
	    tool: string;
	    title: string;
	    detail: string;
	    needsAdmin: boolean;
	    guarded: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.tool = source["tool"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.needsAdmin = source["needsAdmin"];
	        this.guarded = source["guarded"];
	    }
	}
	export class Report {
	    evidence: Evidence;
	    plans: Plan[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.evidence = this.convertValues(source["evidence"], Evidence);
	        this.plans = this.convertValues(source["plans"], Plan);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Outcome {
	    before: Report;
	    after: Report;
	    backupId: string;
	    summary: string;
	    guard: netcard.GuardStatus;
	
	    static createFrom(source: any = {}) {
	        return new Outcome(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.before = this.convertValues(source["before"], Report);
	        this.after = this.convertValues(source["after"], Report);
	        this.backupId = source["backupId"];
	        this.summary = source["summary"];
	        this.guard = this.convertValues(source["guard"], netcard.GuardStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace baseline {
	
	export class Item {
	    key: string;
	    before: string;
	    after: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.before = source["before"];
	        this.after = source["after"];
	    }
	}
	export class Diff {
	    before: string;
	    after: string;
	    items: Item[];
	
	    static createFrom(source: any = {}) {
	        return new Diff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.before = source["before"];
	        this.after = source["after"];
	        this.items = this.convertValues(source["items"], Item);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Reading {
	    ip: string;
	    status: string;
	    ms: number;
	
	    static createFrom(source: any = {}) {
	        return new Reading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.status = source["status"];
	        this.ms = source["ms"];
	    }
	}
	export class Snapshot {
	    time: string;
	    facts: Record<string, string>;
	    latency: Reading[];
	    scan: string;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.facts = source["facts"];
	        this.latency = this.convertValues(source["latency"], Reading);
	        this.scan = source["scan"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace blackbox {
	
	export class Config {
	    targets: string[];
	    interval: number;
	    days: number;
	    threshold: number;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.interval = source["interval"];
	        this.days = source["days"];
	        this.threshold = source["threshold"];
	    }
	}
	export class Snapshot {
	    at: number;
	    gateway: string;
	    internet: string;
	    routes?: number;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.gateway = source["gateway"];
	        this.internet = source["internet"];
	        this.routes = source["routes"];
	    }
	}
	export class Event {
	    snapshot?: Snapshot;
	    start: number;
	    end: number;
	    target: string;
	    kind: string;
	    rounds: number;
	    peakMs: number;
	    lossPercent: number;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.snapshot = this.convertValues(source["snapshot"], Snapshot);
	        this.start = source["start"];
	        this.end = source["end"];
	        this.target = source["target"];
	        this.kind = source["kind"];
	        this.rounds = source["rounds"];
	        this.peakMs = source["peakMs"];
	        this.lossPercent = source["lossPercent"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PeriodCounts {
	    offline: number;
	    loss: number;
	
	    static createFrom(source: any = {}) {
	        return new PeriodCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.offline = source["offline"];
	        this.loss = source["loss"];
	    }
	}
	export class NightReport {
	    day: PeriodCounts;
	    night: PeriodCounts;
	    nightPercent: number;
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new NightReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.day = this.convertValues(source["day"], PeriodCounts);
	        this.night = this.convertValues(source["night"], PeriodCounts);
	        this.nightPercent = source["nightPercent"];
	        this.warning = source["warning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Status {
	    mode: string;
	    config: Config;
	    updated: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.config = this.convertValues(source["config"], Config);
	        this.updated = source["updated"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace blamesplit {
	
	export class Echo {
	    sent: number;
	    received: number;
	    meanMs: number;
	    spreadMs: number;
	
	    static createFrom(source: any = {}) {
	        return new Echo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sent = source["sent"];
	        this.received = source["received"];
	        this.meanMs = source["meanMs"];
	        this.spreadMs = source["spreadMs"];
	    }
	}
	export class Report {
	    target: string;
	    interface: string;
	    gateway: string;
	    local: Echo;
	    dnsMs: number;
	    ips: string[];
	    remote: Echo;
	    hops: mtr.Hop[];
	    tcpMs: number;
	    tlsMs: number;
	    ttfbMs: number;
	    http: number;
	    connected: boolean;
	    error: string;
	    conclusion: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.interface = source["interface"];
	        this.gateway = source["gateway"];
	        this.local = this.convertValues(source["local"], Echo);
	        this.dnsMs = source["dnsMs"];
	        this.ips = source["ips"];
	        this.remote = this.convertValues(source["remote"], Echo);
	        this.hops = this.convertValues(source["hops"], mtr.Hop);
	        this.tcpMs = source["tcpMs"];
	        this.tlsMs = source["tlsMs"];
	        this.ttfbMs = source["ttfbMs"];
	        this.http = source["http"];
	        this.connected = source["connected"];
	        this.error = source["error"];
	        this.conclusion = source["conclusion"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace cameradesk {
	
	export class CredentialStatus {
	    site: boolean;
	    device: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CredentialStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.site = source["site"];
	        this.device = source["device"];
	    }
	}
	export class Login {
	    confirmReboot?: boolean;
	    user: string;
	    password: string;
	    newPassword: string;
	    remember: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Login(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.confirmReboot = source["confirmReboot"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.newPassword = source["newPassword"];
	        this.remember = source["remember"];
	    }
	}
	export class Preview {
	    ticket: string;
	    rows: cctvprov.Row[];
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ticket = source["ticket"];
	        this.rows = this.convertValues(source["rows"], cctvprov.Row);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Receipt {
	    at: string;
	    result: cctvprov.Result;
	
	    static createFrom(source: any = {}) {
	        return new Receipt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.result = this.convertValues(source["result"], cctvprov.Result);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Template {
	    ip: string;
	    mac: string;
	    name: string;
	    mask: string;
	    gateway: string;
	    encoder?: cctvprov.EncoderSettings;
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new Template(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.name = source["name"];
	        this.mask = source["mask"];
	        this.gateway = source["gateway"];
	        this.encoder = this.convertValues(source["encoder"], cctvprov.EncoderSettings);
	        this.at = source["at"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace capture {
	
	export class Config {
	    listen?: boolean;
	    continuous?: boolean;
	    interface: number;
	    seconds: number;
	    filter: string;
	    ip: string;
	    port: number;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.listen = source["listen"];
	        this.continuous = source["continuous"];
	        this.interface = source["interface"];
	        this.seconds = source["seconds"];
	        this.filter = source["filter"];
	        this.ip = source["ip"];
	        this.port = source["port"];
	    }
	}
	export class Packet {
	    time: string;
	    source: string;
	    destination: string;
	    protocol: string;
	    srcPort?: number;
	    dstPort?: number;
	    wire: number;
	    issue?: string;
	    explanation?: string;
	
	    static createFrom(source: any = {}) {
	        return new Packet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.source = source["source"];
	        this.destination = source["destination"];
	        this.protocol = source["protocol"];
	        this.srcPort = source["srcPort"];
	        this.dstPort = source["dstPort"];
	        this.wire = source["wire"];
	        this.issue = source["issue"];
	        this.explanation = source["explanation"];
	    }
	}
	export class Report {
	    diagnosis?: packetdiag.Report;
	    packets: Packet[];
	    issues: Record<string, number>;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.diagnosis = this.convertValues(source["diagnosis"], packetdiag.Report);
	        this.packets = this.convertValues(source["packets"], Packet);
	        this.issues = source["issues"];
	        this.reason = source["reason"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace cctv {
	
	export class Metrics {
	    packets: number;
	    missing: number;
	    gaps: number;
	    reordered: number;
	    lossPercent: number;
	    fps: number;
	    mbps: number;
	    jitterMs: number;
	    packetVariationMs: number;
	    keyframes: number;
	    keyIntervalMs?: number;
	    keyJitterMs?: number;
	    seconds: number;
	
	    static createFrom(source: any = {}) {
	        return new Metrics(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packets = source["packets"];
	        this.missing = source["missing"];
	        this.gaps = source["gaps"];
	        this.reordered = source["reordered"];
	        this.lossPercent = source["lossPercent"];
	        this.fps = source["fps"];
	        this.mbps = source["mbps"];
	        this.jitterMs = source["jitterMs"];
	        this.packetVariationMs = source["packetVariationMs"];
	        this.keyframes = source["keyframes"];
	        this.keyIntervalMs = source["keyIntervalMs"];
	        this.keyJitterMs = source["keyJitterMs"];
	        this.seconds = source["seconds"];
	    }
	}
	export class Request {
	    targets: string[];
	    seconds: number;
	    transport: string;
	    user: string;
	    password: string;
	    remember: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.seconds = source["seconds"];
	        this.transport = source["transport"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.remember = source["remember"];
	    }
	}
	export class Rule {
	    id: string;
	    title: string;
	    action: string;
	
	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.action = source["action"];
	    }
	}
	export class Track {
	    codec: string;
	    payload: number;
	    clock: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new Track(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.codec = source["codec"];
	        this.payload = source["payload"];
	        this.clock = source["clock"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class Result {
	    endpoint: string;
	    transport: string;
	    tracks: Track[];
	    metrics: Metrics;
	    issue: string;
	    tips: Rule[];
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.endpoint = source["endpoint"];
	        this.transport = source["transport"];
	        this.tracks = this.convertValues(source["tracks"], Track);
	        this.metrics = this.convertValues(source["metrics"], Metrics);
	        this.issue = source["issue"];
	        this.tips = this.convertValues(source["tips"], Rule);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace cctvprov {
	
	export class EncoderSettings {
	    codec: string;
	    width: number;
	    height: number;
	    fps: number;
	    gop: number;
	    kbps: number;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new EncoderSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.codec = source["codec"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.gop = source["gop"];
	        this.kbps = source["kbps"];
	        this.mode = source["mode"];
	    }
	}
	export class Change {
	    dahuaNIC?: number;
	    useDHCP?: boolean;
	    reboot?: boolean;
	    encoder?: EncoderSettings;
	    hostname?: string;
	    startIP: string;
	    mask: string;
	    gateway: string;
	    dns: string;
	    name: string;
	    csv: string;
	    ntp: string;
	    timeOSD?: boolean;
	    rotatePassword: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dahuaNIC = source["dahuaNIC"];
	        this.useDHCP = source["useDHCP"];
	        this.reboot = source["reboot"];
	        this.encoder = this.convertValues(source["encoder"], EncoderSettings);
	        this.hostname = source["hostname"];
	        this.startIP = source["startIP"];
	        this.mask = source["mask"];
	        this.gateway = source["gateway"];
	        this.dns = source["dns"];
	        this.name = source["name"];
	        this.csv = source["csv"];
	        this.ntp = source["ntp"];
	        this.timeOSD = source["timeOSD"];
	        this.rotatePassword = source["rotatePassword"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Device {
	    ip: string;
	    name: string;
	    vendor: string;
	    baseURL?: string;
	    profile?: string;
	    interface?: string;
	    subRTSP?: string;
	    mainRTSP?: string;
	    mac?: string;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.name = source["name"];
	        this.vendor = source["vendor"];
	        this.baseURL = source["baseURL"];
	        this.profile = source["profile"];
	        this.interface = source["interface"];
	        this.subRTSP = source["subRTSP"];
	        this.mainRTSP = source["mainRTSP"];
	        this.mac = source["mac"];
	    }
	}
	export class Diff {
	    field: string;
	    before: string;
	    after: string;
	    known: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Diff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.field = source["field"];
	        this.before = source["before"];
	        this.after = source["after"];
	        this.known = source["known"];
	    }
	}
	
	export class LoginReport {
	    blocked: boolean;
	    clockSeconds?: number;
	    clockWarning: boolean;
	    macs: string[];
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new LoginReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.blocked = source["blocked"];
	        this.clockSeconds = source["clockSeconds"];
	        this.clockWarning = source["clockWarning"];
	        this.macs = source["macs"];
	        this.note = source["note"];
	    }
	}
	export class RecoveryPreview {
	    format: string;
	    root: string;
	    size: number;
	    serial?: string;
	    challenge?: string;
	
	    static createFrom(source: any = {}) {
	        return new RecoveryPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format = source["format"];
	        this.root = source["root"];
	        this.size = source["size"];
	        this.serial = source["serial"];
	        this.challenge = source["challenge"];
	    }
	}
	export class Request400 {
	    serial: string;
	    challenge: string;
	
	    static createFrom(source: any = {}) {
	        return new Request400(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serial = source["serial"];
	        this.challenge = source["challenge"];
	    }
	}
	export class Result {
	    ip: string;
	    applied?: string[];
	    rebootNeeded?: boolean;
	    passwordChanged?: boolean;
	    ok: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.applied = source["applied"];
	        this.rebootNeeded = source["rebootNeeded"];
	        this.passwordChanged = source["passwordChanged"];
	        this.ok = source["ok"];
	        this.message = source["message"];
	    }
	}
	export class Row {
	    ip: string;
	    name: string;
	    changes: Diff[];
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.name = source["name"];
	        this.changes = this.convertValues(source["changes"], Diff);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SADPMaterial {
	    filename400?: string;
	    note400?: string;
	    challenge?: string;
	    requestType?: string;
	    qrText?: string;
	    xml?: string;
	    source?: string;
	    questionsKnown: boolean;
	    enabledQuestions?: number[];
	    questionError?: string;
	
	    static createFrom(source: any = {}) {
	        return new SADPMaterial(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.filename400 = source["filename400"];
	        this.note400 = source["note400"];
	        this.challenge = source["challenge"];
	        this.requestType = source["requestType"];
	        this.qrText = source["qrText"];
	        this.xml = source["xml"];
	        this.source = source["source"];
	        this.questionsKnown = source["questionsKnown"];
	        this.enabledQuestions = source["enabledQuestions"];
	        this.questionError = source["questionError"];
	    }
	}
	export class SADPObservation {
	    message: string;
	    fields: string[];
	    serial?: string;
	    firmware?: string;
	
	    static createFrom(source: any = {}) {
	        return new SADPObservation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.message = source["message"];
	        this.fields = source["fields"];
	        this.serial = source["serial"];
	        this.firmware = source["firmware"];
	    }
	}

}

export namespace diag {
	
	export class Explanation {
	    title: string;
	    cause: string;
	    advice: string;
	
	    static createFrom(source: any = {}) {
	        return new Explanation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.cause = source["cause"];
	        this.advice = source["advice"];
	    }
	}

}

export namespace discovery {
	
	export class Adapter {
	    index: number;
	    name: string;
	    prefixes: string[];
	
	    static createFrom(source: any = {}) {
	        return new Adapter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.name = source["name"];
	        this.prefixes = source["prefixes"];
	    }
	}
	export class ArrivalView {
	    available: boolean;
	    baselineAt?: string;
	    labels?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new ArrivalView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.baselineAt = source["baselineAt"];
	        this.labels = source["labels"];
	    }
	}
	export class Config {
	    neighbors?: boolean;
	    index: number;
	    rounds: number;
	    seconds: number;
	    passive: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.neighbors = source["neighbors"];
	        this.index = source["index"];
	        this.rounds = source["rounds"];
	        this.seconds = source["seconds"];
	        this.passive = source["passive"];
	    }
	}
	export class Device {
	    linkIPv6?: string;
	    kind: string;
	    conflictingSerials?: string[];
	    serial: string;
	    firmware?: string;
	    httpPort?: string;
	    sdkPort?: string;
	    defaultGateway?: string;
	    dhcp?: string;
	    bootTime?: string;
	    resetAbility?: string;
	    gateway?: boolean;
	    hits: number;
	    ip: string;
	    mac: string;
	    vendor: string;
	    model: string;
	    mask: string;
	    activation: string;
	    urls: string[];
	    protocols: string[];
	    sameSubnet: boolean;
	    interface: number;
	    port: string;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.linkIPv6 = source["linkIPv6"];
	        this.kind = source["kind"];
	        this.conflictingSerials = source["conflictingSerials"];
	        this.serial = source["serial"];
	        this.firmware = source["firmware"];
	        this.httpPort = source["httpPort"];
	        this.sdkPort = source["sdkPort"];
	        this.defaultGateway = source["defaultGateway"];
	        this.dhcp = source["dhcp"];
	        this.bootTime = source["bootTime"];
	        this.resetAbility = source["resetAbility"];
	        this.gateway = source["gateway"];
	        this.hits = source["hits"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.model = source["model"];
	        this.mask = source["mask"];
	        this.activation = source["activation"];
	        this.urls = source["urls"];
	        this.protocols = source["protocols"];
	        this.sameSubnet = source["sameSubnet"];
	        this.interface = source["interface"];
	        this.port = source["port"];
	    }
	}
	export class Identity {
	    conflict?: boolean;
	    ip: string;
	    mac?: string;
	    serial?: string;
	
	    static createFrom(source: any = {}) {
	        return new Identity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.conflict = source["conflict"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.serial = source["serial"];
	    }
	}
	export class Result {
	    batchID?: string;
	    batchScope?: string;
	    currentDevices: Device[];
	    rounds: number;
	    index: number;
	    devices: Device[];
	    warnings: string[];
	    networks: string[];
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.batchID = source["batchID"];
	        this.batchScope = source["batchScope"];
	        this.currentDevices = this.convertValues(source["currentDevices"], Device);
	        this.rounds = source["rounds"];
	        this.index = source["index"];
	        this.devices = this.convertValues(source["devices"], Device);
	        this.warnings = source["warnings"];
	        this.networks = source["networks"];
	        this.at = source["at"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace envcheck {
	
	export class Adapter {
	    dns?: string[];
	    wireless?: boolean;
	    name: string;
	    index: number;
	    addresses: string[];
	    mac: string;
	    mtu: number;
	    up: boolean;
	    gateways: string[];
	    linkSpeedMbps: number;
	    receiveSpeedMbps: number;
	
	    static createFrom(source: any = {}) {
	        return new Adapter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dns = source["dns"];
	        this.wireless = source["wireless"];
	        this.name = source["name"];
	        this.index = source["index"];
	        this.addresses = source["addresses"];
	        this.mac = source["mac"];
	        this.mtu = source["mtu"];
	        this.up = source["up"];
	        this.gateways = source["gateways"];
	        this.linkSpeedMbps = source["linkSpeedMbps"];
	        this.receiveSpeedMbps = source["receiveSpeedMbps"];
	    }
	}
	export class Capabilities {
	    icmp: boolean;
	    ping: boolean;
	    tcp: boolean;
	    http: boolean;
	    mtr: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Capabilities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.icmp = source["icmp"];
	        this.ping = source["ping"];
	        this.tcp = source["tcp"];
	        this.http = source["http"];
	        this.mtr = source["mtr"];
	    }
	}
	export class CheckResult {
	    name: string;
	    status: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new CheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.status = source["status"];
	        this.detail = source["detail"];
	    }
	}
	export class WiFi {
	    ssid: string;
	    band: string;
	    signal: number;
	
	    static createFrom(source: any = {}) {
	        return new WiFi(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ssid = source["ssid"];
	        this.band = source["band"];
	        this.signal = source["signal"];
	    }
	}
	export class Link {
	    source: string;
	    name: string;
	    index: number;
	    gateway: string;
	    dns: string[];
	    speed: number;
	    wireless: boolean;
	    wifi?: WiFi;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new Link(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.name = source["name"];
	        this.index = source["index"];
	        this.gateway = source["gateway"];
	        this.dns = source["dns"];
	        this.speed = source["speed"];
	        this.wireless = source["wireless"];
	        this.wifi = this.convertValues(source["wifi"], WiFi);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProxyState {
	    Manual: boolean;
	    PAC: boolean;
	    AutoDetect: boolean;
	    SavedDisabled: boolean;
	    address?: string;
	
	    static createFrom(source: any = {}) {
	        return new ProxyState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Manual = source["Manual"];
	        this.PAC = source["PAC"];
	        this.AutoDetect = source["AutoDetect"];
	        this.SavedDisabled = source["SavedDisabled"];
	        this.address = source["address"];
	    }
	}
	export class Report {
	    preferredLink?: Link;
	    wifi?: WiFi;
	    proxy?: ProxyState;
	    os: string;
	    arch: string;
	    admin: boolean;
	    hostname: string;
	    goVersion: string;
	    checkedAt: string;
	    interfaces: Adapter[];
	    checks: CheckResult[];
	    capabilities: Capabilities;
	    dataDir: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preferredLink = this.convertValues(source["preferredLink"], Link);
	        this.wifi = this.convertValues(source["wifi"], WiFi);
	        this.proxy = this.convertValues(source["proxy"], ProxyState);
	        this.os = source["os"];
	        this.arch = source["arch"];
	        this.admin = source["admin"];
	        this.hostname = source["hostname"];
	        this.goVersion = source["goVersion"];
	        this.checkedAt = source["checkedAt"];
	        this.interfaces = this.convertValues(source["interfaces"], Adapter);
	        this.checks = this.convertValues(source["checks"], CheckResult);
	        this.capabilities = this.convertValues(source["capabilities"], Capabilities);
	        this.dataDir = source["dataDir"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace fiber {
	
	export class Event {
	    number: number;
	    m: number;
	    kind: string;
	    code: string;
	    lossDB: number;
	    reflectionDB: number;
	    warning: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.m = source["m"];
	        this.kind = source["kind"];
	        this.code = source["code"];
	        this.lossDB = source["lossDB"];
	        this.reflectionDB = source["reflectionDB"];
	        this.warning = source["warning"];
	    }
	}
	export class Point {
	    m: number;
	    db: number;
	
	    static createFrom(source: any = {}) {
	        return new Point(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.m = source["m"];
	        this.db = source["db"];
	    }
	}
	export class PowerInput {
	    specId: string;
	    rxDBm: number;
	    txDBm?: number;
	    lengthKm?: number;
	    connectors: number;
	    splices: number;
	
	    static createFrom(source: any = {}) {
	        return new PowerInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.specId = source["specId"];
	        this.rxDBm = source["rxDBm"];
	        this.txDBm = source["txDBm"];
	        this.lengthKm = source["lengthKm"];
	        this.connectors = source["connectors"];
	        this.splices = source["splices"];
	    }
	}
	export class PowerResult {
	    grade: string;
	    conclusion: string;
	    marginDB: number;
	    lossDB?: number;
	    expectedDB?: number;
	    deviationDB?: number;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new PowerResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.grade = source["grade"];
	        this.conclusion = source["conclusion"];
	        this.marginDB = source["marginDB"];
	        this.lossDB = source["lossDB"];
	        this.expectedDB = source["expectedDB"];
	        this.deviationDB = source["deviationDB"];
	        this.note = source["note"];
	    }
	}
	export class Spec {
	    id: string;
	    name: string;
	    sensitivityDBm: number;
	    overloadDBm: number;
	    wavelengthNM: number;
	    attenuationDBKm: number;
	
	    static createFrom(source: any = {}) {
	        return new Spec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.sensitivityDBm = source["sensitivityDBm"];
	        this.overloadDBm = source["overloadDBm"];
	        this.wavelengthNM = source["wavelengthNM"];
	        this.attenuationDBKm = source["attenuationDBKm"];
	    }
	}
	export class Trace {
	    version: string;
	    wavelengthNM: number;
	    pulseNS: number;
	    index: number;
	    lengthM: number;
	    lengthKnown: boolean;
	    totalLossDB?: number;
	    averageDBKm?: number;
	    instrument: string;
	    operator: string;
	    cable: string;
	    events: Event[];
	    points?: Point[];
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new Trace(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.wavelengthNM = source["wavelengthNM"];
	        this.pulseNS = source["pulseNS"];
	        this.index = source["index"];
	        this.lengthM = source["lengthM"];
	        this.lengthKnown = source["lengthKnown"];
	        this.totalLossDB = source["totalLossDB"];
	        this.averageDBKm = source["averageDBKm"];
	        this.instrument = source["instrument"];
	        this.operator = source["operator"];
	        this.cable = source["cable"];
	        this.events = this.convertValues(source["events"], Event);
	        this.points = this.convertValues(source["points"], Point);
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace fieldserv {
	
	export class Config {
	    singleClient?: boolean;
	    code?: string;
	    interface?: number;
	    compareDNS?: boolean;
	    kind: string;
	    listen: string;
	    root: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.singleClient = source["singleClient"];
	        this.code = source["code"];
	        this.interface = source["interface"];
	        this.compareDNS = source["compareDNS"];
	        this.kind = source["kind"];
	        this.listen = source["listen"];
	        this.root = source["root"];
	    }
	}
	export class Entry {
	    sequence: number;
	    time: string;
	    level: string;
	    peer: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sequence = source["sequence"];
	        this.time = source["time"];
	        this.level = source["level"];
	        this.peer = source["peer"];
	        this.text = source["text"];
	    }
	}
	export class State {
	    kind: string;
	    address: string;
	    url: string;
	    downloads: number;
	    logs: Entry[];
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.address = source["address"];
	        this.url = source["url"];
	        this.downloads = source["downloads"];
	        this.logs = this.convertValues(source["logs"], Entry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace fieldtarget {
	
	export class Selection {
	    interface: string;
	    source: string;
	    cidr: string;
	
	    static createFrom(source: any = {}) {
	        return new Selection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.interface = source["interface"];
	        this.source = source["source"];
	        this.cidr = source["cidr"];
	    }
	}

}

export namespace firewall {
	
	export class Network {
	    name: string;
	    profile: string;
	
	    static createFrom(source: any = {}) {
	        return new Network(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.profile = source["profile"];
	    }
	}
	export class Profile {
	    name: string;
	    enabled: boolean;
	    defaultInbound: string;
	    blockAll: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.enabled = source["enabled"];
	        this.defaultInbound = source["defaultInbound"];
	        this.blockAll = source["blockAll"];
	    }
	}
	export class Rule {
	    name: string;
	    profile: string;
	    action: string;
	    conditional: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.profile = source["profile"];
	        this.action = source["action"];
	        this.conditional = source["conditional"];
	    }
	}
	export class Report {
	    networks: Network[];
	    profiles: Profile[];
	    rules: Rule[];
	    protocol: string;
	    port: number;
	    conclusion: string;
	    guidance: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.networks = this.convertValues(source["networks"], Network);
	        this.profiles = this.convertValues(source["profiles"], Profile);
	        this.rules = this.convertValues(source["rules"], Rule);
	        this.protocol = source["protocol"];
	        this.port = source["port"];
	        this.conclusion = source["conclusion"];
	        this.guidance = source["guidance"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace ghostloss {
	
	export class Config {
	    targets: string[];
	    intervalMs: number;
	    durationSec: number;
	    thresholdMs: number;
	    route: string[];
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.intervalMs = source["intervalMs"];
	        this.durationSec = source["durationSec"];
	        this.thresholdMs = source["thresholdMs"];
	        this.route = source["route"];
	    }
	}
	export class Point {
	    ok: boolean;
	    rtt: number;
	    unknown?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Point(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.rtt = source["rtt"];
	        this.unknown = source["unknown"];
	    }
	}
	export class Frame {
	    at: number;
	    elapsedMs: number;
	    points: Point[];
	    event: string;
	
	    static createFrom(source: any = {}) {
	        return new Frame(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.elapsedMs = source["elapsedMs"];
	        this.points = this.convertValues(source["points"], Point);
	        this.event = source["event"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace handover {
	
	export class Asset {
	    serial?: string;
	    model?: string;
	    spot?: string;
	    id: string;
	    name: string;
	    ip: string;
	    mac: string;
	    port: string;
	    area: string;
	    state: string;
	    seenAt: string;
	    exitReading: string;
	
	    static createFrom(source: any = {}) {
	        return new Asset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serial = source["serial"];
	        this.model = source["model"];
	        this.spot = source["spot"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.port = source["port"];
	        this.area = source["area"];
	        this.state = source["state"];
	        this.seenAt = source["seenAt"];
	        this.exitReading = source["exitReading"];
	    }
	}
	export class Comparison {
	    ip: string;
	    before: string;
	    after: string;
	    result: string;
	
	    static createFrom(source: any = {}) {
	        return new Comparison(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.before = source["before"];
	        this.after = source["after"];
	        this.result = source["result"];
	    }
	}
	export class Estimate {
	    videoMbps: number;
	    gbMargin: number;
	    tenGbMargin: number;
	    storageTB: number;
	    disks4: number;
	    disks8: number;
	    disks16: number;
	    poeW: number;
	    poePercent: number;
	    poeWarning: boolean;
	    gigOver: boolean;
	    tenGigOver: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Estimate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.videoMbps = source["videoMbps"];
	        this.gbMargin = source["gbMargin"];
	        this.tenGbMargin = source["tenGbMargin"];
	        this.storageTB = source["storageTB"];
	        this.disks4 = source["disks4"];
	        this.disks8 = source["disks8"];
	        this.disks16 = source["disks16"];
	        this.poeW = source["poeW"];
	        this.poePercent = source["poePercent"];
	        this.poeWarning = source["poeWarning"];
	        this.gigOver = source["gigOver"];
	        this.tenGigOver = source["tenGigOver"];
	    }
	}
	export class EvidenceCard {
	    target: string;
	    rtsp: string;
	    ping: string;
	    port: string;
	    conclusion: string;
	
	    static createFrom(source: any = {}) {
	        return new EvidenceCard(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.rtsp = source["rtsp"];
	        this.ping = source["ping"];
	        this.port = source["port"];
	        this.conclusion = source["conclusion"];
	    }
	}
	export class Finding {
	    ip: string;
	    issue: string;
	    action: string;

	    static createFrom(source: any = {}) {
	        return new Finding(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.issue = source["issue"];
	        this.action = source["action"];
	    }
	}
	export class Input {
	    cameras: number;
	    resolution: string;
	    codec: string;
	    mbps: number;
	    days: number;
	    raid: string;
	    domes: number;
	    bullets: number;
	    aps: number;
	    budgetW: number;
	
	    static createFrom(source: any = {}) {
	        return new Input(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cameras = source["cameras"];
	        this.resolution = source["resolution"];
	        this.codec = source["codec"];
	        this.mbps = source["mbps"];
	        this.days = source["days"];
	        this.raid = source["raid"];
	        this.domes = source["domes"];
	        this.bullets = source["bullets"];
	        this.aps = source["aps"];
	        this.budgetW = source["budgetW"];
	    }
	}
	export class Review {
	    findings: Finding[];
	    hasContent: boolean;
	    switchRecords: number;
	    videoRecords: number;
	    hasMap: boolean;
	    hasMosaic: boolean;
	    addressNotes: number;
	    hasComparison: boolean;

	    static createFrom(source: any = {}) {
	        return new Review(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.findings = this.convertValues(source["findings"], Finding);
	        this.hasContent = source["hasContent"];
	        this.switchRecords = source["switchRecords"];
	        this.videoRecords = source["videoRecords"];
	        this.hasMap = source["hasMap"];
	        this.hasMosaic = source["hasMosaic"];
	        this.addressNotes = source["addressNotes"];
	        this.hasComparison = source["hasComparison"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Report {
	    cidr: string;
	    review: Review;
	    board: rectify.Board;
	    project: string;
	    at: string;
	    assets: Asset[];
	    comparison: Comparison[];
	    stageNote: string;
	    entryAt: string;
	    exitAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cidr = source["cidr"];
	        this.review = this.convertValues(source["review"], Review);
	        this.board = this.convertValues(source["board"], rectify.Board);
	        this.project = source["project"];
	        this.at = source["at"];
	        this.assets = this.convertValues(source["assets"], Asset);
	        this.comparison = this.convertValues(source["comparison"], Comparison);
	        this.stageNote = source["stageNote"];
	        this.entryAt = source["entryAt"];
	        this.exitAt = source["exitAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace health {
	
	export class HealthStep {
	    title: string;
	    status: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new HealthStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.status = source["status"];
	        this.detail = source["detail"];
	    }
	}
	export class HealthProgress {
	    running: boolean;
	    steps: HealthStep[];
	    conclusion: string;
	    wifiAdvice?: string;
	    linkIndex?: number;
	    ssid?: string;
	
	    static createFrom(source: any = {}) {
	        return new HealthProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.steps = this.convertValues(source["steps"], HealthStep);
	        this.conclusion = source["conclusion"];
	        this.wifiAdvice = source["wifiAdvice"];
	        this.linkIndex = source["linkIndex"];
	        this.ssid = source["ssid"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace inventory {
	
	export class Asset {
	    serial?: string;
	    model?: string;
	    spot?: string;
	    networkKey?: string;
	    key: string;
	    name: string;
	    area: string;
	    tags: string;
	    trusted: boolean;
	    last: scanner.Host;
	    baseline?: scanner.Host;
	    seen: string;
	
	    static createFrom(source: any = {}) {
	        return new Asset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serial = source["serial"];
	        this.model = source["model"];
	        this.spot = source["spot"];
	        this.networkKey = source["networkKey"];
	        this.key = source["key"];
	        this.name = source["name"];
	        this.area = source["area"];
	        this.tags = source["tags"];
	        this.trusted = source["trusted"];
	        this.last = this.convertValues(source["last"], scanner.Host);
	        this.baseline = this.convertValues(source["baseline"], scanner.Host);
	        this.seen = source["seen"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Cell {
	    state: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new Cell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.detail = source["detail"];
	    }
	}
	export class Change {
	    kind: string;
	    ip: string;
	    detail: string;
	    alert: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.ip = source["ip"];
	        this.detail = source["detail"];
	        this.alert = source["alert"];
	    }
	}
	export class Column {
	    id: string;
	    time: string;
	    source: string;
	    scope: string;
	
	    static createFrom(source: any = {}) {
	        return new Column(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.source = source["source"];
	        this.scope = source["scope"];
	    }
	}
	export class Diff {
	    before: string;
	    after: string;
	    at: string;
	    changes: Change[];
	
	    static createFrom(source: any = {}) {
	        return new Diff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.before = source["before"];
	        this.after = source["after"];
	        this.at = source["at"];
	        this.changes = this.convertValues(source["changes"], Change);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Edit {
	    key: string;
	    name: string;
	    area: string;
	    tags: string;
	    trusted: boolean;
	    rebaseline: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Edit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.area = source["area"];
	        this.tags = source["tags"];
	        this.trusted = source["trusted"];
	        this.rebaseline = source["rebaseline"];
	    }
	}
	export class Row {
	    kind: string;
	    vendor: string;
	    serial: string;
	    key: string;
	    ip: string;
	    mac: string;
	    model: string;
	    alias: string;
	    cells: Cell[];
	    tags: string[];
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.vendor = source["vendor"];
	        this.serial = source["serial"];
	        this.key = source["key"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.model = source["model"];
	        this.alias = source["alias"];
	        this.cells = this.convertValues(source["cells"], Cell);
	        this.tags = source["tags"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Matrix {
	    columns: Column[];
	    rows: Row[];
	    counts: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new Matrix(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.columns = this.convertValues(source["columns"], Column);
	        this.rows = this.convertValues(source["rows"], Row);
	        this.counts = source["counts"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Plan {
	    name: string;
	    minutes: number;
	    targets: string;
	    preset: string;
	    ports: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.minutes = source["minutes"];
	        this.targets = source["targets"];
	        this.preset = source["preset"];
	        this.ports = source["ports"];
	        this.enabled = source["enabled"];
	    }
	}
	
	export class TimelineEntry {
	    id: string;
	    time: string;
	    scope: string;
	    before: string;
	    note: string;
	    changes: Change[];
	
	    static createFrom(source: any = {}) {
	        return new TimelineEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.scope = source["scope"];
	        this.before = source["before"];
	        this.note = source["note"];
	        this.changes = this.convertValues(source["changes"], Change);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace ipam {
	
	export class Cell {
	    ledger?: storage.PointEntry[];
	    ip: string;
	    note: string;
	    reserved: boolean;
	    status: string;
	    mac: string;
	    name: string;
	    seen: string;
	    evidence: string;
	
	    static createFrom(source: any = {}) {
	        return new Cell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ledger = this.convertValues(source["ledger"], storage.PointEntry);
	        this.ip = source["ip"];
	        this.note = source["note"];
	        this.reserved = source["reserved"];
	        this.status = source["status"];
	        this.mac = source["mac"];
	        this.name = source["name"];
	        this.seen = source["seen"];
	        this.evidence = source["evidence"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Matrix {
	    cidr: string;
	    cells: Cell[];
	    used: number;
	    free: number;
	    percent: number;
	    warning: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Matrix(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cidr = source["cidr"];
	        this.cells = this.convertValues(source["cells"], Cell);
	        this.used = source["used"];
	        this.free = source["free"];
	        this.percent = source["percent"];
	        this.warning = source["warning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Note {
	    ip: string;
	    note: string;
	    reserved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Note(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.note = source["note"];
	        this.reserved = source["reserved"];
	    }
	}

}

export namespace l2radar {
	
	export class Bridge {
	    mac: string;
	    vendor: string;
	    root: string;
	    previous: string;
	    event: string;
	    vlan: number;
	
	    static createFrom(source: any = {}) {
	        return new Bridge(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.root = source["root"];
	        this.previous = source["previous"];
	        this.event = source["event"];
	        this.vlan = source["vlan"];
	    }
	}
	export class Offer {
	    server: string;
	    mac: string;
	    vendor: string;
	    address: string;
	    subnet: string;
	    gateway: string;
	    relay: string;
	
	    static createFrom(source: any = {}) {
	        return new Offer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server = source["server"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.address = source["address"];
	        this.subnet = source["subnet"];
	        this.gateway = source["gateway"];
	        this.relay = source["relay"];
	    }
	}
	export class Source {
	    mac: string;
	    vendor: string;
	    frames: number;
	
	    static createFrom(source: any = {}) {
	        return new Source(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.frames = source["frames"];
	    }
	}
	export class Report {
	    state: string;
	    detail: string;
	    seconds: number;
	    frames: number;
	    broadcastPps: number;
	    multicastPps: number;
	    arpPps: number;
	    duplicatePps: number;
	    videoMbps: number;
	    multicastVideoMbps: number;
	    top: Source[];
	    bridges: Bridge[];
	    offers: Offer[];
	    alerts: string[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.detail = source["detail"];
	        this.seconds = source["seconds"];
	        this.frames = source["frames"];
	        this.broadcastPps = source["broadcastPps"];
	        this.multicastPps = source["multicastPps"];
	        this.arpPps = source["arpPps"];
	        this.duplicatePps = source["duplicatePps"];
	        this.videoMbps = source["videoMbps"];
	        this.multicastVideoMbps = source["multicastVideoMbps"];
	        this.top = this.convertValues(source["top"], Source);
	        this.bridges = this.convertValues(source["bridges"], Bridge);
	        this.offers = this.convertValues(source["offers"], Offer);
	        this.alerts = source["alerts"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace l3inventory {
	
	export class Config {
	    gatewayFirst: boolean;
	    scope: string;
	    switch: string;
	    community: string;
	    ports: boolean;
	    confirmed: boolean;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gatewayFirst = source["gatewayFirst"];
	        this.scope = source["scope"];
	        this.switch = source["switch"];
	        this.community = source["community"];
	        this.ports = source["ports"];
	        this.confirmed = source["confirmed"];
	        this.source = source["source"];
	    }
	}
	export class SMBIdentity {
	    computer?: string;
	    domain?: string;
	    dnsHost?: string;
	    version?: string;
	
	    static createFrom(source: any = {}) {
	        return new SMBIdentity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.computer = source["computer"];
	        this.domain = source["domain"];
	        this.dnsHost = source["dnsHost"];
	        this.version = source["version"];
	    }
	}
	export class TLSIdentity {
	    cn?: string;
	    organization?: string[];
	    dnsNames?: string[];
	    notBefore: string;
	    notAfter: string;
	    validity: string;
	
	    static createFrom(source: any = {}) {
	        return new TLSIdentity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cn = source["cn"];
	        this.organization = source["organization"];
	        this.dnsNames = source["dnsNames"];
	        this.notBefore = source["notBefore"];
	        this.notAfter = source["notAfter"];
	        this.validity = source["validity"];
	    }
	}
	export class Device {
	    model: string;
	    serial: string;
	    linkIPv6?: string;
	    tls?: TLSIdentity;
	    smb?: SMBIdentity;
	    badges?: string[];
	    vlan?: string;
	    activation?: string;
	    services?: string[];
	    ip: string;
	    mac: string;
	    vendor: string;
	    name: string;
	    kind: string;
	    segment: string;
	    interface: string;
	    port: string;
	    rtt: number;
	    open: number[];
	    evidence: string[];
	    urls: string[];
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.serial = source["serial"];
	        this.linkIPv6 = source["linkIPv6"];
	        this.tls = this.convertValues(source["tls"], TLSIdentity);
	        this.smb = this.convertValues(source["smb"], SMBIdentity);
	        this.badges = source["badges"];
	        this.vlan = source["vlan"];
	        this.activation = source["activation"];
	        this.services = source["services"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.segment = source["segment"];
	        this.interface = source["interface"];
	        this.port = source["port"];
	        this.rtt = source["rtt"];
	        this.open = source["open"];
	        this.evidence = source["evidence"];
	        this.urls = source["urls"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Status {
	    skipped: string[];
	    running: boolean;
	    started: string;
	    done: number;
	    total: number;
	    devices: Device[];
	    routes: string[];
	    error: string;
	    report: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skipped = source["skipped"];
	        this.running = source["running"];
	        this.started = source["started"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.devices = this.convertValues(source["devices"], Device);
	        this.routes = source["routes"];
	        this.error = source["error"];
	        this.report = source["report"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace lanbench {
	
	export class UDPReading {
	    average: number;
	    peak: number;
	    minimum: number;
	    bytes: number;
	    seconds: number;
	    sent: number;
	    received: number;
	    loss: number;
	    jitter: number;
	    reordered: number;
	
	    static createFrom(source: any = {}) {
	        return new UDPReading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.average = source["average"];
	        this.peak = source["peak"];
	        this.minimum = source["minimum"];
	        this.bytes = source["bytes"];
	        this.seconds = source["seconds"];
	        this.sent = source["sent"];
	        this.received = source["received"];
	        this.loss = source["loss"];
	        this.jitter = source["jitter"];
	        this.reordered = source["reordered"];
	    }
	}
	export class Reading {
	    average: number;
	    peak: number;
	    minimum: number;
	    bytes: number;
	    seconds: number;
	
	    static createFrom(source: any = {}) {
	        return new Reading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.average = source["average"];
	        this.peak = source["peak"];
	        this.minimum = source["minimum"];
	        this.bytes = source["bytes"];
	        this.seconds = source["seconds"];
	    }
	}
	export class EchoTiming {
	    idle: Timing;
	    load: Timing;
	    congested: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EchoTiming(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.idle = this.convertValues(source["idle"], Timing);
	        this.load = this.convertValues(source["load"], Timing);
	        this.congested = source["congested"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Result {
	    timing?: EchoTiming;
	    download?: Reading;
	    upload?: Reading;
	    udp?: UDPReading;
	    weakMbps: number;
	    cameras4: number;
	    cameras8: number;
	    protection?: string;
	    limitMbps?: number;
	    fastEthernet: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timing = this.convertValues(source["timing"], EchoTiming);
	        this.download = this.convertValues(source["download"], Reading);
	        this.upload = this.convertValues(source["upload"], Reading);
	        this.udp = this.convertValues(source["udp"], UDPReading);
	        this.weakMbps = source["weakMbps"];
	        this.cameras4 = source["cameras4"];
	        this.cameras8 = source["cameras8"];
	        this.protection = source["protection"];
	        this.limitMbps = source["limitMbps"];
	        this.fastEthernet = source["fastEthernet"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Timing {
	    p95: number;
	    replies: number;
	    attempts: number;
	    average: number;
	    peak: number;
	    jitter: number;
	    loss: number;
	
	    static createFrom(source: any = {}) {
	        return new Timing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.p95 = source["p95"];
	        this.replies = source["replies"];
	        this.attempts = source["attempts"];
	        this.average = source["average"];
	        this.peak = source["peak"];
	        this.jitter = source["jitter"];
	        this.loss = source["loss"];
	    }
	}
	export class Progress {
	    ping?: Timing;
	    phase: string;
	    mbps: number;
	    elapsed: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new Progress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ping = this.convertValues(source["ping"], Timing);
	        this.phase = source["phase"];
	        this.mbps = source["mbps"];
	        this.elapsed = source["elapsed"];
	        this.total = source["total"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ClientStatus {
	    source?: string;
	    running: boolean;
	    target: string;
	    startedAt: number;
	    progress: Progress;
	    result?: Result;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ClientStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.running = source["running"];
	        this.target = source["target"];
	        this.startedAt = source["startedAt"];
	        this.progress = this.convertValues(source["progress"], Progress);
	        this.result = this.convertValues(source["result"], Result);
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Config {
	    target: string;
	    source: string;
	    pin: string;
	    mode: string;
	    direction: string;
	    seconds: number;
	    flows: number;
	    mbps: number;
	    limitMbps: number;
	    guards: string[];
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.source = source["source"];
	        this.pin = source["pin"];
	        this.mode = source["mode"];
	        this.direction = source["direction"];
	        this.seconds = source["seconds"];
	        this.flows = source["flows"];
	        this.mbps = source["mbps"];
	        this.limitMbps = source["limitMbps"];
	        this.guards = source["guards"];
	    }
	}
	
	export class ListenerStatus {
	    address: string;
	    port: number;
	    pin: string;
	    startedAt: number;
	    busy: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ListenerStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.port = source["port"];
	        this.pin = source["pin"];
	        this.startedAt = source["startedAt"];
	        this.busy = source["busy"];
	    }
	}
	
	
	
	export class Status {
	    addresses: string[];
	    listener?: ListenerStatus;
	    client: ClientStatus;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.addresses = source["addresses"];
	        this.listener = this.convertValues(source["listener"], ListenerStatus);
	        this.client = this.convertValues(source["client"], ClientStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace lanlink {
	
	export class RecoveryItem {
	    vendor: string;
	    vendorLabel?: string;
	    source: string;
	    ip?: string;
	    serial?: string;
	    sha256: string;
	    etag: string;
	    kind: string;
	    name: string;
	    mediaType: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new RecoveryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vendor = source["vendor"];
	        this.vendorLabel = source["vendorLabel"];
	        this.source = source["source"];
	        this.ip = source["ip"];
	        this.serial = source["serial"];
	        this.sha256 = source["sha256"];
	        this.etag = source["etag"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.mediaType = source["mediaType"];
	        this.size = source["size"];
	    }
	}
	export class Status {
	    recovery?: RecoveryItem[];
	    origin: string;
	    pin: string;
	    until: string;
	    peer: string;
	    published: string[];
	    probe: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recovery = this.convertValues(source["recovery"], RecoveryItem);
	        this.origin = source["origin"];
	        this.pin = source["pin"];
	        this.until = source["until"];
	        this.peer = source["peer"];
	        this.published = source["published"];
	        this.probe = source["probe"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace mactrace {
	
	export class Hop {
	    switch: string;
	    name: string;
	    port: string;
	    role: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new Hop(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.switch = source["switch"];
	        this.name = source["name"];
	        this.port = source["port"];
	        this.role = source["role"];
	        this.count = source["count"];
	    }
	}
	export class Report {
	    target: string;
	    mac: string;
	    conclusion: string;
	    hops: Hop[];
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.mac = source["mac"];
	        this.conclusion = source["conclusion"];
	        this.hops = this.convertValues(source["hops"], Hop);
	        this.notes = source["notes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class Acceptance {
	    title: string;
	    at: string;
	    scope: string;
	    conclusion: string;
	    evidence: string;
	    next: string;
	    project: string;
	    tester: string;
	    note: string;
	    columns: string[];
	    rows: string[][];
	
	    static createFrom(source: any = {}) {
	        return new Acceptance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.at = source["at"];
	        this.scope = source["scope"];
	        this.conclusion = source["conclusion"];
	        this.evidence = source["evidence"];
	        this.next = source["next"];
	        this.project = source["project"];
	        this.tester = source["tester"];
	        this.note = source["note"];
	        this.columns = source["columns"];
	        this.rows = source["rows"];
	    }
	}
	export class BenchBaseline {
	    scene: string;
	    limit: number;
	    source: string;
	    saved: string;
	
	    static createFrom(source: any = {}) {
	        return new BenchBaseline(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scene = source["scene"];
	        this.limit = source["limit"];
	        this.source = source["source"];
	        this.saved = source["saved"];
	    }
	}
	export class BenchReading {
	    token?: string;
	    sink: sessionbench.SinkStatus;
	    probe: sessionbench.ProbeStatus;
	
	    static createFrom(source: any = {}) {
	        return new BenchReading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.sink = this.convertValues(source["sink"], sessionbench.SinkStatus);
	        this.probe = this.convertValues(source["probe"], sessionbench.ProbeStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BranchImportReport {
	    names: string[];
	    issues: string[];
	
	    static createFrom(source: any = {}) {
	        return new BranchImportReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.names = source["names"];
	        this.issues = source["issues"];
	    }
	}
	export class CableEvidence {
	    at: string;
	    source: string;
	    device: string;
	    port: string;
	    optics?: snmpaudit.Sensor[];
	    pairs?: switchcli.Pair[];
	
	    static createFrom(source: any = {}) {
	        return new CableEvidence(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.source = source["source"];
	        this.device = source["device"];
	        this.port = source["port"];
	        this.optics = this.convertValues(source["optics"], snmpaudit.Sensor);
	        this.pairs = this.convertValues(source["pairs"], switchcli.Pair);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CableSample {
	    online: boolean;
	    ms: number;
	    observed: string;
	
	    static createFrom(source: any = {}) {
	        return new CableSample(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.online = source["online"];
	        this.ms = source["ms"];
	        this.observed = source["observed"];
	    }
	}
	export class CameraFrame {
	    ip: string;
	    name: string;
	    jpeg: string;
	    captured: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new CameraFrame(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.name = source["name"];
	        this.jpeg = source["jpeg"];
	        this.captured = source["captured"];
	        this.message = source["message"];
	    }
	}
	export class CameraLink {
	    index: number;
	    id: string;
	    target: string;
	    prefix: number;
	    confirmed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CameraLink(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.id = source["id"];
	        this.target = source["target"];
	        this.prefix = source["prefix"];
	        this.confirmed = source["confirmed"];
	    }
	}
	export class CameraRecoveryFile {
	    ip: string;
	    serial: string;
	    payload: string;
	    source?: string;
	
	    static createFrom(source: any = {}) {
	        return new CameraRecoveryFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.serial = source["serial"];
	        this.payload = source["payload"];
	        this.source = source["source"];
	    }
	}
	export class CameraSite {
	    index: number;
	    mask: string;
	    crossSubnet: boolean;
	    inactive: boolean;
	    macs: string[];
	
	    static createFrom(source: any = {}) {
	        return new CameraSite(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.mask = source["mask"];
	        this.crossSubnet = source["crossSubnet"];
	        this.inactive = source["inactive"];
	        this.macs = source["macs"];
	    }
	}
	export class ConfigBackup {
	    id: string;
	    device: string;
	    vendor: string;
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigBackup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.device = source["device"];
	        this.vendor = source["vendor"];
	        this.at = source["at"];
	    }
	}
	export class FieldOptions {
	    nmap: boolean;
	    npcap: boolean;
	    adapters: discovery.Adapter[];
	
	    static createFrom(source: any = {}) {
	        return new FieldOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nmap = source["nmap"];
	        this.npcap = source["npcap"];
	        this.adapters = this.convertValues(source["adapters"], discovery.Adapter);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GhostView {
	    id: number;
	    running: boolean;
	    total: number;
	    from: number;
	    config: ghostloss.Config;
	    frames: ghostloss.Frame[];
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new GhostView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.running = source["running"];
	        this.total = source["total"];
	        this.from = source["from"];
	        this.config = this.convertValues(source["config"], ghostloss.Config);
	        this.frames = this.convertValues(source["frames"], ghostloss.Frame);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HealView {
	    at: string;
	    source: string;
	    action: string;
	    report?: autoheal.Report;
	    result?: autoheal.Outcome;
	
	    static createFrom(source: any = {}) {
	        return new HealView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.source = source["source"];
	        this.action = source["action"];
	        this.report = this.convertValues(source["report"], autoheal.Report);
	        this.result = this.convertValues(source["result"], autoheal.Outcome);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LinkDocument {
	    kind: string;
	    size: number;
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new LinkDocument(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.size = source["size"];
	        this.at = source["at"];
	    }
	}
	export class LinkRecoverySelection {
	    vendor: string;
	    vendorLabel?: string;
	    source: string;
	    kind: string;
	    ip: string;
	    serial: string;
	    payload: string;
	
	    static createFrom(source: any = {}) {
	        return new LinkRecoverySelection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vendor = source["vendor"];
	        this.vendorLabel = source["vendorLabel"];
	        this.source = source["source"];
	        this.kind = source["kind"];
	        this.ip = source["ip"];
	        this.serial = source["serial"];
	        this.payload = source["payload"];
	    }
	}
	export class LinkView {
	    session?: lanlink.Status;
	    received: LinkDocument[];
	
	    static createFrom(source: any = {}) {
	        return new LinkView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.session = this.convertValues(source["session"], lanlink.Status);
	        this.received = this.convertValues(source["received"], LinkDocument);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LiveStatus {
	    progress: scanner.Progress;
	    running: boolean;
	    id: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new LiveStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.progress = this.convertValues(source["progress"], scanner.Progress);
	        this.running = source["running"];
	        this.id = source["id"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PowerTaskState {
	    active: boolean;
	    ip: string;
	    started: number;
	    response: string;
	    management: string;
	    media: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new PowerTaskState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.ip = source["ip"];
	        this.started = source["started"];
	        this.response = source["response"];
	        this.management = source["management"];
	        this.media = source["media"];
	        this.status = source["status"];
	    }
	}
	export class RecoveryCandidate {
	    details: discovery.Device;
	    model: string;
	    protocol: string;
	    ip: string;
	    mac: string;
	    serial: string;
	    firmware: string;
	    index: number;
	
	    static createFrom(source: any = {}) {
	        return new RecoveryCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.details = this.convertValues(source["details"], discovery.Device);
	        this.model = source["model"];
	        this.protocol = source["protocol"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.serial = source["serial"];
	        this.firmware = source["firmware"];
	        this.index = source["index"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RoamView {
	    running: boolean;
	    events: wifi.RoamEvent[];
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new RoamView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.events = this.convertValues(source["events"], wifi.RoamEvent);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ServerStatus {
	    active: boolean;
	    report?: perf.Report;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ServerStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.report = this.convertValues(source["report"], perf.Report);
	        this.message = source["message"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SwitchLogin {
	    ready: boolean;
	    fingerprint?: string;
	
	    static createFrom(source: any = {}) {
	        return new SwitchLogin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ready = source["ready"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class VendorRecoveryMaterial {
	    name: string;
	    mime: string;
	    digest: string;
	    payload: string;
	
	    static createFrom(source: any = {}) {
	        return new VendorRecoveryMaterial(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.mime = source["mime"];
	        this.digest = source["digest"];
	        this.payload = source["payload"];
	    }
	}

}

export namespace monitor {
	
	export class Bookmark {
	    time: number;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Bookmark(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.note = source["note"];
	    }
	}
	export class Metrics {
	    sent: number;
	    received: number;
	    loss: number;
	    jitter: number;
	    p95: number;
	    median: number;
	    min: number;
	    max: number;
	    mos: number;
	    grade: string;
	
	    static createFrom(source: any = {}) {
	        return new Metrics(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sent = source["sent"];
	        this.received = source["received"];
	        this.loss = source["loss"];
	        this.jitter = source["jitter"];
	        this.p95 = source["p95"];
	        this.median = source["median"];
	        this.min = source["min"];
	        this.max = source["max"];
	        this.mos = source["mos"];
	        this.grade = source["grade"];
	    }
	}
	export class Comparison {
	    target: number;
	    label: string;
	    before: Metrics;
	    after: Metrics;
	
	    static createFrom(source: any = {}) {
	        return new Comparison(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.label = source["label"];
	        this.before = this.convertValues(source["before"], Metrics);
	        this.after = this.convertValues(source["after"], Metrics);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Event {
	    time: number;
	    target: number;
	    kind: string;
	    message: string;
	    evidence?: string;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.target = source["target"];
	        this.kind = source["kind"];
	        this.message = source["message"];
	        this.evidence = source["evidence"];
	    }
	}
	export class Reading {
	    target: number;
	    label: string;
	    metrics: Metrics;
	
	    static createFrom(source: any = {}) {
	        return new Reading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.label = source["label"];
	        this.metrics = this.convertValues(source["metrics"], Metrics);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Frame {
	    time: number;
	    readings: Reading[];
	    findings: string[];
	
	    static createFrom(source: any = {}) {
	        return new Frame(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.readings = this.convertValues(source["readings"], Reading);
	        this.findings = source["findings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Target {
	    ip: string;
	    name: string;
	    group: string;
	    protocol: string;
	    port: number;
	    role: string;
	
	    static createFrom(source: any = {}) {
	        return new Target(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.name = source["name"];
	        this.group = source["group"];
	        this.protocol = source["protocol"];
	        this.port = source["port"];
	        this.role = source["role"];
	    }
	}
	export class TargetTotals {
	    sent: number;
	    lost: number;
	    currentMs: number;
	    averageMs: number;
	    lossPercent: number;
	    lastDown: number;
	    recentLoss: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TargetTotals(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sent = source["sent"];
	        this.lost = source["lost"];
	        this.currentMs = source["currentMs"];
	        this.averageMs = source["averageMs"];
	        this.lossPercent = source["lossPercent"];
	        this.lastDown = source["lastDown"];
	        this.recentLoss = source["recentLoss"];
	    }
	}
	export class Workspace {
	    name: string;
	    targets: Target[];
	    payload: number;
	    burst: number;
	    camera: boolean;
	    privacy: boolean;
	    evidence: boolean;
	    toast: boolean;
	    sound: boolean;
	    spikeMs: number;
	    lossRounds: number;
	
	    static createFrom(source: any = {}) {
	        return new Workspace(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.targets = this.convertValues(source["targets"], Target);
	        this.payload = source["payload"];
	        this.burst = source["burst"];
	        this.camera = source["camera"];
	        this.privacy = source["privacy"];
	        this.evidence = source["evidence"];
	        this.toast = source["toast"];
	        this.sound = source["sound"];
	        this.spikeMs = source["spikeMs"];
	        this.lossRounds = source["lossRounds"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class View {
	    startedAt?: number;
	    totals: TargetTotals[];
	    workspace: Workspace;
	    running: boolean;
	    frames: Frame[];
	    events: Event[];
	    marks: Bookmark[];
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startedAt = source["startedAt"];
	        this.totals = this.convertValues(source["totals"], TargetTotals);
	        this.workspace = this.convertValues(source["workspace"], Workspace);
	        this.running = source["running"];
	        this.frames = this.convertValues(source["frames"], Frame);
	        this.events = this.convertValues(source["events"], Event);
	        this.marks = this.convertValues(source["marks"], Bookmark);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace morse {
	
	export class Result {
	    sent: number;
	    replies: number;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sent = source["sent"];
	        this.replies = source["replies"];
	    }
	}

}

export namespace mtr {
	
	export class Config {
	    target: string;
	    count: number;
	    intervalMs: number;
	    timeoutMs: number;
	    maxHops: number;
	    size: number;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.count = source["count"];
	        this.intervalMs = source["intervalMs"];
	        this.timeoutMs = source["timeoutMs"];
	        this.maxHops = source["maxHops"];
	        this.size = source["size"];
	        this.source = source["source"];
	    }
	}
	export class Hop {
	    ttl: number;
	    address: string;
	    sent: number;
	    received: number;
	    lossPercent: number;
	    lastMs: number;
	    avgMs: number;
	    bestMs: number;
	    worstMs: number;
	    jitterMs: number;
	    p95Ms: number;
	    status: string;
	    reached: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Hop(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ttl = source["ttl"];
	        this.address = source["address"];
	        this.sent = source["sent"];
	        this.received = source["received"];
	        this.lossPercent = source["lossPercent"];
	        this.lastMs = source["lastMs"];
	        this.avgMs = source["avgMs"];
	        this.bestMs = source["bestMs"];
	        this.worstMs = source["worstMs"];
	        this.jitterMs = source["jitterMs"];
	        this.p95Ms = source["p95Ms"];
	        this.status = source["status"];
	        this.reached = source["reached"];
	    }
	}
	export class RouteChange {
	    round: number;
	    ttl: number;
	    from: string;
	    to: string;
	    time: string;
	
	    static createFrom(source: any = {}) {
	        return new RouteChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.round = source["round"];
	        this.ttl = source["ttl"];
	        this.from = source["from"];
	        this.to = source["to"];
	        this.time = source["time"];
	    }
	}

}

export namespace mystery {
	
	export class Finding {
	    area: string;
	    title: string;
	    level: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new Finding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.area = source["area"];
	        this.title = source["title"];
	        this.level = source["level"];
	        this.detail = source["detail"];
	    }
	}
	export class Session {
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	    }
	}
	export class Report {
	    findings: Finding[];
	    sessions: Session[];
	    elapsedMs: number;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.findings = this.convertValues(source["findings"], Finding);
	        this.sessions = this.convertValues(source["sessions"], Session);
	        this.elapsedMs = source["elapsedMs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Request {
	    mode: string;
	    target: string;
	    errorCode: string;
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.target = source["target"];
	        this.errorCode = source["errorCode"];
	    }
	}

}

export namespace netcard {
	
	export class Route {
	    index: number;
	    destination: string;
	    nextHop: string;
	    metric: number;
	    interfaceMetric: number;
	    protocol: string;
	
	    static createFrom(source: any = {}) {
	        return new Route(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.destination = source["destination"];
	        this.nextHop = source["nextHop"];
	        this.metric = source["metric"];
	        this.interfaceMetric = source["interfaceMetric"];
	        this.protocol = source["protocol"];
	    }
	}
	export class Metric {
	    family: string;
	    value: number;
	    automatic: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Metric(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.family = source["family"];
	        this.value = source["value"];
	        this.automatic = source["automatic"];
	    }
	}
	export class Address {
	    ip: string;
	    prefix: number;
	    skip: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Address(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.prefix = source["prefix"];
	        this.skip = source["skip"];
	    }
	}
	export class DNSSetting {
	    family: string;
	    manual: boolean;
	    servers: string[];
	
	    static createFrom(source: any = {}) {
	        return new DNSSetting(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.family = source["family"];
	        this.manual = source["manual"];
	        this.servers = source["servers"];
	    }
	}
	export class IPv4Evidence {
	    ip: string;
	    prefix: number;
	    prefixOrigin: string;
	    suffixOrigin: string;
	    addressState: string;
	    classification: string;
	
	    static createFrom(source: any = {}) {
	        return new IPv4Evidence(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.prefix = source["prefix"];
	        this.prefixOrigin = source["prefixOrigin"];
	        this.suffixOrigin = source["suffixOrigin"];
	        this.addressState = source["addressState"];
	        this.classification = source["classification"];
	    }
	}
	export class Adapter {
	    ipv4Evidence?: IPv4Evidence[];
	    badNeighbors?: string[];
	    dnsSettings?: DNSSetting[];
	    index: number;
	    id: string;
	    name: string;
	    mac: string;
	    status: string;
	    speedMbps: number;
	    duplex: string;
	    wired: boolean;
	    dhcp: boolean;
	    ipv4: boolean;
	    addresses: Address[];
	    metrics: Metric[];
	    gateways: Route[];
	    dns: string[];
	    liveAddresses: string[];
	
	    static createFrom(source: any = {}) {
	        return new Adapter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ipv4Evidence = this.convertValues(source["ipv4Evidence"], IPv4Evidence);
	        this.badNeighbors = source["badNeighbors"];
	        this.dnsSettings = this.convertValues(source["dnsSettings"], DNSSetting);
	        this.index = source["index"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.mac = source["mac"];
	        this.status = source["status"];
	        this.speedMbps = source["speedMbps"];
	        this.duplex = source["duplex"];
	        this.wired = source["wired"];
	        this.dhcp = source["dhcp"];
	        this.ipv4 = source["ipv4"];
	        this.addresses = this.convertValues(source["addresses"], Address);
	        this.metrics = this.convertValues(source["metrics"], Metric);
	        this.gateways = this.convertValues(source["gateways"], Route);
	        this.dns = source["dns"];
	        this.liveAddresses = source["liveAddresses"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Backup {
	    guardSeconds?: number;
	    metricFamily?: string;
	    id: string;
	    adapter: Adapter;
	    time: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new Backup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.guardSeconds = source["guardSeconds"];
	        this.metricFamily = source["metricFamily"];
	        this.id = source["id"];
	        this.adapter = this.convertValues(source["adapter"], Adapter);
	        this.time = source["time"];
	        this.mode = source["mode"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Profile {
	    name: string;
	    dhcp: boolean;
	    addresses: Address[];
	    gateway: string;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.dhcp = source["dhcp"];
	        this.addresses = this.convertValues(source["addresses"], Address);
	        this.gateway = source["gateway"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Change {
	    remoteGuard?: boolean;
	    index: number;
	    id: string;
	    mode: string;
	    profile: Profile;
	    metric: Metric;
	    target: string;
	    prefix: number;
	    backup: string;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.remoteGuard = source["remoteGuard"];
	        this.index = source["index"];
	        this.id = source["id"];
	        this.mode = source["mode"];
	        this.profile = this.convertValues(source["profile"], Profile);
	        this.metric = this.convertValues(source["metric"], Metric);
	        this.target = source["target"];
	        this.prefix = source["prefix"];
	        this.backup = source["backup"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EngineeringProfile {
	    key: string;
	    name: string;
	    dhcp: boolean;
	    addresses: Address[];
	
	    static createFrom(source: any = {}) {
	        return new EngineeringProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.dhcp = source["dhcp"];
	        this.addresses = this.convertValues(source["addresses"], Address);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GuardStatus {
	    backupId: string;
	    adapter: string;
	    state: string;
	    deadlineMs: number;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new GuardStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backupId = source["backupId"];
	        this.adapter = source["adapter"];
	        this.state = source["state"];
	        this.deadlineMs = source["deadlineMs"];
	        this.detail = source["detail"];
	    }
	}
	export class HostsEntry {
	    line: number;
	    ip: string;
	    names: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HostsEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.ip = source["ip"];
	        this.names = source["names"];
	        this.enabled = source["enabled"];
	    }
	}
	export class HostsView {
	    revision: string;
	    entries: HostsEntry[];
	    canRestore: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HostsView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.entries = this.convertValues(source["entries"], HostsEntry);
	        this.canRestore = source["canRestore"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Inventory {
	    admin: boolean;
	    adapters: Adapter[];
	    routes: Route[];
	
	    static createFrom(source: any = {}) {
	        return new Inventory(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.admin = source["admin"];
	        this.adapters = this.convertValues(source["adapters"], Adapter);
	        this.routes = this.convertValues(source["routes"], Route);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class RescueRequest {
	    action: string;
	    index: number;
	    id: string;
	    addresses?: Address[];
	    destination?: string;
	    nextHop?: string;
	    preset?: string;
	    revision?: string;
	    line?: number;
	    ip?: string;
	    names?: string;
	    enabled?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RescueRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.index = source["index"];
	        this.id = source["id"];
	        this.addresses = this.convertValues(source["addresses"], Address);
	        this.destination = source["destination"];
	        this.nextHop = source["nextHop"];
	        this.preset = source["preset"];
	        this.revision = source["revision"];
	        this.line = source["line"];
	        this.ip = source["ip"];
	        this.names = source["names"];
	        this.enabled = source["enabled"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RescueState {
	    category: string;
	    aliases: Address[];
	    routes: Route[];
	    firewall: string[];
	
	    static createFrom(source: any = {}) {
	        return new RescueState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.category = source["category"];
	        this.aliases = this.convertValues(source["aliases"], Address);
	        this.routes = this.convertValues(source["routes"], Route);
	        this.firewall = source["firewall"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SentinelResult {
	    time: string;
	    name: string;
	    level: string;
	    message: string;
	    smallRtt: number;
	    largeRtt: number;
	
	    static createFrom(source: any = {}) {
	        return new SentinelResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.name = source["name"];
	        this.level = source["level"];
	        this.message = source["message"];
	        this.smallRtt = source["smallRtt"];
	        this.largeRtt = source["largeRtt"];
	    }
	}
	export class SentinelView {
	    running: boolean;
	    results: SentinelResult[];
	
	    static createFrom(source: any = {}) {
	        return new SentinelView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.results = this.convertValues(source["results"], SentinelResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace nvr {
	
	export class Channel {
	    id: string;
	    name: string;
	    state: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Channel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.state = source["state"];
	        this.reason = source["reason"];
	    }
	}
	export class Disk {
	    id: string;
	    state: string;
	    capacityMB?: number;
	    coverageDays?: number;
	
	    static createFrom(source: any = {}) {
	        return new Disk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.state = source["state"];
	        this.capacityMB = source["capacityMB"];
	        this.coverageDays = source["coverageDays"];
	    }
	}
	export class Report {
	    streamSummary?: nvrmetrics.Summary;
	    channels: Channel[];
	    disks: Disk[];
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.streamSummary = this.convertValues(source["streamSummary"], nvrmetrics.Summary);
	        this.channels = this.convertValues(source["channels"], Channel);
	        this.disks = this.convertValues(source["disks"], Disk);
	        this.notes = source["notes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace nvrmetrics {
	
	export class Platform {
	    protocol: string;
	    state: string;
	    host: string;
	    port: string;
	    id: string;
	    registration: string;
	
	    static createFrom(source: any = {}) {
	        return new Platform(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.protocol = source["protocol"];
	        this.state = source["state"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.id = source["id"];
	        this.registration = source["registration"];
	    }
	}
	export class Depth {
	    platforms: Platform[];
	    recording: string;
	    disabled: string[];
	    clock: string;
	    clockTone: string;
	    mode: string;
	    ntp: string;
	
	    static createFrom(source: any = {}) {
	        return new Depth(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.platforms = this.convertValues(source["platforms"], Platform);
	        this.recording = source["recording"];
	        this.disabled = source["disabled"];
	        this.clock = source["clock"];
	        this.clockTone = source["clockTone"];
	        this.mode = source["mode"];
	        this.ntp = source["ntp"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Stream {
	    fullRate?: boolean;
	    sampleKbps?: number;
	    sampleFPS?: number;
	    id: string;
	    ip?: string;
	    codec?: string;
	    width?: number;
	    height?: number;
	    fps?: number;
	    configKbps?: number;
	    liveKbps?: number;
	
	    static createFrom(source: any = {}) {
	        return new Stream(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fullRate = source["fullRate"];
	        this.sampleKbps = source["sampleKbps"];
	        this.sampleFPS = source["sampleFPS"];
	        this.id = source["id"];
	        this.ip = source["ip"];
	        this.codec = source["codec"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.configKbps = source["configKbps"];
	        this.liveKbps = source["liveKbps"];
	    }
	}
	export class Summary {
	    depth?: Depth;
	    streams: Stream[];
	    high: Stream[];
	    liveMbps: number;
	    configMbps: number;
	    liveCount: number;
	    configCount: number;
	    savingsMbps: number;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.depth = this.convertValues(source["depth"], Depth);
	        this.streams = this.convertValues(source["streams"], Stream);
	        this.high = this.convertValues(source["high"], Stream);
	        this.liveMbps = source["liveMbps"];
	        this.configMbps = source["configMbps"];
	        this.liveCount = source["liveCount"];
	        this.configCount = source["configCount"];
	        this.savingsMbps = source["savingsMbps"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace p2pdrop {
	
	export class Item {
	    id: string;
	    direction: string;
	    peer: string;
	    name: string;
	    kind: string;
	    size: number;
	    bytes: number;
	    rate: number;
	    status: string;
	    text?: string;
	    detail?: string;
	    partialFile?: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.direction = source["direction"];
	        this.peer = source["peer"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.size = source["size"];
	        this.bytes = source["bytes"];
	        this.rate = source["rate"];
	        this.status = source["status"];
	        this.text = source["text"];
	        this.detail = source["detail"];
	        this.partialFile = source["partialFile"];
	    }
	}
	export class Notice {
	    id: string;
	    peer: string;
	    kind: string;
	    status: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Notice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.peer = source["peer"];
	        this.kind = source["kind"];
	        this.status = source["status"];
	        this.size = source["size"];
	    }
	}
	export class Peer {
	    proto: string;
	    id: string;
	    name: string;
	    os: string;
	    version: string;
	    port: number;
	    pinHint: string;
	    address?: string;
	
	    static createFrom(source: any = {}) {
	        return new Peer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.proto = source["proto"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.os = source["os"];
	        this.version = source["version"];
	        this.port = source["port"];
	        this.pinHint = source["pinHint"];
	        this.address = source["address"];
	    }
	}
	export class QueueProgress {
	    active: boolean;
	    current: number;
	    total: number;
	    name: string;
	    problems?: string[];
	
	    static createFrom(source: any = {}) {
	        return new QueueProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.current = source["current"];
	        this.total = source["total"];
	        this.name = source["name"];
	        this.problems = source["problems"];
	    }
	}
	export class RecentPeer {
	    name: string;
	    os: string;
	    address: string;
	
	    static createFrom(source: any = {}) {
	        return new RecentPeer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.os = source["os"];
	        this.address = source["address"];
	    }
	}
	export class View {
	    recent?: RecentPeer[];
	    queue: QueueProgress;
	    startedAt?: number;
	    active: boolean;
	    addresses: string[];
	    self: Peer;
	    peers: Peer[];
	    items: Item[];
	    autoUntil: number;
	    discovery?: string;
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recent = this.convertValues(source["recent"], RecentPeer);
	        this.queue = this.convertValues(source["queue"], QueueProgress);
	        this.startedAt = source["startedAt"];
	        this.active = source["active"];
	        this.addresses = source["addresses"];
	        this.self = this.convertValues(source["self"], Peer);
	        this.peers = this.convertValues(source["peers"], Peer);
	        this.items = this.convertValues(source["items"], Item);
	        this.autoUntil = source["autoUntil"];
	        this.discovery = source["discovery"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace packetdiag {
	
	export class Device {
	    ip: string;
	    mac: string;
	    vendor?: string;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	    }
	}
	export class Finding {
	    kind: string;
	    title: string;
	    target?: string;
	    detail?: string;
	    count?: number;
	    devices?: Device[];
	
	    static createFrom(source: any = {}) {
	        return new Finding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.target = source["target"];
	        this.detail = source["detail"];
	        this.count = source["count"];
	        this.devices = this.convertValues(source["devices"], Device);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Neighbor {
	    protocol: string;
	    mac: string;
	    name?: string;
	    model?: string;
	    port?: string;
	    portDescription?: string;
	    management?: string;
	    vlan?: number;
	
	    static createFrom(source: any = {}) {
	        return new Neighbor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.protocol = source["protocol"];
	        this.mac = source["mac"];
	        this.name = source["name"];
	        this.model = source["model"];
	        this.port = source["port"];
	        this.portDescription = source["portDescription"];
	        this.management = source["management"];
	        this.vlan = source["vlan"];
	    }
	}
	export class RoutingHint {
	    protocol: string;
	    source: string;
	    group?: number;
	    priority?: number;
	    state?: string;
	    virtualIP?: string;
	    routerID?: string;
	    network?: string;
	    vlan?: number;
	
	    static createFrom(source: any = {}) {
	        return new RoutingHint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.protocol = source["protocol"];
	        this.source = source["source"];
	        this.group = source["group"];
	        this.priority = source["priority"];
	        this.state = source["state"];
	        this.virtualIP = source["virtualIP"];
	        this.routerID = source["routerID"];
	        this.network = source["network"];
	        this.vlan = source["vlan"];
	    }
	}
	export class Report {
	    routing?: RoutingHint[];
	    frames: number;
	    neighbors: Neighbor[];
	    findings: Finding[];
	    brief: string;
	    redacted: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.routing = this.convertValues(source["routing"], RoutingHint);
	        this.frames = source["frames"];
	        this.neighbors = this.convertValues(source["neighbors"], Neighbor);
	        this.findings = this.convertValues(source["findings"], Finding);
	        this.brief = source["brief"];
	        this.redacted = source["redacted"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace perf {
	
	export class Config {
	    target: string;
	    seconds: number;
	    udp: boolean;
	    direction: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.seconds = source["seconds"];
	        this.udp = source["udp"];
	        this.direction = source["direction"];
	    }
	}
	export class Direction {
	    bytes: number;
	    seconds: number;
	    mbps: number;
	    sent: number;
	    received: number;
	    lossPercent: number;
	    jitterMs: number;
	    reordered: number;
	
	    static createFrom(source: any = {}) {
	        return new Direction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bytes = source["bytes"];
	        this.seconds = source["seconds"];
	        this.mbps = source["mbps"];
	        this.sent = source["sent"];
	        this.received = source["received"];
	        this.lossPercent = source["lossPercent"];
	        this.jitterMs = source["jitterMs"];
	        this.reordered = source["reordered"];
	    }
	}
	export class Report {
	    protocol: string;
	    up?: Direction;
	    down?: Direction;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.protocol = source["protocol"];
	        this.up = this.convertValues(source["up"], Direction);
	        this.down = this.convertValues(source["down"], Direction);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Ticket {
	    listen: string;
	    token: string;
	
	    static createFrom(source: any = {}) {
	        return new Ticket(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.listen = source["listen"];
	        this.token = source["token"];
	    }
	}

}

export namespace ping {
	
	export class Config {
	    target: string;
	    protocol: string;
	    port: number;
	    count: number;
	    intervalMs: number;
	    timeoutMs: number;
	    size: number;
	    ttl: number;
	    tos: number;
	    df: boolean;
	    source: string;
	    reverseDns: boolean;
	    autoTcpFallback: boolean;
	    fallbackPorts?: number[];
	    fallbackAfter: number;
	    udpPayload?: string;
	    dnsName?: string;
	    dnsType?: string;
	    keyword?: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.protocol = source["protocol"];
	        this.port = source["port"];
	        this.count = source["count"];
	        this.intervalMs = source["intervalMs"];
	        this.timeoutMs = source["timeoutMs"];
	        this.size = source["size"];
	        this.ttl = source["ttl"];
	        this.tos = source["tos"];
	        this.df = source["df"];
	        this.source = source["source"];
	        this.reverseDns = source["reverseDns"];
	        this.autoTcpFallback = source["autoTcpFallback"];
	        this.fallbackPorts = source["fallbackPorts"];
	        this.fallbackAfter = source["fallbackAfter"];
	        this.udpPayload = source["udpPayload"];
	        this.dnsName = source["dnsName"];
	        this.dnsType = source["dnsType"];
	        this.keyword = source["keyword"];
	    }
	}
	export class Sample {
	    dualStackHint?: string;
	    seq: number;
	    target: string;
	    address: string;
	    protocol: string;
	    status: string;
	    rttMs: number;
	    time: string;
	    error: string;
	    cause?: string;
	    advice?: string;
	    code: number;
	    ttl: number;
	    httpStatus?: number;
	    dnsMs?: number;
	    tcpMs?: number;
	    tlsMs?: number;
	    ttfbMs?: number;
	    totalMs?: number;
	    certIssuer?: string;
	    certDays: number;
	    keywordMatched?: boolean;
	    bodyTruncated?: boolean;
	    hostname?: string;
	    answers?: string[];
	    fallback?: boolean;
	    fallbackPort?: number;
	    fallbackStatus?: string;
	    fallbackRttMs?: number;
	    responded: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Sample(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dualStackHint = source["dualStackHint"];
	        this.seq = source["seq"];
	        this.target = source["target"];
	        this.address = source["address"];
	        this.protocol = source["protocol"];
	        this.status = source["status"];
	        this.rttMs = source["rttMs"];
	        this.time = source["time"];
	        this.error = source["error"];
	        this.cause = source["cause"];
	        this.advice = source["advice"];
	        this.code = source["code"];
	        this.ttl = source["ttl"];
	        this.httpStatus = source["httpStatus"];
	        this.dnsMs = source["dnsMs"];
	        this.tcpMs = source["tcpMs"];
	        this.tlsMs = source["tlsMs"];
	        this.ttfbMs = source["ttfbMs"];
	        this.totalMs = source["totalMs"];
	        this.certIssuer = source["certIssuer"];
	        this.certDays = source["certDays"];
	        this.keywordMatched = source["keywordMatched"];
	        this.bodyTruncated = source["bodyTruncated"];
	        this.hostname = source["hostname"];
	        this.answers = source["answers"];
	        this.fallback = source["fallback"];
	        this.fallbackPort = source["fallbackPort"];
	        this.fallbackStatus = source["fallbackStatus"];
	        this.fallbackRttMs = source["fallbackRttMs"];
	        this.responded = source["responded"];
	    }
	}
	export class Stats {
	    sent: number;
	    received: number;
	    lost: number;
	    lossPercent: number;
	    minMs: number;
	    maxMs: number;
	    avgMs: number;
	    jitterMs: number;
	    p95Ms: number;
	
	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sent = source["sent"];
	        this.received = source["received"];
	        this.lost = source["lost"];
	        this.lossPercent = source["lossPercent"];
	        this.minMs = source["minMs"];
	        this.maxMs = source["maxMs"];
	        this.avgMs = source["avgMs"];
	        this.jitterMs = source["jitterMs"];
	        this.p95Ms = source["p95Ms"];
	    }
	}

}

export namespace playbook {
	
	export class Book {
	    name: string;
	    steps: string[];
	
	    static createFrom(source: any = {}) {
	        return new Book(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.steps = source["steps"];
	    }
	}
	export class Choice {
	    label: string;
	    next: string;
	
	    static createFrom(source: any = {}) {
	        return new Choice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.next = source["next"];
	    }
	}
	export class Route {
	    status?: string;
	    match?: string;
	    next: string;
	
	    static createFrom(source: any = {}) {
	        return new Route(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.match = source["match"];
	        this.next = source["next"];
	    }
	}
	export class Params {
	    target?: string;
	    port?: number;
	    url?: string;
	    dns?: string;
	    match?: string;
	    expectStatus?: number;
	    size?: number;
	    timeoutSec?: number;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new Params(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.port = source["port"];
	        this.url = source["url"];
	        this.dns = source["dns"];
	        this.match = source["match"];
	        this.expectStatus = source["expectStatus"];
	        this.size = source["size"];
	        this.timeoutSec = source["timeoutSec"];
	        this.note = source["note"];
	    }
	}
	export class Node {
	    params?: Params;
	    instructions?: string;
	    ai_handoff?: boolean;
	    id: string;
	    type: string;
	    title: string;
	    action?: string;
	    routes?: Route[];
	    choices?: Choice[];
	    steps?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Node(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.params = this.convertValues(source["params"], Params);
	        this.instructions = source["instructions"];
	        this.ai_handoff = source["ai_handoff"];
	        this.id = source["id"];
	        this.type = source["type"];
	        this.title = source["title"];
	        this.action = source["action"];
	        this.routes = this.convertValues(source["routes"], Route);
	        this.choices = this.convertValues(source["choices"], Choice);
	        this.steps = source["steps"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Observation {
	    next: string;
	    status: string;
	    evidence: string;
	
	    static createFrom(source: any = {}) {
	        return new Observation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.next = source["next"];
	        this.status = source["status"];
	        this.evidence = source["evidence"];
	    }
	}
	
	export class Recording {
	    active: boolean;
	    steps: string[];
	
	    static createFrom(source: any = {}) {
	        return new Recording(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.steps = source["steps"];
	    }
	}
	export class Row {
	    step: string;
	    status: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.step = source["step"];
	        this.status = source["status"];
	        this.detail = source["detail"];
	    }
	}
	export class Report {
	    name: string;
	    rows: Row[];
	    brief: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.rows = this.convertValues(source["rows"], Row);
	        this.brief = source["brief"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Tree {
	    schema: string;
	    name: string;
	    start: string;
	    nodes: Node[];
	
	    static createFrom(source: any = {}) {
	        return new Tree(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schema = source["schema"];
	        this.name = source["name"];
	        this.start = source["start"];
	        this.nodes = this.convertValues(source["nodes"], Node);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace printer {
	
	export class Event {
	    id: number;
	    time: string;
	    code: string;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.code = source["code"];
	    }
	}
	export class GuideCase {
	    id: string;
	    title: string;
	    check: string;
	    action: string;
	    source: string;
	    sources: string[];
	    codes: string[];
	    keywords: string[];
	
	    static createFrom(source: any = {}) {
	        return new GuideCase(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.check = source["check"];
	        this.action = source["action"];
	        this.source = source["source"];
	        this.sources = source["sources"];
	        this.codes = source["codes"];
	        this.keywords = source["keywords"];
	    }
	}
	export class Port {
	    number: number;
	    open: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Port(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.open = source["open"];
	    }
	}
	export class Queue {
	    name: string;
	    driver: string;
	    driverVersion: string;
	    driverType: string;
	    port: string;
	    portType: string;
	    ip: string;
	    number: number;
	    snmp?: boolean;
	    isDefault: boolean;
	    jobs: number;
	    oldestSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new Queue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.driver = source["driver"];
	        this.driverVersion = source["driverVersion"];
	        this.driverType = source["driverType"];
	        this.port = source["port"];
	        this.portType = source["portType"];
	        this.ip = source["ip"];
	        this.number = source["number"];
	        this.snmp = source["snmp"];
	        this.isDefault = source["isDefault"];
	        this.jobs = source["jobs"];
	        this.oldestSeconds = source["oldestSeconds"];
	    }
	}
	export class RepairRequest {
	    action: string;
	    queue: string;
	    ip: string;
	    confirmed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RepairRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.queue = source["queue"];
	        this.ip = source["ip"];
	        this.confirmed = source["confirmed"];
	    }
	}
	export class Report {
	    os: string;
	    bits: string;
	    spooler: string;
	    managedDefault?: boolean;
	    queues: Queue[];
	    events: Event[];
	    ports: Port[];
	    supplies: string[];
	    findings: string[];
	    matches: GuideCase[];
	    receipt: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.os = source["os"];
	        this.bits = source["bits"];
	        this.spooler = source["spooler"];
	        this.managedDefault = source["managedDefault"];
	        this.queues = this.convertValues(source["queues"], Queue);
	        this.events = this.convertValues(source["events"], Event);
	        this.ports = this.convertValues(source["ports"], Port);
	        this.supplies = source["supplies"];
	        this.findings = source["findings"];
	        this.matches = this.convertValues(source["matches"], GuideCase);
	        this.receipt = source["receipt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Request {
	    role: string;
	    target: string;
	    queue: string;
	    peerOS: string;
	    peerBits: string;
	    devicePage: string;
	    hostPage: string;
	    clientPage: string;
	    stage: string;
	    code: string;
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.role = source["role"];
	        this.target = source["target"];
	        this.queue = source["queue"];
	        this.peerOS = source["peerOS"];
	        this.peerBits = source["peerBits"];
	        this.devicePage = source["devicePage"];
	        this.hostPage = source["hostPage"];
	        this.clientPage = source["clientPage"];
	        this.stage = source["stage"];
	        this.code = source["code"];
	    }
	}

}

export namespace probeops {
	
	export class MTUConfig {
	    target: string;
	    minMTU: number;
	    maxMTU: number;
	    timeoutMs: number;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new MTUConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.minMTU = source["minMTU"];
	        this.maxMTU = source["maxMTU"];
	        this.timeoutMs = source["timeoutMs"];
	        this.source = source["source"];
	    }
	}
	export class MTUTrial {
	    mtu: number;
	    status: string;
	    rttMs: number;
	
	    static createFrom(source: any = {}) {
	        return new MTUTrial(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mtu = source["mtu"];
	        this.status = source["status"];
	        this.rttMs = source["rttMs"];
	    }
	}
	export class MTUResult {
	    mtu: number;
	    payloadSize: number;
	    verified: boolean;
	    ceilingReached: boolean;
	    reason: string;
	    trials: MTUTrial[];
	
	    static createFrom(source: any = {}) {
	        return new MTUResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mtu = source["mtu"];
	        this.payloadSize = source["payloadSize"];
	        this.verified = source["verified"];
	        this.ceilingReached = source["ceilingReached"];
	        this.reason = source["reason"];
	        this.trials = this.convertValues(source["trials"], MTUTrial);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SizeConfig {
	    target: string;
	    startSize: number;
	    endSize: number;
	    step: number;
	    count: number;
	    timeoutMs: number;
	    intervalMs: number;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new SizeConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.startSize = source["startSize"];
	        this.endSize = source["endSize"];
	        this.step = source["step"];
	        this.count = source["count"];
	        this.timeoutMs = source["timeoutMs"];
	        this.intervalMs = source["intervalMs"];
	        this.source = source["source"];
	    }
	}
	export class SizeResult {
	    size: number;
	    stats: ping.Stats;
	
	    static createFrom(source: any = {}) {
	        return new SizeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.size = source["size"];
	        this.stats = this.convertValues(source["stats"], ping.Stats);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SweepConfig {
	    targets: string;
	    concurrency: number;
	    timeoutMs: number;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new SweepConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.concurrency = source["concurrency"];
	        this.timeoutMs = source["timeoutMs"];
	        this.source = source["source"];
	    }
	}
	export class SweepResult {
	    address: string;
	    online: boolean;
	    status: string;
	    rttMs: number;
	    mac: string;
	    vendor: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new SweepResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.online = source["online"];
	        this.status = source["status"];
	        this.rttMs = source["rttMs"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.error = source["error"];
	    }
	}

}

export namespace rectify {

	export class Item {
	    id: string;
	    place: string;
	    issue: string;
	    owner: string;
	    stage: string;
	    proof: string;
	    createdAt: string;
	    updatedAt: string;

	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.place = source["place"];
	        this.issue = source["issue"];
	        this.owner = source["owner"];
	        this.stage = source["stage"];
	        this.proof = source["proof"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class Board {
	    revision: string;
	    items: Item[];

	    static createFrom(source: any = {}) {
	        return new Board(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.items = this.convertValues(source["items"], Item);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Conflict {
	    local: Item;
	    incoming: Item;

	    static createFrom(source: any = {}) {
	        return new Conflict(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.local = this.convertValues(source["local"], Item);
	        this.incoming = this.convertValues(source["incoming"], Item);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Edit {
	    transfer?: string;
	    replace?: string[];
	    revision: string;
	    item: Item;
	    remove: boolean;

	    static createFrom(source: any = {}) {
	        return new Edit(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.transfer = source["transfer"];
	        this.replace = source["replace"];
	        this.revision = source["revision"];
	        this.item = this.convertValues(source["item"], Item);
	        this.remove = source["remove"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

	export class Preview {
	    site: string;
	    added: Item[];
	    repeated: number;
	    conflicts: Conflict[];

	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.site = source["site"];
	        this.added = this.convertValues(source["added"], Item);
	        this.repeated = source["repeated"];
	        this.conflicts = this.convertValues(source["conflicts"], Conflict);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace remote {
	
	export class Status {
	    url: string;
	    pin: string;
	    paired: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.pin = source["pin"];
	        this.paired = source["paired"];
	    }
	}

}

export namespace roster {
	
	export class Device {
	    conflictingSerials?: string[];
	    ip: string;
	    mac: string;
	    serial: string;
	    model: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.conflictingSerials = source["conflictingSerials"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.serial = source["serial"];
	        this.model = source["model"];
	        this.name = source["name"];
	    }
	}
	export class Row {
	    ip: string;
	    serial: string;
	    name: string;
	    lookup?: string;
	    state: string;
	    deviceIndex: number;
	    media: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.serial = source["serial"];
	        this.name = source["name"];
	        this.lookup = source["lookup"];
	        this.state = source["state"];
	        this.deviceIndex = source["deviceIndex"];
	        this.media = source["media"];
	    }
	}
	export class Result {
	    rows: Row[];
	    extra: number[];
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rows = this.convertValues(source["rows"], Row);
	        this.extra = source["extra"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace routeload {

	export class Row {
	    devices: number;
	    rttMs?: number;
	    lossPct?: number;
	    feel: string;

	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.devices = source["devices"];
	        this.rttMs = source["rttMs"];
	        this.lossPct = source["lossPct"];
	        this.feel = source["feel"];
	    }
	}
	export class Measurement {
	    downloadedBytes: number;
	    downloadMbps: number;
	    elapsedMs: number;
	    gatewayAvailable: boolean;
	    gatewayBaselineMs: number;
	    gatewayP90Ms: number;
	    gatewaySamples: number;
	    gatewayLoss: number;
	    limited: boolean;
	    reason?: string;
	    conclusion: string;
	    limitMbps?: number;
	    method: string;
	    scenario: string;
	    mode: string;
	    warnings?: string[];
	    stable?: number;
	    atLeast?: boolean;
	    advice?: string;
	    rows?: Row[];
	    current?: number;
	    confirming?: boolean;
	    // Go type: time
	    ended?: any;

	    static createFrom(source: any = {}) {
	        return new Measurement(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.downloadedBytes = source["downloadedBytes"];
	        this.downloadMbps = source["downloadMbps"];
	        this.elapsedMs = source["elapsedMs"];
	        this.gatewayAvailable = source["gatewayAvailable"];
	        this.gatewayBaselineMs = source["gatewayBaselineMs"];
	        this.gatewayP90Ms = source["gatewayP90Ms"];
	        this.gatewaySamples = source["gatewaySamples"];
	        this.gatewayLoss = source["gatewayLoss"];
	        this.limited = source["limited"];
	        this.reason = source["reason"];
	        this.conclusion = source["conclusion"];
	        this.limitMbps = source["limitMbps"];
	        this.method = source["method"];
	        this.scenario = source["scenario"];
	        this.mode = source["mode"];
	        this.warnings = source["warnings"];
	        this.stable = source["stable"];
	        this.atLeast = source["atLeast"];
	        this.advice = source["advice"];
	        this.rows = this.convertValues(source["rows"], Row);
	        this.current = source["current"];
	        this.confirming = source["confirming"];
	        this.ended = this.convertValues(source["ended"], null);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ClientStatus {
	    running: boolean;
	    startedAt?: number;
	    error?: string;
	    result?: Measurement;

	    static createFrom(source: any = {}) {
	        return new ClientStatus(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.startedAt = source["startedAt"];
	        this.error = source["error"];
	        this.result = this.convertValues(source["result"], Measurement);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ListenerStatus {
	    address: string;
	    ports: number[];
	    pin: string;
	    busy: boolean;
	    startedAt: number;

	    static createFrom(source: any = {}) {
	        return new ListenerStatus(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.ports = source["ports"];
	        this.pin = source["pin"];
	        this.busy = source["busy"];
	        this.startedAt = source["startedAt"];
	    }
	}

	export class Request {
	    limitMbps?: number;
	    method: string;
	    source: string;
	    target: string;
	    pin: string;
	    scenario: string;
	    mode: string;
	    guard: string;
	    confirmed: boolean;

	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.limitMbps = source["limitMbps"];
	        this.method = source["method"];
	        this.source = source["source"];
	        this.target = source["target"];
	        this.pin = source["pin"];
	        this.scenario = source["scenario"];
	        this.mode = source["mode"];
	        this.guard = source["guard"];
	        this.confirmed = source["confirmed"];
	    }
	}

	export class Status {
	    client: ClientStatus;
	    listener?: ListenerStatus;
	    addresses: string[];
	    baseline?: Measurement;

	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.client = this.convertValues(source["client"], ClientStatus);
	        this.listener = this.convertValues(source["listener"], ListenerStatus);
	        this.addresses = source["addresses"];
	        this.baseline = this.convertValues(source["baseline"], Measurement);
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace scanner {
	
	export class BatchConfig {
	    targets: string;
	    exclude: string;
	    ports: string;
	    excludePorts: string;
	    preset: string;
	    speed: number;
	    concurrency: number;
	    timeoutMs: number;
	    intervalMs: number;
	    udp: boolean;
	    noPing: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BatchConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.exclude = source["exclude"];
	        this.ports = source["ports"];
	        this.excludePorts = source["excludePorts"];
	        this.preset = source["preset"];
	        this.speed = source["speed"];
	        this.concurrency = source["concurrency"];
	        this.timeoutMs = source["timeoutMs"];
	        this.intervalMs = source["intervalMs"];
	        this.udp = source["udp"];
	        this.noPing = source["noPing"];
	    }
	}
	export class Endpoint {
	    target: string;
	    port: number;
	    protocol: string;
	    timeoutMs: number;
	
	    static createFrom(source: any = {}) {
	        return new Endpoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	        this.timeoutMs = source["timeoutMs"];
	    }
	}
	export class Evidence {
	    id: string;
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new Evidence(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.output = source["output"];
	    }
	}
	export class Filter {
	    targets: string;
	    exclude: string;
	    ports: string;
	    excludePorts: string;
	
	    static createFrom(source: any = {}) {
	        return new Filter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.exclude = source["exclude"];
	        this.ports = source["ports"];
	        this.excludePorts = source["excludePorts"];
	    }
	}
	export class Hop {
	    ttl: number;
	    ip: string;
	    rtt: string;
	
	    static createFrom(source: any = {}) {
	        return new Hop(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ttl = source["ttl"];
	        this.ip = source["ip"];
	        this.rtt = source["rtt"];
	    }
	}
	export class Service {
	    version?: string;
	    evidence?: Evidence[];
	    port: number;
	    protocol: string;
	    state: string;
	    reason: string;
	    name: string;
	    product?: string;
	    title?: string;
	    issuer?: string;
	    certDays?: number;
	    note: string;
	    risk?: string;
	
	    static createFrom(source: any = {}) {
	        return new Service(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.evidence = this.convertValues(source["evidence"], Evidence);
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	        this.state = source["state"];
	        this.reason = source["reason"];
	        this.name = source["name"];
	        this.product = source["product"];
	        this.title = source["title"];
	        this.issuer = source["issuer"];
	        this.certDays = source["certDays"];
	        this.note = source["note"];
	        this.risk = source["risk"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PortGroup {
	    state: string;
	    reason: string;
	    protocol: string;
	    ports: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new PortGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.reason = source["reason"];
	        this.protocol = source["protocol"];
	        this.ports = source["ports"];
	        this.count = source["count"];
	    }
	}
	export class Host {
	    model: string;
	    serial: string;
	    cameraIdentities?: discovery.Device[];
	    cameraConflict?: boolean;
	    camera?: discovery.Device;
	    evidence?: Evidence[];
	    route?: Hop[];
	    groups?: PortGroup[];
	    discovery?: string;
	    address: string;
	    name?: string;
	    mac: string;
	    vendor: string;
	    os?: string;
	    kind: string;
	    state: string;
	    services: Service[];
	
	    static createFrom(source: any = {}) {
	        return new Host(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.serial = source["serial"];
	        this.cameraIdentities = this.convertValues(source["cameraIdentities"], discovery.Device);
	        this.cameraConflict = source["cameraConflict"];
	        this.camera = this.convertValues(source["camera"], discovery.Device);
	        this.evidence = this.convertValues(source["evidence"], Evidence);
	        this.route = this.convertValues(source["route"], Hop);
	        this.groups = this.convertValues(source["groups"], PortGroup);
	        this.discovery = source["discovery"];
	        this.address = source["address"];
	        this.name = source["name"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.os = source["os"];
	        this.kind = source["kind"];
	        this.state = source["state"];
	        this.services = this.convertValues(source["services"], Service);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NativeOptions {
	    type: string;
	    version: boolean;
	    os: boolean;
	    trace: boolean;
	    scripts: string[];
	
	    static createFrom(source: any = {}) {
	        return new NativeOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.version = source["version"];
	        this.os = source["os"];
	        this.trace = source["trace"];
	        this.scripts = source["scripts"];
	    }
	}
	
	export class Progress {
	    stage: string;
	    done: number;
	    total: number;
	    hosts: number;
	    online: number;
	
	    static createFrom(source: any = {}) {
	        return new Progress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stage = source["stage"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.hosts = source["hosts"];
	        this.online = source["online"];
	    }
	}
	export class Report {
	    arrivalScope?: string;
	    arrivalRows?: discovery.Identity[];
	    networkKey?: string;
	    scope?: string;
	    elapsedSeconds: number;
	    observedAt?: string;
	    id: string;
	    time: string;
	    source: string;
	    hosts: Host[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.arrivalScope = source["arrivalScope"];
	        this.arrivalRows = this.convertValues(source["arrivalRows"], discovery.Identity);
	        this.networkKey = source["networkKey"];
	        this.scope = source["scope"];
	        this.elapsedSeconds = source["elapsedSeconds"];
	        this.observedAt = source["observedAt"];
	        this.id = source["id"];
	        this.time = source["time"];
	        this.source = source["source"];
	        this.hosts = this.convertValues(source["hosts"], Host);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace selfcheck {
	
	export class Probe {
	    state: string;
	    ms: number;
	
	    static createFrom(source: any = {}) {
	        return new Probe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.ms = source["ms"];
	    }
	}
	export class Report {
	    schema: string;
	    checkedAt: string;
	    adapters: number;
	    wifiSignal: number;
	    proxy: string;
	    routes: number;
	    defaultRoutes: number;
	    gateway: Probe;
	    dns: Probe;
	    internet: Probe;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schema = source["schema"];
	        this.checkedAt = source["checkedAt"];
	        this.adapters = source["adapters"];
	        this.wifiSignal = source["wifiSignal"];
	        this.proxy = source["proxy"];
	        this.routes = source["routes"];
	        this.defaultRoutes = source["defaultRoutes"];
	        this.gateway = this.convertValues(source["gateway"], Probe);
	        this.dns = this.convertValues(source["dns"], Probe);
	        this.internet = this.convertValues(source["internet"], Probe);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace session {
	
	export class Activity {
	    startedAt: number;
	    progress?: string;
	    id: string;
	    kind: string;
	    target: string;
	
	    static createFrom(source: any = {}) {
	        return new Activity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startedAt = source["startedAt"];
	        this.progress = source["progress"];
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	    }
	}
	export class MTRFrame {
	    round: number;
	    time: string;
	    hops: mtr.Hop[];
	
	    static createFrom(source: any = {}) {
	        return new MTRFrame(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.round = source["round"];
	        this.time = source["time"];
	        this.hops = this.convertValues(source["hops"], mtr.Hop);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Session {
	    playback?: MTRFrame[];
	    mos?: number;
	    grade?: string;
	    id: string;
	    kind: string;
	    target: string;
	    state: string;
	    startedAt: string;
	    finishedAt: string;
	    error: string;
	    storageWarning: string;
	    config: string;
	    samples: ping.Sample[];
	    stats: ping.Stats;
	    hops: mtr.Hop[];
	    round: number;
	    routeChanges: mtr.RouteChange[];
	    loopDetected: boolean;
	    mtuResult?: probeops.MTUResult;
	    sizeResults: probeops.SizeResult[];
	    sweepResults: probeops.SweepResult[];
	    retainedSamples: number;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.playback = this.convertValues(source["playback"], MTRFrame);
	        this.mos = source["mos"];
	        this.grade = source["grade"];
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.state = source["state"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.error = source["error"];
	        this.storageWarning = source["storageWarning"];
	        this.config = source["config"];
	        this.samples = this.convertValues(source["samples"], ping.Sample);
	        this.stats = this.convertValues(source["stats"], ping.Stats);
	        this.hops = this.convertValues(source["hops"], mtr.Hop);
	        this.round = source["round"];
	        this.routeChanges = this.convertValues(source["routeChanges"], mtr.RouteChange);
	        this.loopDetected = source["loopDetected"];
	        this.mtuResult = this.convertValues(source["mtuResult"], probeops.MTUResult);
	        this.sizeResults = this.convertValues(source["sizeResults"], probeops.SizeResult);
	        this.sweepResults = this.convertValues(source["sweepResults"], probeops.SweepResult);
	        this.retainedSamples = source["retainedSamples"];
	        this.truncated = source["truncated"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace sessionbench {
	
	export class CapacityResult {
	    baseline: number;
	    remaining: number;
	    used: number;
	    percent: number;
	    risk: string;
	
	    static createFrom(source: any = {}) {
	        return new CapacityResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.baseline = source["baseline"];
	        this.remaining = source["remaining"];
	        this.used = source["used"];
	        this.percent = source["percent"];
	        this.risk = source["risk"];
	    }
	}
	export class ProbeStatus {
	    startedAt?: number;
	    target?: string;
	    running: boolean;
	    phase: string;
	    samples: number;
	    total: number;
	    failures: number;
	    active: number;
	    rttMillis: number;
	    baselineMillis: number;
	    gatewayState: string;
	    gatewayMillis: number;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new ProbeStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startedAt = source["startedAt"];
	        this.target = source["target"];
	        this.running = source["running"];
	        this.phase = source["phase"];
	        this.samples = source["samples"];
	        this.total = source["total"];
	        this.failures = source["failures"];
	        this.active = source["active"];
	        this.rttMillis = source["rttMillis"];
	        this.baselineMillis = source["baselineMillis"];
	        this.gatewayState = source["gatewayState"];
	        this.gatewayMillis = source["gatewayMillis"];
	        this.reason = source["reason"];
	    }
	}
	export class SimulationResult {
	    peak: number;
	    steps: number;
	    elapsedSeconds: number;
	    fused: boolean;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new SimulationResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.peak = source["peak"];
	        this.steps = source["steps"];
	        this.elapsedSeconds = source["elapsedSeconds"];
	        this.fused = source["fused"];
	        this.reason = source["reason"];
	    }
	}
	export class SinkStatus {
	    startedAt?: number;
	    running: boolean;
	    listen: string;
	    basePort: number;
	    ports: number;
	    active: number;
	    maxConns: number;
	
	    static createFrom(source: any = {}) {
	        return new SinkStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startedAt = source["startedAt"];
	        this.running = source["running"];
	        this.listen = source["listen"];
	        this.basePort = source["basePort"];
	        this.ports = source["ports"];
	        this.active = source["active"];
	        this.maxConns = source["maxConns"];
	    }
	}

}

export namespace snmpaudit {
	
	export class CPU {
	    index: string;
	    percent: number;
	    level: string;
	
	    static createFrom(source: any = {}) {
	        return new CPU(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.percent = source["percent"];
	        this.level = source["level"];
	    }
	}
	export class Fault {
	    name: string;
	    count: number;
	    growth?: number;
	
	    static createFrom(source: any = {}) {
	        return new Fault(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	        this.growth = source["growth"];
	    }
	}
	export class PoEPort {
	    group: string;
	    port: string;
	    state: string;
	    class?: number;
	    watts?: number;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new PoEPort(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.port = source["port"];
	        this.state = source["state"];
	        this.class = source["class"];
	        this.watts = source["watts"];
	        this.note = source["note"];
	    }
	}
	export class PowerBudget {
	    group: string;
	    capacityW?: number;
	    usedW?: number;
	    percent?: number;
	
	    static createFrom(source: any = {}) {
	        return new PowerBudget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.capacityW = source["capacityW"];
	        this.usedW = source["usedW"];
	        this.percent = source["percent"];
	    }
	}
	export class PoEReport {
	    ports: PoEPort[];
	    budgets: PowerBudget[];
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new PoEReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ports = this.convertValues(source["ports"], PoEPort);
	        this.budgets = this.convertValues(source["budgets"], PowerBudget);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Port {
	    index: string;
	    name: string;
	    up: boolean;
	    speed: number;
	    inMbps?: number;
	    outMbps?: number;
	    utilization?: number;
	    faults: Fault[];
	    flags: string[];
	    aggregate: string;
	
	    static createFrom(source: any = {}) {
	        return new Port(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.name = source["name"];
	        this.up = source["up"];
	        this.speed = source["speed"];
	        this.inMbps = source["inMbps"];
	        this.outMbps = source["outMbps"];
	        this.utilization = source["utilization"];
	        this.faults = this.convertValues(source["faults"], Fault);
	        this.flags = source["flags"];
	        this.aggregate = source["aggregate"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Sensor {
	    index: string;
	    direction: string;
	    dbm: number;
	    weak: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Sensor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.direction = source["direction"];
	        this.dbm = source["dbm"];
	        this.weak = source["weak"];
	    }
	}
	export class Report {
	    poe: PoEReport;
	    target: string;
	    ddm: string;
	    ports: Port[];
	    optics: Sensor[];
	    cpu: CPU[];
	    alerts: string[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.poe = this.convertValues(source["poe"], PoEReport);
	        this.target = source["target"];
	        this.ddm = source["ddm"];
	        this.ports = this.convertValues(source["ports"], Port);
	        this.optics = this.convertValues(source["optics"], Sensor);
	        this.cpu = this.convertValues(source["cpu"], CPU);
	        this.alerts = source["alerts"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace speedtest {
	
	export class Certificate {
	    host: string;
	    issuer: string;
	    expires: string;
	    days: number;
	    matched: boolean;
	    trusted: boolean;
	    level: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Certificate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.issuer = source["issuer"];
	        this.expires = source["expires"];
	        this.days = source["days"];
	        this.matched = source["matched"];
	        this.trusted = source["trusted"];
	        this.level = source["level"];
	        this.note = source["note"];
	    }
	}
	export class Config {
	    source: string;
	    downloadUrl: string;
	    uploadUrl: string;
	    seconds: number;
	    streams: number;
	    publicIp: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.downloadUrl = source["downloadUrl"];
	        this.uploadUrl = source["uploadUrl"];
	        this.seconds = source["seconds"];
	        this.streams = source["streams"];
	        this.publicIp = source["publicIp"];
	    }
	}
	export class DNSResult {
	    source: string;
	    ms: number;
	    ips: string[];
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new DNSResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.ms = source["ms"];
	        this.ips = source["ips"];
	        this.note = source["note"];
	    }
	}
	export class Measurement {
	    mbps: number;
	    bytes: number;
	    seconds: number;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Measurement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mbps = source["mbps"];
	        this.bytes = source["bytes"];
	        this.seconds = source["seconds"];
	        this.note = source["note"];
	    }
	}
	export class Rank {
	    name: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new Rank(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	    }
	}
	export class Result {
	    download: Measurement;
	    upload: Measurement;
	    ipv4: string;
	    ipv6: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.download = this.convertValues(source["download"], Measurement);
	        this.upload = this.convertValues(source["upload"], Measurement);
	        this.ipv4 = source["ipv4"];
	        this.ipv6 = source["ipv6"];
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SessionReport {
	    total: number;
	    tcp: number;
	    udp: number;
	    states: Record<string, number>;
	    processes: Rank[];
	    services: Rank[];
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new SessionReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.tcp = source["tcp"];
	        this.udp = source["udp"];
	        this.states = source["states"];
	        this.processes = this.convertValues(source["processes"], Rank);
	        this.services = this.convertValues(source["services"], Rank);
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace storage {
	
	export class InspectionLog {
	    at: string;
	    plan: string;
	    report: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new InspectionLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.plan = source["plan"];
	        this.report = source["report"];
	        this.message = source["message"];
	    }
	}
	export class PointEntry {
	    conflictingSerials?: string[];
	    ip: string;
	    mac: string;
	    serial: string;
	    model: string;
	    name: string;
	    spot: string;
	
	    static createFrom(source: any = {}) {
	        return new PointEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.conflictingSerials = source["conflictingSerials"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.serial = source["serial"];
	        this.model = source["model"];
	        this.name = source["name"];
	        this.spot = source["spot"];
	    }
	}
	export class Project {
	    id: string;
	    name: string;
	    siteNote: string;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.siteNote = source["siteNote"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class Record {
	    id: string;
	    kind: string;
	    target: string;
	    state: string;
	    startedAt: string;
	    finishedAt: string;
	    payload?: string;
	
	    static createFrom(source: any = {}) {
	        return new Record(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.state = source["state"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.payload = source["payload"];
	    }
	}
	export class ScanRecord {
	    id: string;
	    time: string;
	    source: string;
	    hosts: number;
	    services: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.source = source["source"];
	        this.hosts = source["hosts"];
	        this.services = source["services"];
	    }
	}
	export class TargetBookmark {
	    target: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new TargetBookmark(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.note = source["note"];
	    }
	}

}

export namespace switchcli {
	
	export class Config {
	    protocol: string;
	    address: string;
	    user: string;
	    baud: number;
	    fingerprint: string;
	    remember: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.protocol = source["protocol"];
	        this.address = source["address"];
	        this.user = source["user"];
	        this.baud = source["baud"];
	        this.fingerprint = source["fingerprint"];
	        this.remember = source["remember"];
	    }
	}
	export class DiffLine {
	    kind: string;
	    text: string;
	    old: number;
	    new: number;
	
	    static createFrom(source: any = {}) {
	        return new DiffLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.old = source["old"];
	        this.new = source["new"];
	    }
	}
	export class ConfigDiff {
	    added: number;
	    removed: number;
	    lines: DiffLine[];
	
	    static createFrom(source: any = {}) {
	        return new ConfigDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.removed = source["removed"];
	        this.lines = this.convertValues(source["lines"], DiffLine);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConfigInput {
	    name: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.text = source["text"];
	    }
	}
	
	export class Finding {
	    device: string;
	    port: string;
	    line: number;
	    level: string;
	    title: string;
	    action: string;
	
	    static createFrom(source: any = {}) {
	        return new Finding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.device = source["device"];
	        this.port = source["port"];
	        this.line = source["line"];
	        this.level = source["level"];
	        this.title = source["title"];
	        this.action = source["action"];
	    }
	}
	export class Identity {
	    vendor: string;
	    family: string;
	    model: string;
	
	    static createFrom(source: any = {}) {
	        return new Identity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vendor = source["vendor"];
	        this.family = source["family"];
	        this.model = source["model"];
	    }
	}
	export class LogTranslation {
	    matched: boolean;
	    vendor: string;
	    title: string;
	    action: string;
	
	    static createFrom(source: any = {}) {
	        return new LogTranslation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matched = source["matched"];
	        this.vendor = source["vendor"];
	        this.title = source["title"];
	        this.action = source["action"];
	    }
	}
	export class ManualEntry {
	    id: string;
	    vendor: string;
	    title: string;
	    keywords: string[];
	    commands: string[];
	    notes: string;
	
	    static createFrom(source: any = {}) {
	        return new ManualEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.vendor = source["vendor"];
	        this.title = source["title"];
	        this.keywords = source["keywords"];
	        this.commands = source["commands"];
	        this.notes = source["notes"];
	    }
	}
	export class ManualFile {
	    root: number;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new ManualFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.name = source["name"];
	    }
	}
	export class Pair {
	    pair: string;
	    state: string;
	    meters?: number;
	
	    static createFrom(source: any = {}) {
	        return new Pair(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pair = source["pair"];
	        this.state = source["state"];
	        this.meters = source["meters"];
	    }
	}
	export class RescueGuide {
	    vendor: string;
	    warning: string;
	    steps: string[];
	    supportUrl: string;
	    backupCommand: string;
	
	    static createFrom(source: any = {}) {
	        return new RescueGuide(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vendor = source["vendor"];
	        this.warning = source["warning"];
	        this.steps = source["steps"];
	        this.supportUrl = source["supportUrl"];
	        this.backupCommand = source["backupCommand"];
	    }
	}
	export class TrunkLink {
	    left: string;
	    leftPort: string;
	    right: string;
	    rightPort: string;
	
	    static createFrom(source: any = {}) {
	        return new TrunkLink(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.left = source["left"];
	        this.leftPort = source["leftPort"];
	        this.right = source["right"];
	        this.rightPort = source["rightPort"];
	    }
	}
	export class View {
	    text: string;
	    closed: boolean;
	    cursor: number;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new View(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.closed = source["closed"];
	        this.cursor = source["cursor"];
	        this.truncated = source["truncated"];
	    }
	}

}

export namespace toolbox {
	
	export class Formats {
	    vendor?: string;
	    standard: string;
	    huawei: string;
	    cisco: string;
	    plain: string;
	
	    static createFrom(source: any = {}) {
	        return new Formats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vendor = source["vendor"];
	        this.standard = source["standard"];
	        this.huawei = source["huawei"];
	        this.cisco = source["cisco"];
	        this.plain = source["plain"];
	    }
	}
	export class Mapping {
	    line: number;
	    ip: string;
	    name: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Mapping(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.ip = source["ip"];
	        this.name = source["name"];
	        this.note = source["note"];
	    }
	}
	export class Network {
	    prefix: string;
	    last: string;
	    addresses: string;
	    parts: string[];
	
	    static createFrom(source: any = {}) {
	        return new Network(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.prefix = source["prefix"];
	        this.last = source["last"];
	        this.addresses = source["addresses"];
	        this.parts = source["parts"];
	    }
	}
	export class Port {
	    protocol: string;
	    address: string;
	    port: number;
	    pid: number;
	    process: string;
	
	    static createFrom(source: any = {}) {
	        return new Port(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.protocol = source["protocol"];
	        this.address = source["address"];
	        this.port = source["port"];
	        this.pid = source["pid"];
	        this.process = source["process"];
	    }
	}

}

export namespace topology {
	
	export class Vertex {
	    x: number;
	    y: number;
	    bulge?: number;
	
	    static createFrom(source: any = {}) {
	        return new Vertex(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.bulge = source["bulge"];
	    }
	}
	export class Shape {
	    kind: string;
	    layer: string;
	    points: Vertex[];
	    closed?: boolean;
	    radius?: number;
	    start?: number;
	    end?: number;
	    height?: number;
	    text?: string;
	
	    static createFrom(source: any = {}) {
	        return new Shape(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.layer = source["layer"];
	        this.points = this.convertValues(source["points"], Vertex);
	        this.closed = source["closed"];
	        this.radius = source["radius"];
	        this.start = source["start"];
	        this.end = source["end"];
	        this.height = source["height"];
	        this.text = source["text"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Drawing {
	    shapes: Shape[];
	    hidden: string[];
	
	    static createFrom(source: any = {}) {
	        return new Drawing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shapes = this.convertValues(source["shapes"], Shape);
	        this.hidden = source["hidden"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Node {
	    networkKey?: string;
	    autoParent?: string;
	    uplink?: boolean;
	    external?: boolean;
	    peer?: string;
	    id: string;
	    label: string;
	    ip: string;
	    mac: string;
	    parent: string;
	    evidence: string;
	    fog: boolean;
	    manual: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Node(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.networkKey = source["networkKey"];
	        this.autoParent = source["autoParent"];
	        this.uplink = source["uplink"];
	        this.external = source["external"];
	        this.peer = source["peer"];
	        this.id = source["id"];
	        this.label = source["label"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.parent = source["parent"];
	        this.evidence = source["evidence"];
	        this.fog = source["fog"];
	        this.manual = source["manual"];
	    }
	}
	export class Graph {
	    clearedAt?: Record<string, string>;
	    hintIDs?: string[];
	    cursor: number;
	    nodes: Record<string, Node>;
	    hints: string[];
	
	    static createFrom(source: any = {}) {
	        return new Graph(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clearedAt = source["clearedAt"];
	        this.hintIDs = source["hintIDs"];
	        this.cursor = source["cursor"];
	        this.nodes = this.convertValues(source["nodes"], Node, true);
	        this.hints = source["hints"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Pin {
	    ip: string;
	    label: string;
	    x: number;
	    y: number;
	
	    static createFrom(source: any = {}) {
	        return new Pin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.label = source["label"];
	        this.x = source["x"];
	        this.y = source["y"];
	    }
	}
	export class Map {
	    cad?: Drawing;
	    photo: string;
	    pins: Pin[];
	
	    static createFrom(source: any = {}) {
	        return new Map(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cad = this.convertValues(source["cad"], Drawing);
	        this.photo = source["photo"];
	        this.pins = this.convertValues(source["pins"], Pin);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	

}

export namespace traffic {
	
	export class Endpoint {
	    address: string;
	    mac: string;
	    vendor: string;
	    bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new Endpoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.bytes = source["bytes"];
	    }
	}
	export class LAN {
	    index: number;
	    note: string;
	    srcMac: Endpoint[];
	    dstMac: Endpoint[];
	    srcIp: Endpoint[];
	    dstIp: Endpoint[];
	
	    static createFrom(source: any = {}) {
	        return new LAN(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.note = source["note"];
	        this.srcMac = this.convertValues(source["srcMac"], Endpoint);
	        this.dstMac = this.convertValues(source["dstMac"], Endpoint);
	        this.srcIp = this.convertValues(source["srcIp"], Endpoint);
	        this.dstIp = this.convertValues(source["dstIp"], Endpoint);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LinkRate {
	    name: string;
	    index: number;
	    rxMbps: number;
	    txMbps: number;
	    rxPps: number;
	    txPps: number;
	
	    static createFrom(source: any = {}) {
	        return new LinkRate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.index = source["index"];
	        this.rxMbps = source["rxMbps"];
	        this.txMbps = source["txMbps"];
	        this.rxPps = source["rxPps"];
	        this.txPps = source["txPps"];
	    }
	}
	export class Process {
	    name: string;
	    pid: number;
	    tcp: number;
	    udp: number;
	    peers: number;
	    ports: string[];
	
	    static createFrom(source: any = {}) {
	        return new Process(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.pid = source["pid"];
	        this.tcp = source["tcp"];
	        this.udp = source["udp"];
	        this.peers = source["peers"];
	        this.ports = source["ports"];
	    }
	}
	export class Report {
	    seconds: number;
	    interfaces: LinkRate[];
	    processes: Process[];
	    lan: LAN;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seconds = source["seconds"];
	        this.interfaces = this.convertValues(source["interfaces"], LinkRate);
	        this.processes = this.convertValues(source["processes"], Process);
	        this.lan = this.convertValues(source["lan"], LAN);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace watchdiag {
	
	export class Device {
	    cross?: boolean;
	    unverified?: boolean;
	    ip: string;
	    vendor: string;
	    kind: string;
	    model: string;
	    serial: string;
	    mac: string;
	    saved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cross = source["cross"];
	        this.unverified = source["unverified"];
	        this.ip = source["ip"];
	        this.vendor = source["vendor"];
	        this.kind = source["kind"];
	        this.model = source["model"];
	        this.serial = source["serial"];
	        this.mac = source["mac"];
	        this.saved = source["saved"];
	    }
	}
	export class Discrepancy {
	    IP: string;
	    Name: string;
	    Serial: string;
	    Issue: string;
	    Actual: string;
	
	    static createFrom(source: any = {}) {
	        return new Discrepancy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.IP = source["IP"];
	        this.Name = source["Name"];
	        this.Serial = source["Serial"];
	        this.Issue = source["Issue"];
	        this.Actual = source["Actual"];
	    }
	}
	export class Group {
	    name: string;
	    attempts: number;
	    loss: number;
	    p95: number;
	    replies: number;
	
	    static createFrom(source: any = {}) {
	        return new Group(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.attempts = source["attempts"];
	        this.loss = source["loss"];
	        this.p95 = source["p95"];
	        this.replies = source["replies"];
	    }
	}
	export class GroupOverlap {
	    Groups: string;
	    First: number;
	    Last: number;
	    Rounds: number;
	
	    static createFrom(source: any = {}) {
	        return new GroupOverlap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Groups = source["Groups"];
	        this.First = source["First"];
	        this.Last = source["Last"];
	        this.Rounds = source["Rounds"];
	    }
	}
	export class Incident {
	    Overlaps: GroupOverlap[];
	    Number: number;
	    Start: number;
	    Last: number;
	    Recovered: number;
	    Devices: string[];
	    Groups: string[];
	    Sync: string[];
	    Peak: number;
	    PeakLoss: number;
	
	    static createFrom(source: any = {}) {
	        return new Incident(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Overlaps = this.convertValues(source["Overlaps"], GroupOverlap);
	        this.Number = source["Number"];
	        this.Start = source["Start"];
	        this.Last = source["Last"];
	        this.Recovered = source["Recovered"];
	        this.Devices = source["Devices"];
	        this.Groups = source["Groups"];
	        this.Sync = source["Sync"];
	        this.Peak = source["Peak"];
	        this.PeakLoss = source["PeakLoss"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Selection {
	    ip: string;
	    vendor: string;
	    user: string;
	    password: string;
	    discovered: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Selection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.vendor = source["vendor"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.discovered = source["discovered"];
	    }
	}
	export class Target {
	    ip: string;
	    group: string;
	
	    static createFrom(source: any = {}) {
	        return new Target(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.group = source["group"];
	    }
	}
	export class Input {
	    disableSample: boolean;
	    sampleIP: string;
	    sampleChannel: string;
	    cross: boolean;
	    extraScope: string;
	    snmpCommunity: string;
	    adapter: number;
	    source: string;
	    critical: string;
	    remember: boolean;
	    targets: Target[];
	    recorders: Selection[];
	
	    static createFrom(source: any = {}) {
	        return new Input(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.disableSample = source["disableSample"];
	        this.sampleIP = source["sampleIP"];
	        this.sampleChannel = source["sampleChannel"];
	        this.cross = source["cross"];
	        this.extraScope = source["extraScope"];
	        this.snmpCommunity = source["snmpCommunity"];
	        this.adapter = source["adapter"];
	        this.source = source["source"];
	        this.critical = source["critical"];
	        this.remember = source["remember"];
	        this.targets = this.convertValues(source["targets"], Target);
	        this.recorders = this.convertValues(source["recorders"], Selection);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Mount {
	    nvr: string;
	    channel: string;
	
	    static createFrom(source: any = {}) {
	        return new Mount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nvr = source["nvr"];
	        this.channel = source["channel"];
	    }
	}
	export class ObservedDevice {
	    ip: string;
	    kind: string;
	    model: string;
	    mac: string;
	    vendor: string;
	    serial: string;
	
	    static createFrom(source: any = {}) {
	        return new ObservedDevice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.kind = source["kind"];
	        this.model = source["model"];
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.serial = source["serial"];
	    }
	}
	export class PlatformAudit {
	    Count: number;
	    Rows: Discrepancy[];
	
	    static createFrom(source: any = {}) {
	        return new PlatformAudit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Count = source["Count"];
	        this.Rows = this.convertValues(source["Rows"], Discrepancy);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Sight {
	    device: ObservedDevice;
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new Sight(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.device = this.convertValues(source["device"], ObservedDevice);
	        this.at = source["at"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Repeated {
	    ip: string;
	    mounts: Mount[];
	
	    static createFrom(source: any = {}) {
	        return new Repeated(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.mounts = this.convertValues(source["mounts"], Mount);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Reconciliation {
	    repeated: Repeated[];
	    unlisted: ObservedDevice[];
	    missing: Sight[];
	    covered: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Reconciliation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repeated = this.convertValues(source["repeated"], Repeated);
	        this.unlisted = this.convertValues(source["unlisted"], ObservedDevice);
	        this.missing = this.convertValues(source["missing"], Sight);
	        this.covered = source["covered"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Recorder {
	    sampleNotice?: string;
	    ip: string;
	    vendor: string;
	    online: number;
	    offline: number;
	    disksBad: number;
	    streams: nvrmetrics.Summary;
	    error?: string;
	    notice?: string;
	
	    static createFrom(source: any = {}) {
	        return new Recorder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sampleNotice = source["sampleNotice"];
	        this.ip = source["ip"];
	        this.vendor = source["vendor"];
	        this.online = source["online"];
	        this.offline = source["offline"];
	        this.disksBad = source["disksBad"];
	        this.streams = this.convertValues(source["streams"], nvrmetrics.Summary);
	        this.error = source["error"];
	        this.notice = source["notice"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Segment {
	    groups: Group[];
	    rounds: number;
	    verdict: string;
	    bad: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Segment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.groups = this.convertValues(source["groups"], Group);
	        this.rounds = source["rounds"];
	        this.verdict = source["verdict"];
	        this.bad = source["bad"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Result {
	    reconciliation?: Reconciliation;
	    observations?: ObservedDevice[];
	    verdict: string;
	    tone: string;
	    devices: number;
	    checked: number;
	    online: number;
	    offline: number;
	    disksBad: number;
	    liveMbps: number;
	    configMbps: number;
	    highStreams: number;
	    recorders: Recorder[];
	    segment: Segment;
	    passive: string;
	    findings: string[];
	    actions: string[];
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reconciliation = this.convertValues(source["reconciliation"], Reconciliation);
	        this.observations = this.convertValues(source["observations"], ObservedDevice);
	        this.verdict = source["verdict"];
	        this.tone = source["tone"];
	        this.devices = source["devices"];
	        this.checked = source["checked"];
	        this.online = source["online"];
	        this.offline = source["offline"];
	        this.disksBad = source["disksBad"];
	        this.liveMbps = source["liveMbps"];
	        this.configMbps = source["configMbps"];
	        this.highStreams = source["highStreams"];
	        this.recorders = this.convertValues(source["recorders"], Recorder);
	        this.segment = this.convertValues(source["segment"], Segment);
	        this.passive = source["passive"];
	        this.findings = source["findings"];
	        this.actions = source["actions"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class SentinelConfig {
	    targets: Target[];
	    hours: number;
	    interval: number;
	
	    static createFrom(source: any = {}) {
	        return new SentinelConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = this.convertValues(source["targets"], Target);
	        this.hours = source["hours"];
	        this.interval = source["interval"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TargetStats {
	    ip: string;
	    group: string;
	    Attempts: number;
	    Lost: number;
	    Unknown: number;
	    P95: number;
	
	    static createFrom(source: any = {}) {
	        return new TargetStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.group = source["group"];
	        this.Attempts = source["Attempts"];
	        this.Lost = source["Lost"];
	        this.Unknown = source["Unknown"];
	        this.P95 = source["P95"];
	    }
	}
	export class SentinelView {
	    Site: string;
	    Source: string;
	    Config: SentinelConfig;
	    Running: boolean;
	    Started: number;
	    Ended: number;
	    Rounds: number;
	    Total: number;
	    Stats: TargetStats[];
	    Note: string;
	
	    static createFrom(source: any = {}) {
	        return new SentinelView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Site = source["Site"];
	        this.Source = source["Source"];
	        this.Config = this.convertValues(source["Config"], SentinelConfig);
	        this.Running = source["Running"];
	        this.Started = source["Started"];
	        this.Ended = source["Ended"];
	        this.Rounds = source["Rounds"];
	        this.Total = source["Total"];
	        this.Stats = this.convertValues(source["Stats"], TargetStats);
	        this.Note = source["Note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Status {
	    running: boolean;
	    startedAt: number;
	    stage: string;
	    mode: string;
	    report?: Result;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.startedAt = source["startedAt"];
	        this.stage = source["stage"];
	        this.mode = source["mode"];
	        this.report = this.convertValues(source["report"], Result);
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Survey {
	    candidates?: string[];
	    notes?: string[];
	    recorders: Device[];
	    findings: string[];
	
	    static createFrom(source: any = {}) {
	        return new Survey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.candidates = source["candidates"];
	        this.notes = source["notes"];
	        this.recorders = this.convertValues(source["recorders"], Device);
	        this.findings = source["findings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace wifi {
	
	export class AP {
	    ssid: string;
	    bssid: string;
	    band: string;
	    interface: string;
	    channel: number;
	    rssi: number;
	    quality: number;
	
	    static createFrom(source: any = {}) {
	        return new AP(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ssid = source["ssid"];
	        this.bssid = source["bssid"];
	        this.band = source["band"];
	        this.interface = source["interface"];
	        this.channel = source["channel"];
	        this.rssi = source["rssi"];
	        this.quality = source["quality"];
	    }
	}
	export class Channel {
	    band: string;
	    channel: number;
	    count: number;
	    load: number;
	
	    static createFrom(source: any = {}) {
	        return new Channel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.band = source["band"];
	        this.channel = source["channel"];
	        this.count = source["count"];
	        this.load = source["load"];
	    }
	}
	export class Report {
	    timedOut?: boolean;
	    aps: AP[];
	    channels: Channel[];
	    recommended24: number;
	    recommended5: number;
	    locationDenied: boolean;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timedOut = source["timedOut"];
	        this.aps = this.convertValues(source["aps"], AP);
	        this.channels = this.convertValues(source["channels"], Channel);
	        this.recommended24 = source["recommended24"];
	        this.recommended5 = source["recommended5"];
	        this.locationDenied = source["locationDenied"];
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RoamEvent {
	    at: string;
	    kind: string;
	    ssid: string;
	    bssid: string;
	    previousBSSID: string;
	    quality: number;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new RoamEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.kind = source["kind"];
	        this.ssid = source["ssid"];
	        this.bssid = source["bssid"];
	        this.previousBSSID = source["previousBSSID"];
	        this.quality = source["quality"];
	        this.note = source["note"];
	    }
	}

}

