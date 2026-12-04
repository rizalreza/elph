export namespace main {
	
	export class ConnectResult {
	    sessionId?: string;
	    needsPrompt: boolean;
	    host?: string;
	    port?: number;
	    fingerprints?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ConnectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.needsPrompt = source["needsPrompt"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.fingerprints = source["fingerprints"];
	    }
	}
	export class VaultStatus {
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new VaultStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exists = source["exists"];
	    }
	}

}

export namespace session {
	
	export class LiveStats {
	    cpuPercent: number;
	    memUsedKB: number;
	    memTotalKB: number;
	    diskUsedKB: number;
	    diskTotalKB: number;
	    load: string;
	    uptime: string;
	    rxBytes: number;
	    txBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new LiveStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cpuPercent = source["cpuPercent"];
	        this.memUsedKB = source["memUsedKB"];
	        this.memTotalKB = source["memTotalKB"];
	        this.diskUsedKB = source["diskUsedKB"];
	        this.diskTotalKB = source["diskTotalKB"];
	        this.load = source["load"];
	        this.uptime = source["uptime"];
	        this.rxBytes = source["rxBytes"];
	        this.txBytes = source["txBytes"];
	    }
	}
	export class ServerInfo {
	    hostname: string;
	    os: string;
	    kernel: string;
	    arch: string;
	    cpuModel: string;
	    cpuCores: string;
	    uptime: string;
	    load: string;
	    ip: string;
	    memTotalKB: number;
	    diskTotalKB: number;
	    diskUsedKB: number;
	
	    static createFrom(source: any = {}) {
	        return new ServerInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostname = source["hostname"];
	        this.os = source["os"];
	        this.kernel = source["kernel"];
	        this.arch = source["arch"];
	        this.cpuModel = source["cpuModel"];
	        this.cpuCores = source["cpuCores"];
	        this.uptime = source["uptime"];
	        this.load = source["load"];
	        this.ip = source["ip"];
	        this.memTotalKB = source["memTotalKB"];
	        this.diskTotalKB = source["diskTotalKB"];
	        this.diskUsedKB = source["diskUsedKB"];
	    }
	}

}

export namespace vault {
	
	export class VMEntry {
	    id: string;
	    name: string;
	    host: string;
	    port: number;
	    username: string;
	    authMethod: string;
	    password?: string;
	    keyPath?: string;
	    group?: string;
	
	    static createFrom(source: any = {}) {
	        return new VMEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.authMethod = source["authMethod"];
	        this.password = source["password"];
	        this.keyPath = source["keyPath"];
	        this.group = source["group"];
	    }
	}

}

