export namespace config {
	
	export class Config {
	    outputDir: string;
	    concurrency: number;
	    scrapeRps: number;
	    downloadRps: number;
	    authMode: string;
	    sessionCookie: string;
	    writeSidecar: boolean;
	    downloadVideos: boolean;
	    organizeByBoard: boolean;
	    searchLimit: number;
	    oauthClientId: string;
	    oauthClientSecret: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputDir = source["outputDir"];
	        this.concurrency = source["concurrency"];
	        this.scrapeRps = source["scrapeRps"];
	        this.downloadRps = source["downloadRps"];
	        this.authMode = source["authMode"];
	        this.sessionCookie = source["sessionCookie"];
	        this.writeSidecar = source["writeSidecar"];
	        this.downloadVideos = source["downloadVideos"];
	        this.organizeByBoard = source["organizeByBoard"];
	        this.searchLimit = source["searchLimit"];
	        this.oauthClientId = source["oauthClientId"];
	        this.oauthClientSecret = source["oauthClientSecret"];
	    }
	}

}

export namespace downloader {
	
	export class JobSnapshot {
	    id: string;
	    label: string;
	    input: string;
	    status: string;
	    total: number;
	    completed: number;
	    skipped: number;
	    failed: number;
	    bytes: number;
	    error: string;
	    speedBps: number;
	    elapsedMs: number;
	
	    static createFrom(source: any = {}) {
	        return new JobSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.input = source["input"];
	        this.status = source["status"];
	        this.total = source["total"];
	        this.completed = source["completed"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.bytes = source["bytes"];
	        this.error = source["error"];
	        this.speedBps = source["speedBps"];
	        this.elapsedMs = source["elapsedMs"];
	    }
	}

}

export namespace pinterest {
	
	export class Board {
	    id: string;
	    name: string;
	    slug: string;
	    url: string;
	    owner: string;
	    pinCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Board(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.slug = source["slug"];
	        this.url = source["url"];
	        this.owner = source["owner"];
	        this.pinCount = source["pinCount"];
	    }
	}
	export class Target {
	    kind: string;
	    username: string;
	    boardSlug: string;
	    pinId: string;
	    query: string;
	    raw: string;
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new Target(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.username = source["username"];
	        this.boardSlug = source["boardSlug"];
	        this.pinId = source["pinId"];
	        this.query = source["query"];
	        this.raw = source["raw"];
	        this.label = source["label"];
	    }
	}

}

