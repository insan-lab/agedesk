export namespace app {
	
	export class GroupDTO {
	    id: string;
	    name: string;
	    members: string[];
	    keys: number;
	    class: string;
	
	    static createFrom(source: any = {}) {
	        return new GroupDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.members = source["members"];
	        this.keys = source["keys"];
	        this.class = source["class"];
	    }
	}
	export class RecipientDTO {
	    text: string;
	    kind: string;
	    class: string;
	    pq: boolean;
	    plugin?: string;
	    fingerprint?: string;
	    bits?: number;
	    comment?: string;
	    length: number;
	
	    static createFrom(source: any = {}) {
	        return new RecipientDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.kind = source["kind"];
	        this.class = source["class"];
	        this.pq = source["pq"];
	        this.plugin = source["plugin"];
	        this.fingerprint = source["fingerprint"];
	        this.bits = source["bits"];
	        this.comment = source["comment"];
	        this.length = source["length"];
	    }
	}
	export class ContactDTO {
	    id: string;
	    name: string;
	    note?: string;
	    addedMs: number;
	    recipient: RecipientDTO;
	    mine: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ContactDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.note = source["note"];
	        this.addedMs = source["addedMs"];
	        this.recipient = this.convertValues(source["recipient"], RecipientDTO);
	        this.mine = source["mine"];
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
	export class AddressBook {
	    contacts: ContactDTO[];
	    groups: GroupDTO[];
	
	    static createFrom(source: any = {}) {
	        return new AddressBook(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.contacts = this.convertValues(source["contacts"], ContactDTO);
	        this.groups = this.convertValues(source["groups"], GroupDTO);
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
	export class BackupDTO {
	    timeMs: number;
	    kind: string;
	    testedMs: number;
	
	    static createFrom(source: any = {}) {
	        return new BackupDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timeMs = source["timeMs"];
	        this.kind = source["kind"];
	        this.testedMs = source["testedMs"];
	    }
	}
	export class BadgeDTO {
	    short: string;
	    detail: string;
	    pq: string;
	
	    static createFrom(source: any = {}) {
	        return new BadgeDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.short = source["short"];
	        this.detail = source["detail"];
	        this.pq = source["pq"];
	    }
	}
	export class CheckItem {
	    ref: string;
	    kind: string;
	    name?: string;
	    text?: string;
	    class: string;
	    keys: number;
	
	    static createFrom(source: any = {}) {
	        return new CheckItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ref = source["ref"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.text = source["text"];
	        this.class = source["class"];
	        this.keys = source["keys"];
	    }
	}
	
	export class CopyResult {
	    clearsInSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new CopyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clearsInSeconds = source["clearsInSeconds"];
	    }
	}
	export class Countdown {
	    deadlineMs: number;
	    secondsLeft: number;
	
	    static createFrom(source: any = {}) {
	        return new Countdown(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deadlineMs = source["deadlineMs"];
	        this.secondsLeft = source["secondsLeft"];
	    }
	}
	export class Error {
	    kind: string;
	    message: string;
	    next: string;
	    technical?: string;
	    params?: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new Error(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.message = source["message"];
	        this.next = source["next"];
	        this.technical = source["technical"];
	        this.params = source["params"];
	    }
	}
	export class DecryptItem {
	    path: string;
	    name: string;
	    size: number;
	    armor: boolean;
	    passphrase: boolean;
	    workFactor?: number;
	    canExtract: boolean;
	    extract: boolean;
	    output: string;
	    outName: string;
	    renamed: boolean;
	    replaces: boolean;
	    error?: Error;
	
	    static createFrom(source: any = {}) {
	        return new DecryptItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.armor = source["armor"];
	        this.passphrase = source["passphrase"];
	        this.workFactor = source["workFactor"];
	        this.canExtract = source["canExtract"];
	        this.extract = source["extract"];
	        this.output = source["output"];
	        this.outName = source["outName"];
	        this.renamed = source["renamed"];
	        this.replaces = source["replaces"];
	        this.error = this.convertValues(source["error"], Error);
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
	export class DecryptRequest {
	    paths: string[];
	    passphrase: string;
	    outDir: string;
	    extract: boolean;
	    overwrite: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DecryptRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.paths = source["paths"];
	        this.passphrase = source["passphrase"];
	        this.outDir = source["outDir"];
	        this.extract = source["extract"];
	        this.overwrite = source["overwrite"];
	    }
	}
	export class DecryptTextRequest {
	    text: string;
	    passphrase: string;
	
	    static createFrom(source: any = {}) {
	        return new DecryptTextRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.passphrase = source["passphrase"];
	    }
	}
	export class DecryptedText {
	    text: string;
	    chars: number;
	    openedWith?: string;
	    openedClass: string;
	    passphrase: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DecryptedText(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.chars = source["chars"];
	        this.openedWith = source["openedWith"];
	        this.openedClass = source["openedClass"];
	        this.passphrase = source["passphrase"];
	    }
	}
	export class RecipientSel {
	    contacts: string[];
	    groups: string[];
	    keys: string[];
	    includeMyself: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RecipientSel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.contacts = source["contacts"];
	        this.groups = source["groups"];
	        this.keys = source["keys"];
	        this.includeMyself = source["includeMyself"];
	    }
	}
	export class EncryptRequest {
	    paths: string[];
	    recipients: RecipientSel;
	    passphrase: string;
	    workFactor: number;
	    armor: boolean;
	    outDir: string;
	    pack: string;
	    overwrite: boolean;
	    deleteOriginal: boolean;
	    acceptClassic: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EncryptRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.paths = source["paths"];
	        this.recipients = this.convertValues(source["recipients"], RecipientSel);
	        this.passphrase = source["passphrase"];
	        this.workFactor = source["workFactor"];
	        this.armor = source["armor"];
	        this.outDir = source["outDir"];
	        this.pack = source["pack"];
	        this.overwrite = source["overwrite"];
	        this.deleteOriginal = source["deleteOriginal"];
	        this.acceptClassic = source["acceptClassic"];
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
	
	export class FileFilter {
	    name: string;
	    pattern: string;
	
	    static createFrom(source: any = {}) {
	        return new FileFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.pattern = source["pattern"];
	    }
	}
	export class FileDialog {
	    title: string;
	    defaultDir?: string;
	    defaultName?: string;
	    filters?: FileFilter[];
	
	    static createFrom(source: any = {}) {
	        return new FileDialog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.defaultDir = source["defaultDir"];
	        this.defaultName = source["defaultName"];
	        this.filters = this.convertValues(source["filters"], FileFilter);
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
	
	export class SkippedDTO {
	    line: number;
	    kind: string;
	    type?: string;
	
	    static createFrom(source: any = {}) {
	        return new SkippedDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.kind = source["kind"];
	        this.type = source["type"];
	    }
	}
	export class FileImport {
	    added: ContactDTO[];
	    duplicates: string[];
	    skipped: SkippedDTO[];
	    group?: GroupDTO;
	    groupError?: Error;
	
	    static createFrom(source: any = {}) {
	        return new FileImport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = this.convertValues(source["added"], ContactDTO);
	        this.duplicates = source["duplicates"];
	        this.skipped = this.convertValues(source["skipped"], SkippedDTO);
	        this.group = this.convertValues(source["group"], GroupDTO);
	        this.groupError = this.convertValues(source["groupError"], Error);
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
	
	export class HistoryItem {
	    timeMs: number;
	    action: string;
	    name: string;
	    protection: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timeMs = source["timeMs"];
	        this.action = source["action"];
	        this.name = source["name"];
	        this.protection = source["protection"];
	    }
	}
	export class ImportOptions {
	    filePassphrase: string;
	    sshPassphrase: string;
	    sshPublicKeyPath: string;
	    defaultLabel: string;
	    fromBackup: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.filePassphrase = source["filePassphrase"];
	        this.sshPassphrase = source["sshPassphrase"];
	        this.sshPublicKeyPath = source["sshPublicKeyPath"];
	        this.defaultLabel = source["defaultLabel"];
	        this.fromBackup = source["fromBackup"];
	    }
	}
	export class PluginDTO {
	    name: string;
	    path: string;
	    sha256: string;
	    shadowed: string[];
	    trust: string;
	    approvedMs?: number;
	
	    static createFrom(source: any = {}) {
	        return new PluginDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.sha256 = source["sha256"];
	        this.shadowed = source["shadowed"];
	        this.trust = source["trust"];
	        this.approvedMs = source["approvedMs"];
	    }
	}
	export class KeyDTO {
	    id: string;
	    label: string;
	    createdMs: number;
	    type: string;
	    public: string;
	    badge: BadgeDTO;
	    backedUp: boolean;
	    backup?: BackupDTO;
	    sshEncrypted: boolean;
	    sshFingerprint?: string;
	    plugin?: string;
	    unavailable?: string;
	
	    static createFrom(source: any = {}) {
	        return new KeyDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.createdMs = source["createdMs"];
	        this.type = source["type"];
	        this.public = source["public"];
	        this.badge = this.convertValues(source["badge"], BadgeDTO);
	        this.backedUp = source["backedUp"];
	        this.backup = this.convertValues(source["backup"], BackupDTO);
	        this.sshEncrypted = source["sshEncrypted"];
	        this.sshFingerprint = source["sshFingerprint"];
	        this.plugin = source["plugin"];
	        this.unavailable = source["unavailable"];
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
	export class ImportResult {
	    added: KeyDTO[];
	    duplicates: number;
	    plugins: PluginDTO[];
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = this.convertValues(source["added"], KeyDTO);
	        this.duplicates = source["duplicates"];
	        this.plugins = this.convertValues(source["plugins"], PluginDTO);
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
	export class Info {
	    version: string;
	    ageVersion: string;
	    os: string;
	    dataDir: string;
	    network: string;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.ageVersion = source["ageVersion"];
	        this.os = source["os"];
	        this.dataDir = source["dataDir"];
	        this.network = source["network"];
	    }
	}
	export class InspectSizes {
	    header: number;
	    armor: number;
	    overhead: number;
	    minPayload: number;
	    maxPayload: number;
	    minPadding: number;
	    maxPadding: number;
	
	    static createFrom(source: any = {}) {
	        return new InspectSizes(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.header = source["header"];
	        this.armor = source["armor"];
	        this.overhead = source["overhead"];
	        this.minPayload = source["minPayload"];
	        this.maxPayload = source["maxPayload"];
	        this.minPadding = source["minPadding"];
	        this.maxPadding = source["maxPadding"];
	    }
	}
	export class InspectResult {
	    path: string;
	    name: string;
	    dir: string;
	    size: number;
	    version: string;
	    postquantum: string;
	    armor: boolean;
	    stanza_types: string[];
	    sizes: InspectSizes;
	    types: inspect.TypeCount[];
	    passphrase: boolean;
	    workFactor?: number;
	    workFactorTooHigh?: boolean;
	    recipients: number;
	    matches: inspect.Match[];
	    checked: boolean;
	    headerTampered?: boolean;
	    json: string;
	
	    static createFrom(source: any = {}) {
	        return new InspectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.dir = source["dir"];
	        this.size = source["size"];
	        this.version = source["version"];
	        this.postquantum = source["postquantum"];
	        this.armor = source["armor"];
	        this.stanza_types = source["stanza_types"];
	        this.sizes = this.convertValues(source["sizes"], InspectSizes);
	        this.types = this.convertValues(source["types"], inspect.TypeCount);
	        this.passphrase = source["passphrase"];
	        this.workFactor = source["workFactor"];
	        this.workFactorTooHigh = source["workFactorTooHigh"];
	        this.recipients = source["recipients"];
	        this.matches = this.convertValues(source["matches"], inspect.Match);
	        this.checked = source["checked"];
	        this.headerTampered = source["headerTampered"];
	        this.json = source["json"];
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
	
	
	export class MixDTO {
	    class: string;
	    pq: number[];
	    classic: number[];
	    unknown: number[];
	    error?: Error;
	
	    static createFrom(source: any = {}) {
	        return new MixDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.class = source["class"];
	        this.pq = source["pq"];
	        this.classic = source["classic"];
	        this.unknown = source["unknown"];
	        this.error = this.convertValues(source["error"], Error);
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
	export class QRImage {
	    dataUrl: string;
	    modules: number;
	    version: number;
	    level: string;
	    dense: boolean;
	
	    static createFrom(source: any = {}) {
	        return new QRImage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dataUrl = source["dataUrl"];
	        this.modules = source["modules"];
	        this.version = source["version"];
	        this.level = source["level"];
	        this.dense = source["dense"];
	    }
	}
	export class PaperBackup {
	    label: string;
	    type: string;
	    badge: BadgeDTO;
	    createdMs: number;
	    public: string;
	    qr: QRImage;
	    keyImage: string;
	
	    static createFrom(source: any = {}) {
	        return new PaperBackup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.type = source["type"];
	        this.badge = this.convertValues(source["badge"], BadgeDTO);
	        this.createdMs = source["createdMs"];
	        this.public = source["public"];
	        this.qr = this.convertValues(source["qr"], QRImage);
	        this.keyImage = source["keyImage"];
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
	export class PathInfo {
	    path: string;
	    name: string;
	    isDir: boolean;
	    isAge: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new PathInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.isDir = source["isDir"];
	        this.isAge = source["isAge"];
	        this.error = source["error"];
	    }
	}
	export class PlanItem {
	    path: string;
	    name: string;
	    isDir: boolean;
	    size: number;
	    files?: number;
	    output: string;
	    outName: string;
	    renamed: boolean;
	    replaces: boolean;
	    error?: Error;
	
	    static createFrom(source: any = {}) {
	        return new PlanItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	        this.files = source["files"];
	        this.output = source["output"];
	        this.outName = source["outName"];
	        this.renamed = source["renamed"];
	        this.replaces = source["replaces"];
	        this.error = this.convertValues(source["error"], Error);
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
	
	export class Policy {
	    vaultWords: number;
	    backupWords: number;
	    fileWords: number;
	    minScore: number;
	
	    static createFrom(source: any = {}) {
	        return new Policy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.vaultWords = source["vaultWords"];
	        this.backupWords = source["backupWords"];
	        this.fileWords = source["fileWords"];
	        this.minScore = source["minScore"];
	    }
	}
	export class Preview {
	    kind: string;
	    name: string;
	    size: number;
	    text?: string;
	    dataUrl?: string;
	    mime?: string;
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.text = source["text"];
	        this.dataUrl = source["dataUrl"];
	        this.mime = source["mime"];
	    }
	}
	export class PromptAnswer {
	    value: string;
	    yes: boolean;
	    cancel: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PromptAnswer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.value = source["value"];
	        this.yes = source["yes"];
	        this.cancel = source["cancel"];
	    }
	}
	
	export class RecipientCheck {
	    valid: boolean;
	    recipient?: RecipientDTO;
	    existingName?: string;
	    mine: boolean;
	    error?: Error;
	
	    static createFrom(source: any = {}) {
	        return new RecipientCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.valid = source["valid"];
	        this.recipient = this.convertValues(source["recipient"], RecipientDTO);
	        this.existingName = source["existingName"];
	        this.mine = source["mine"];
	        this.error = this.convertValues(source["error"], Error);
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
	
	export class RecipientLine {
	    line: number;
	    text?: string;
	    kind?: string;
	    class?: string;
	    label?: string;
	    error?: Error;
	
	    static createFrom(source: any = {}) {
	        return new RecipientLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.text = source["text"];
	        this.kind = source["kind"];
	        this.class = source["class"];
	        this.label = source["label"];
	        this.error = this.convertValues(source["error"], Error);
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
	
	export class RecipientsCheck {
	    keys: number;
	    class: string;
	    items: CheckItem[];
	    offenders: string[];
	    tags: number;
	    plugins: PluginDTO[];
	    needsClassicConfirm: boolean;
	    error?: Error;
	
	    static createFrom(source: any = {}) {
	        return new RecipientsCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.keys = source["keys"];
	        this.class = source["class"];
	        this.items = this.convertValues(source["items"], CheckItem);
	        this.offenders = source["offenders"];
	        this.tags = source["tags"];
	        this.plugins = this.convertValues(source["plugins"], PluginDTO);
	        this.needsClassicConfirm = source["needsClassicConfirm"];
	        this.error = this.convertValues(source["error"], Error);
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
	export class RecipientsFile {
	    keys: string[];
	    skipped: number;
	
	    static createFrom(source: any = {}) {
	        return new RecipientsFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.keys = source["keys"];
	        this.skipped = source["skipped"];
	    }
	}
	export class RecipientsReport {
	    lines: RecipientLine[];
	    keys: number;
	    class: string;
	    error?: Error;
	
	    static createFrom(source: any = {}) {
	        return new RecipientsReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = this.convertValues(source["lines"], RecipientLine);
	        this.keys = source["keys"];
	        this.class = source["class"];
	        this.error = this.convertValues(source["error"], Error);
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
	export class Reveal {
	    keyImage: string;
	    seconds: number;
	    length: number;
	    captureBlocked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Reveal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.keyImage = source["keyImage"];
	        this.seconds = source["seconds"];
	        this.length = source["length"];
	        this.captureBlocked = source["captureBlocked"];
	    }
	}
	export class SOPSInfo {
	    path: string;
	    fromEnv: boolean;
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SOPSInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.fromEnv = source["fromEnv"];
	        this.exists = source["exists"];
	    }
	}
	export class SOPSResult {
	    path: string;
	    added: string[];
	    skipped: string[];
	
	    static createFrom(source: any = {}) {
	        return new SOPSResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.added = source["added"];
	        this.skipped = source["skipped"];
	    }
	}
	export class SetupState {
	    publicShared: boolean;
	    dismissed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SetupState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.publicShared = source["publicShared"];
	        this.dismissed = source["dismissed"];
	    }
	}
	export class Settings {
	    theme: string;
	    language: string;
	    mode: string;
	    autoLockMinutes: number;
	    clipboardClearSeconds: number;
	    privateOutput: boolean;
	    pqPolicy: string;
	    armorFiles: boolean;
	    setup: SetupState;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.language = source["language"];
	        this.mode = source["mode"];
	        this.autoLockMinutes = source["autoLockMinutes"];
	        this.clipboardClearSeconds = source["clipboardClearSeconds"];
	        this.privateOutput = source["privateOutput"];
	        this.pqPolicy = source["pqPolicy"];
	        this.armorFiles = source["armorFiles"];
	        this.setup = this.convertValues(source["setup"], SetupState);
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
	
	
	export class StrengthDTO {
	    bits: number;
	    score: number;
	    feedback: string[];
	    ok: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StrengthDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bits = source["bits"];
	        this.score = source["score"];
	        this.feedback = source["feedback"];
	        this.ok = source["ok"];
	    }
	}
	export class TextRequest {
	    text: string;
	    recipients: RecipientSel;
	    passphrase: string;
	    workFactor: number;
	    acceptClassic: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TextRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.recipients = this.convertValues(source["recipients"], RecipientSel);
	        this.passphrase = source["passphrase"];
	        this.workFactor = source["workFactor"];
	        this.acceptClassic = source["acceptClassic"];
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
	export class TextResult {
	    armored: string;
	    chars: number;
	    keys: number;
	
	    static createFrom(source: any = {}) {
	        return new TextResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.armored = source["armored"];
	        this.chars = source["chars"];
	        this.keys = source["keys"];
	    }
	}
	export class VaultStatus {
	    exists: boolean;
	    unlocked: boolean;
	    keyCount: number;
	    autoLockMinutes: number;
	    countdown: Countdown;
	    workFactor?: number;
	    historyEnabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new VaultStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exists = source["exists"];
	        this.unlocked = source["unlocked"];
	        this.keyCount = source["keyCount"];
	        this.autoLockMinutes = source["autoLockMinutes"];
	        this.countdown = this.convertValues(source["countdown"], Countdown);
	        this.workFactor = source["workFactor"];
	        this.historyEnabled = source["historyEnabled"];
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

export namespace inspect {
	
	export class Match {
	    index: number;
	    label: string;
	    confidence: string;
	    stanza: number;
	
	    static createFrom(source: any = {}) {
	        return new Match(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.label = source["label"];
	        this.confidence = source["confidence"];
	        this.stanza = source["stanza"];
	    }
	}
	export class TypeCount {
	    type: string;
	    count: number;
	    postquantum: string;
	    algorithm?: string;
	    linkable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TypeCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.count = source["count"];
	        this.postquantum = source["postquantum"];
	        this.algorithm = source["algorithm"];
	        this.linkable = source["linkable"];
	    }
	}

}

