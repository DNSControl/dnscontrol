package js

import (
	_ "embed" // Used to embed fetch.js in the binary.
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/grafana/sobek"
)

//go:embed fetch.js
var fetchJs string

// defineFetch adds fetch(), Headers, Request and Response to the runtime.
func defineFetch(vm *sobek.Runtime, loop *eventLoop) error {
	if err := vm.Set("_fetchExecute", func(call sobek.FunctionCall) sobek.Value {
		return fetchExecute(vm, loop, call)
	}); err != nil {
		return err
	}
	// Run fetch.js in its own function scope, so its declarations cannot
	// clash with the user's, and publish only the public names.
	_, err := vm.RunScript("fetch.js", "(function () {\n"+fetchJs+`
globalThis.fetch = fetch;
globalThis.Headers = Headers;
globalThis.Request = Request;
globalThis.Response = Response;
})();`)
	return err
}

// fetchResult is what the HTTP request produced. It is filled in on a
// separate goroutine and converted to JavaScript values on the loop.
type fetchResult struct {
	err        error
	status     int
	statusText string
	headers    http.Header
	body       string
}

// fetchExecute implements _fetchExecute(method, url, headers, body). It
// starts the request on a new goroutine and returns a Promise for
// {status, statusText, headers: {name: [values]}, body}.
func fetchExecute(vm *sobek.Runtime, loop *eventLoop, call sobek.FunctionCall) sobek.Value {
	method := call.Argument(0).String()
	url := call.Argument(1).String()

	headers := map[string]string{}
	if obj := call.Argument(2).ToObject(vm); obj != nil {
		for _, k := range obj.Keys() {
			v := obj.Get(k)
			if v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
				headers[k] = v.String()
			}
		}
	}

	var body io.Reader
	if b := call.Argument(3); sobek.IsString(b) {
		body = strings.NewReader(b.String())
	}

	promise, resolve, reject := vm.NewPromise()
	finish := loop.startAsync()

	go func() {
		res := doFetch(method, url, headers, body)
		finish(func() error {
			if res.err != nil {
				errorCtor, _ := sobek.AssertConstructor(vm.Get("Error"))
				e, err := errorCtor(nil, vm.ToValue(res.err.Error()))
				if err != nil {
					return err
				}
				return reject(e)
			}
			hdrs := vm.NewObject()
			for k, vs := range res.headers {
				vals := make([]any, len(vs))
				for i, v := range vs {
					vals[i] = v
				}
				if err := hdrs.Set(k, vm.NewArray(vals...)); err != nil {
					return err
				}
			}
			raw := vm.NewObject()
			for k, v := range map[string]any{
				"status":     res.status,
				"statusText": res.statusText,
				"headers":    hdrs,
				"body":       res.body,
			} {
				if err := raw.Set(k, v); err != nil {
					return err
				}
			}
			return resolve(raw)
		})
	}()

	return vm.ToValue(promise)
}

func doFetch(method, url string, headers map[string]string, body io.Reader) fetchResult {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return fetchResult{err: err}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fetchResult{err: err}
	}
	defer res.Body.Close()
	d, err := io.ReadAll(res.Body)
	if err != nil {
		return fetchResult{err: fmt.Errorf("reading response from %s: %w", url, err)}
	}
	return fetchResult{
		status:     res.StatusCode,
		statusText: res.Status,
		headers:    res.Header,
		body:       string(d),
	}
}
