export namespace main {
	
	export class InputView {
	    ok: boolean;
	    name: string;
	    raw: string;
	
	    static createFrom(source: any = {}) {
	        return new InputView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.name = source["name"];
	        this.raw = source["raw"];
	    }
	}
	export class LevelView {
	    ok: boolean;
	    percent: number;
	
	    static createFrom(source: any = {}) {
	        return new LevelView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.percent = source["percent"];
	    }
	}
	export class ListenView {
	    reason: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new ListenView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reason = source["reason"];
	        this.error = source["error"];
	    }
	}
	export class MonitorView {
	    index: number;
	    id: string;
	    description: string;
	    primary: boolean;
	    input: InputView;
	    brightness: LevelView;
	    contrast: LevelView;
	    labels: Record<string, string>;
	    recent: string[];
	
	    static createFrom(source: any = {}) {
	        return new MonitorView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.id = source["id"];
	        this.description = source["description"];
	        this.primary = source["primary"];
	        this.input = this.convertValues(source["input"], InputView);
	        this.brightness = this.convertValues(source["brightness"], LevelView);
	        this.contrast = this.convertValues(source["contrast"], LevelView);
	        this.labels = source["labels"];
	        this.recent = source["recent"];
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
	export class UpdateView {
	    available: boolean;
	    current: string;
	    latest: string;
	    url: string;
	    state: string;
	    step: string;
	    reason: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.url = source["url"];
	        this.state = source["state"];
	        this.step = source["step"];
	        this.reason = source["reason"];
	        this.error = source["error"];
	    }
	}

}

export namespace settings {
	
	export class Monitor {
	    labels?: Record<string, string>;
	    recent?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Monitor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.labels = source["labels"];
	        this.recent = source["recent"];
	    }
	}
	export class Settings {
	    skipSwitchConfirm: boolean;
	    disableUpdateCheck?: boolean;
	    lastUpdateCheck?: string;
	    monitors?: Record<string, Monitor>;
	    slotInputs?: Record<number, string>;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skipSwitchConfirm = source["skipSwitchConfirm"];
	        this.disableUpdateCheck = source["disableUpdateCheck"];
	        this.lastUpdateCheck = source["lastUpdateCheck"];
	        this.monitors = this.convertValues(source["monitors"], Monitor, true);
	        this.slotInputs = source["slotInputs"];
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

