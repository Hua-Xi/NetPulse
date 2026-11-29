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

export namespace envcheck {
	
	export class Adapter {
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
	export class Report {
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

export namespace session {
	
	export class Session {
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

export namespace storage {
	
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

}

