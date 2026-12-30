export namespace importer {
	
	export class Format {
	    id: string;
	    name: string;
	    extensions: string[];
	    folder: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Format(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.extensions = source["extensions"];
	        this.folder = source["folder"];
	    }
	}

}

export namespace main {
	
	export class BackupStatus {
	    ok: boolean;
	    time: string;
	    path: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new BackupStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.time = source["time"];
	        this.path = source["path"];
	        this.error = source["error"];
	    }
	}
	export class BackupInfo {
	    folder: string;
	    defaultFolder: string;
	    sameDrive: boolean;
	    count: number;
	    last: BackupStatus;
	
	    static createFrom(source: any = {}) {
	        return new BackupInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.folder = source["folder"];
	        this.defaultFolder = source["defaultFolder"];
	        this.sameDrive = source["sameDrive"];
	        this.count = source["count"];
	        this.last = this.convertValues(source["last"], BackupStatus);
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
	
	export class BookInfo {
	    path: string;
	    name: string;
	    meta: store.Meta;
	    tree: store.Node[];
	    closed: number[];
	
	    static createFrom(source: any = {}) {
	        return new BookInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.meta = this.convertValues(source["meta"], store.Meta);
	        this.tree = this.convertValues(source["tree"], store.Node);
	        this.closed = source["closed"];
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
	export class BookOptionsInfo {
	    title: string;
	    own: Record<string, any>;
	    app: Record<string, any>;
	    names: string[];
	
	    static createFrom(source: any = {}) {
	        return new BookOptionsInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.own = source["own"];
	        this.app = source["app"];
	        this.names = source["names"];
	    }
	}
	export class Dictionary {
	    code: string;
	    name: string;
	    size: number;
	    licence: string;
	    licenceUrl: string;
	    note: string;
	    builtIn: boolean;
	    installed: boolean;
	    update: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Dictionary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.licence = source["licence"];
	        this.licenceUrl = source["licenceUrl"];
	        this.note = source["note"];
	        this.builtIn = source["builtIn"];
	        this.installed = source["installed"];
	        this.update = source["update"];
	    }
	}
	export class EpubSettings {
	    language: string;
	    publisher: string;
	    isbn: string;
	    cover: string;
	    contents: boolean;
	    footnotes: string;
	
	    static createFrom(source: any = {}) {
	        return new EpubSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.publisher = source["publisher"];
	        this.isbn = source["isbn"];
	        this.cover = source["cover"];
	        this.contents = source["contents"];
	        this.footnotes = source["footnotes"];
	    }
	}
	export class EpubInfo {
	    settings: EpubSettings;
	    title: string;
	    author: string;
	    chapters: number;
	    footnotes: number;
	    frontPages: string[];
	    backPages: string[];
	
	    static createFrom(source: any = {}) {
	        return new EpubInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settings = this.convertValues(source["settings"], EpubSettings);
	        this.title = source["title"];
	        this.author = source["author"];
	        this.chapters = source["chapters"];
	        this.footnotes = source["footnotes"];
	        this.frontPages = source["frontPages"];
	        this.backPages = source["backPages"];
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
	
	export class ExportResult {
	    path: string;
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.notes = source["notes"];
	    }
	}
	export class FontsInfo {
	    styles: store.TextStyle[];
	    fonts: store.Font[];
	
	    static createFrom(source: any = {}) {
	        return new FontsInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.styles = this.convertValues(source["styles"], store.TextStyle);
	        this.fonts = this.convertValues(source["fonts"], store.Font);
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
	export class ImportPreview {
	    path: string;
	    name: string;
	    title: string;
	    author: string;
	    indexFiles: string[];
	    index: string;
	    parts: number;
	    chapters: number;
	    scenes: number;
	    words: number;
	    images: number;
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.title = source["title"];
	        this.author = source["author"];
	        this.indexFiles = source["indexFiles"];
	        this.index = source["index"];
	        this.parts = source["parts"];
	        this.chapters = source["chapters"];
	        this.scenes = source["scenes"];
	        this.words = source["words"];
	        this.images = source["images"];
	        this.notes = source["notes"];
	    }
	}
	export class SavedStyles {
	    styles: store.TextStyle[];
	    changed: number[];
	
	    static createFrom(source: any = {}) {
	        return new SavedStyles(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.styles = this.convertValues(source["styles"], store.TextStyle);
	        this.changed = source["changed"];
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
	export class SpellingWords {
	    personal: string[];
	    book: string[];
	
	    static createFrom(source: any = {}) {
	        return new SpellingWords(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.personal = source["personal"];
	        this.book = source["book"];
	    }
	}

}

export namespace recent {
	
	export class Entry {
	    path: string;
	    title: string;
	    // Go type: time
	    opened: any;
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.title = source["title"];
	        this.opened = this.convertValues(source["opened"], null);
	        this.exists = source["exists"];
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

export namespace store {
	
	export class Font {
	    id: number;
	    name: string;
	    mime: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Font(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.mime = source["mime"];
	        this.size = source["size"];
	    }
	}
	export class Meta {
	    title: string;
	    author: string;
	
	    static createFrom(source: any = {}) {
	        return new Meta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.author = source["author"];
	    }
	}
	export class Node {
	    id: number;
	    parentId: number;
	    kind: string;
	    title: string;
	    position: number;
	    words: number;
	    body?: string;
	    children: Node[];
	
	    static createFrom(source: any = {}) {
	        return new Node(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.parentId = source["parentId"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.position = source["position"];
	        this.words = source["words"];
	        this.body = source["body"];
	        this.children = this.convertValues(source["children"], Node);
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
	export class Revision {
	    id: number;
	    nodeId: number;
	    body?: string;
	    words: number;
	    note: string;
	    created: string;
	
	    static createFrom(source: any = {}) {
	        return new Revision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.nodeId = source["nodeId"];
	        this.body = source["body"];
	        this.words = source["words"];
	        this.note = source["note"];
	        this.created = source["created"];
	    }
	}
	export class TextStyle {
	    class: string;
	    name: string;
	    fontId: number;
	
	    static createFrom(source: any = {}) {
	        return new TextStyle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.class = source["class"];
	        this.name = source["name"];
	        this.fontId = source["fontId"];
	    }
	}

}

