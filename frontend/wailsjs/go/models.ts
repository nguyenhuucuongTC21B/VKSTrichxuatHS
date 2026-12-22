export namespace docgen {
	
	export class VarInfo {
	    name: string;
	    count: number;
	    context: string;
	
	    static createFrom(source: any = {}) {
	        return new VarInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	        this.context = source["context"];
	    }
	}

}

export namespace docx {
	
	export class PreviewCell {
	    paras: PreviewPara[];
	    span: number;
	    vMerge: string;
	
	    static createFrom(source: any = {}) {
	        return new PreviewCell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.paras = this.convertValues(source["paras"], PreviewPara);
	        this.span = source["span"];
	        this.vMerge = source["vMerge"];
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
	export class PreviewPara {
	    text: string;
	    align: string;
	    bold: boolean;
	    italic: boolean;
	    size: number;
	    font: string;
	    indent: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewPara(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.align = source["align"];
	        this.bold = source["bold"];
	        this.italic = source["italic"];
	        this.size = source["size"];
	        this.font = source["font"];
	        this.indent = source["indent"];
	    }
	}
	export class PreviewBlock {
	    type: string;
	    para?: PreviewPara;
	    rows?: PreviewCell[][];
	
	    static createFrom(source: any = {}) {
	        return new PreviewBlock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.para = this.convertValues(source["para"], PreviewPara);
	        this.rows = this.convertValues(source["rows"], PreviewCell);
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
	
	export class PreviewDoc {
	    blocks: PreviewBlock[];
	    pageW: number;
	    pageH: number;
	    marginT: number;
	    marginR: number;
	    marginB: number;
	    marginL: number;
	    numPH: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewDoc(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.blocks = this.convertValues(source["blocks"], PreviewBlock);
	        this.pageW = source["pageW"];
	        this.pageH = source["pageH"];
	        this.marginT = source["marginT"];
	        this.marginR = source["marginR"];
	        this.marginB = source["marginB"];
	        this.marginL = source["marginL"];
	        this.numPH = source["numPH"];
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

export namespace extractor {
	
	export class Field {
	    name: string;
	    key: string;
	    description: string;
	    required: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Field(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.key = source["key"];
	        this.description = source["description"];
	        this.required = source["required"];
	    }
	}
	export class RowResult {
	    file: string;
	    path: string;
	    data: Record<string, string>;
	    raw: string;
	    err: string;
	
	    static createFrom(source: any = {}) {
	        return new RowResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.path = source["path"];
	        this.data = source["data"];
	        this.raw = source["raw"];
	        this.err = source["err"];
	    }
	}

}

export namespace main {
	
	export class ModelStatus {
	    libsEmbedded: boolean;
	    libsDir: string;
	    libsMessage: string;
	    modelPath: string;
	    modelFound: boolean;
	    loaded: boolean;
	    loading: boolean;
	    message: string;
	    nCtx: number;
	    nThreads: number;
	    gpuLayers: number;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.libsEmbedded = source["libsEmbedded"];
	        this.libsDir = source["libsDir"];
	        this.libsMessage = source["libsMessage"];
	        this.modelPath = source["modelPath"];
	        this.modelFound = source["modelFound"];
	        this.loaded = source["loaded"];
	        this.loading = source["loading"];
	        this.message = source["message"];
	        this.nCtx = source["nCtx"];
	        this.nThreads = source["nThreads"];
	        this.gpuLayers = source["gpuLayers"];
	        this.version = source["version"];
	    }
	}
	export class PdfMeta {
	    path: string;
	    name: string;
	    numPages: number;
	    textLen: number;
	    isScanned: boolean;
	    err: string;
	
	    static createFrom(source: any = {}) {
	        return new PdfMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.numPages = source["numPages"];
	        this.textLen = source["textLen"];
	        this.isScanned = source["isScanned"];
	        this.err = source["err"];
	    }
	}
	export class TemplateInfo {
	    path: string;
	    name: string;
	    vars: docgen.VarInfo[];
	
	    static createFrom(source: any = {}) {
	        return new TemplateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.vars = this.convertValues(source["vars"], docgen.VarInfo);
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

