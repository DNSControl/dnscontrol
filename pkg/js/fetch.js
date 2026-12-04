// fetch() for dnsconfig.js, enabled by --allow-fetch.
//
// This mirrors the API of github.com/xddxdd/ottoext/fetch, which DNSControl
// used before moving to the sobek JavaScript engine, including its quirks:
// "ok" and "type" are set before the response arrives (so ok is always true
// and type is undefined), statusText is Go's res.Status (e.g. "200 OK"),
// bodyUsed is always true, and only the first value of each request header
// is sent. The HTTP request is made by _fetchExecute, which is written in Go.

class Headers {
    constructor(init) {
        this._headers = {};
        if (init instanceof Headers) {
            init = init._headers;
        }
        if (typeof init === "object" && init !== null) {
            for (const k in init) {
                let v = init[k];
                if (!Array.isArray(v)) {
                    v = [v];
                }
                v.forEach((e) => this.append(k, e));
            }
        }
    }

    append(name, value) {
        const n = Headers.normaliseName(name);
        if (!Object.prototype.hasOwnProperty.call(this._headers, n)) {
            this._headers[n] = [];
        }
        this._headers[n].push(value);
    }

    delete(name) {
        delete this._headers[Headers.normaliseName(name)];
    }

    get(name) {
        const n = Headers.normaliseName(name);
        if (this._headers[n]) {
            return this._headers[n][0];
        }
    }

    getAll(name) {
        return this._headers[Headers.normaliseName(name)] || [];
    }

    has(name) {
        return Array.isArray(this._headers[Headers.normaliseName(name)]);
    }

    set(name, value) {
        this._headers[Headers.normaliseName(name)] = [value];
    }

    static normaliseName(name) {
        return name.toLowerCase();
    }
}

class Request {
    constructor(input, { method, headers, redirect, body } = {}) {
        this.method = "GET";
        this.headers = new Headers({});
        this.redirect = "manual";
        this.body = null;

        if (input instanceof Request) {
            this.url = input.url;
            this.method = input.method;
            this.headers = new Headers(input.headers);
            this.redirect = input.redirect;
        } else {
            this.url = input;
        }
        if (method) {
            this.method = method;
        }
        if (headers) {
            this.headers = new Headers(headers);
        }
        if (redirect) {
            this.redirect = redirect;
        }
        if (body) {
            this.body = body;
        }
    }
}

class Response {
    constructor(body, { status = 200, statusText = "OK", headers = {} } = {}) {
        this.bodyUsed = true;
        this._body = null;
        this.headers = new Headers(headers);
        this.ok = status >= 200 && status < 300;
        this.status = status;
        this.statusText = statusText;
        this.type = this.headers.get("content-type");
    }

    text() {
        return new Promise((resolve) => resolve(this._body));
    }

    json() {
        return this.text().then((d) => JSON.parse(d));
    }
}

function fetch(input, init) {
    const req = new Request(input, init);
    const reqHeaders = {};
    for (const k in req.headers._headers) {
        reqHeaders[k] = req.headers.get(k);
    }
    const body = typeof req.body === "string" ? req.body : null;
    return _fetchExecute(
        String(req.method),
        String(req.url),
        reqHeaders,
        body
    ).then((raw) => {
        const res = new Response();
        res.status = raw.status;
        res.statusText = raw.statusText;
        for (const k in raw.headers) {
            raw.headers[k].forEach((v) => res.headers.append(k, v));
        }
        res._body = raw.body;
        return res;
    });
}
