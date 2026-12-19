package js

import (
	"bytes"
	_ "embed" // Used to embed helpers.js in the binary.
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/rfc4183"
	"github.com/DNSControl/dnscontrol/v5/pkg/transform"
	"github.com/grafana/sobek"
)

//go:embed helpers.js
var helpersJsStatic string
var helpersJsFileName = "pkg/js/helpers.js"

// underscore.js has always been available to dnsconfig.js as "_".
// helpers.js does not use it. It is deprecated; see
// https://github.com/DNSControl/dnscontrol/issues/5142
//
//go:embed underscore-min.js
var underscoreJs string

// warningWriter is where engine deprecation warnings go. It is stderr, not
// the printer (stdout), so that "print-ir > ir.json" still writes JSON.
var warningWriter io.Writer = os.Stderr

// underscoreWarning is printed (once per run) when a config uses "_".
const underscoreWarning = "WARNING: dnsconfig.js uses _ (underscore.js), which is deprecated and will be removed in a release on or after 2028-11-29. " +
	"Use plain JavaScript instead; see https://docs.dnscontrol.org/advanced-features/code-tricks\n"

// deprecateUnderscore replaces the global "_" with a Proxy for it that
// calls warn the first time "_" is used: a property is read (as in
// _.each), or "_" is called (as in _(list)). typeof _ does not count.
const deprecateUnderscore = `(function (warn) {
    var real = globalThis._;
    var warned = false;
    function use() {
        if (!warned) {
            warned = true;
            warn();
        }
    }
    globalThis._ = new Proxy(real, {
        get: function (target, key, receiver) {
            use();
            return Reflect.get(target, key, receiver);
        },
        apply: function (target, self, args) {
            use();
            return Reflect.apply(target, self, args);
        },
        construct: function (target, args, newTarget) {
            use();
            return Reflect.construct(target, args, newTarget);
        },
    });
})`

// currentDirectory is the current directory as used by require().
// This is used to emulate nodejs-style require() directory handling.
// If require("a/b/c.js") is called, any require() statement in c.js
// needs to be accessed relative to "a/b".  Therefore we
// track the currentDirectory (which is the current directory as
// far as require() is concerned, not the actual os.Getwd().
var currentDirectory string

// configDirectory is the absolute path of the directory that holds the
// main configuration file. require() and require_glob() may only read
// files inside it or inside the working directory.
var configDirectory string

// EnableFetch sets whether to enable fetch() in JS execution environment.
var EnableFetch bool = false

// ExecuteJavaScript accepts a javascript file and runs it, returning the resulting dnsConfig.
func ExecuteJavaScript(file string, devMode bool, variables map[string]string) (*models.DNSConfig, error) {
	script, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}

	// Record the directory path leading up to this file.
	currentDirectory = filepath.Dir(file)
	configDirectory, err = filepath.Abs(currentDirectory)
	if err != nil {
		return nil, err
	}

	return executeJavascript(filepath.Base(file), script, devMode, variables)
}

// ExecuteJavascriptString accepts a string containing javascript and runs it, returning the resulting dnsConfig.
func ExecuteJavascriptString(script []byte, devMode bool, variables map[string]string) (*models.DNSConfig, error) {
	return executeJavascript("dnsconfig.js", script, devMode, variables)
}

// jsRuntime holds the JavaScript runtime that the Go builtins act on.
type jsRuntime struct {
	vm *sobek.Runtime

	// sources holds the lines of each script run, by name, for filePos.
	sources map[string][]string
}

// run runs src as a script named name.
func (r *jsRuntime) run(name, src string) (sobek.Value, error) {
	r.sources[name] = strings.Split(src, "\n")
	return r.vm.RunScript(name, src)
}

// executeJavascript runs script, naming it name in error messages.
func executeJavascript(name string, script []byte, devMode bool, variables map[string]string) (_ *models.DNSConfig, err error) {
	defer func() {
		if err != nil {
			err = cleanJSError(err)
		}
	}()

	vm := sobek.New()
	r := &jsRuntime{vm: vm, sources: map[string][]string{}}
	l := newEventLoop(vm)
	defer l.Close()

	if err := l.defineTimers(); err != nil {
		return nil, err
	}
	if err := defineConsole(vm); err != nil {
		return nil, err
	}

	// only define fetch() when explicitly enabled
	if EnableFetch {
		if err := defineFetch(vm, l); err != nil {
			return nil, err
		}
	}

	// add functions to the runtime
	functions := map[string]func(sobek.FunctionCall) sobek.Value{
		"require":   r.require,
		"REV":       r.reverse,
		"REVCOMPAT": r.reverseCompat,
		"glob":      r.listFiles, // used for require_glob()
		"PANIC":     r.jsPanic,
		"HASH":      r.hashFunc,
		"_filepos":  r.filePos,
	}
	for name, fn := range functions {
		if err := vm.Set(name, fn); err != nil {
			return nil, err
		}
	}

	// add cli variables to the runtime
	for key, value := range variables {
		if err := vm.Set(key, value); err != nil {
			return nil, err
		}
	}

	if _, err := r.run("underscore-min.js", underscoreJs); err != nil {
		return nil, err
	}
	if err := r.deprecateUnderscore(); err != nil {
		return nil, err
	}

	helperJs := GetHelpers(devMode)
	// run helper script to prime vm and initialize variables
	if _, err := r.run("helpers.js", helperJs); err != nil {
		return nil, err
	}

	// run user script
	if _, err := r.run(name, string(script)); err != nil {
		return nil, err
	}

	// wait for timers and fetches to finish
	if err := l.Run(); err != nil {
		return nil, err
	}

	// Direct credential references acquire roles from the completed domains, including any
	// defaults, extensions, helpers and asynchronous changes made by the script.
	finalize, ok := sobek.AssertFunction(vm.Get("_finalizeProviders"))
	if !ok {
		return nil, errors.New("helpers.js does not define _finalizeProviders")
	}
	if _, err := finalize(sobek.Undefined()); err != nil {
		return nil, err
	}

	// export conf as string and unmarshal
	value, err := vm.RunString(`JSON.stringify(conf)`)
	if err != nil {
		return nil, err
	}
	conf := &models.DNSConfig{}
	if err = json.Unmarshal([]byte(value.String()), conf); err != nil {
		return nil, err
	}
	if err := sortMetadataKeys(conf); err != nil {
		return nil, err
	}

	// dc.Name and related fields are not populated when the DomainConfig is created from dnsconfig.js.  We need to populate them here.
	// This includes IDN processing, setting up Tags, stripping the "!tag" from .Name, and more.
	for _, dc := range conf.Domains {
		dc.PopulateNamesFromRaw(dc.Name)
	}

	err = conf.PostProcess()
	if err != nil {
		return nil, err
	}

	if err := conf.ImportRawRecords(); err != nil {
		return nil, err
	}

	return conf, nil
}

// sortMetadataKeys sorts the object keys in the provider metadata that
// conf keeps as raw JSON, so that the IR (e.g. "print-ir" output) does not
// depend on the JavaScript engine: otto's JSON.stringify writes object keys
// in sorted order, but JavaScript (and so sobek, see #5135) requires the
// order in which the config declares them.
func sortMetadataKeys(conf *models.DNSConfig) error {
	var err error
	for _, r := range conf.Registrars {
		if r.Metadata, err = sortJSONKeys(r.Metadata); err != nil {
			return fmt.Errorf("registrar %s: %w", r.Name, err)
		}
	}
	for _, p := range conf.DNSProviders {
		if p.Metadata, err = sortJSONKeys(p.Metadata); err != nil {
			return fmt.Errorf("DNS provider %s: %w", p.Name, err)
		}
	}
	for _, dc := range conf.Domains {
		for name, meta := range dc.DNSProviderMetadata {
			if dc.DNSProviderMetadata[name], err = sortJSONKeys(meta); err != nil {
				return fmt.Errorf("domain %s, DNS provider %s: %w", dc.Name, name, err)
			}
		}
	}
	return nil
}

// sortJSONKeys returns raw with the keys of every object sorted. Numbers
// keep their exact text, and characters such as "&" are not escaped.
func sortJSONKeys(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil { // Maps are encoded with sorted keys.
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// GetHelpers returns the contents of helpers.js, or the embedded version.
func GetHelpers(devMode bool) string {
	if devMode {
		// Load the file:
		b, err := os.ReadFile(helpersJsFileName)
		if err != nil {
			log.Fatal(err)
		}
		return string(b)
	}

	// Return the embedded bytes:
	return helpersJsStatic
}

// inAllowedDirectory calls fn with an allowed directory (the working
// directory or the directory of the main configuration file) that contains
// path, opened as an os.Root, and path relative to it. The os.Root also
// stops symbolic links and ".." from leading outside that directory.
func inAllowedDirectory(path string, fn func(root *os.Root, name string) error) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	var dirs []string
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	if configDirectory != "" && !slices.Contains(dirs, configDirectory) {
		dirs = append(dirs, configDirectory)
	}

	err = fmt.Errorf("%s is outside the directories that may be read: %s", path, strings.Join(dirs, ", "))
	for _, dir := range dirs {
		name, relErr := filepath.Rel(dir, abs)
		if relErr != nil || !filepath.IsLocal(name) {
			continue
		}
		root, openErr := os.OpenRoot(dir)
		if openErr != nil {
			err = openErr
			continue
		}
		err = fn(root, name)
		root.Close()
		if err == nil {
			return nil
		}
	}
	return err
}

func (r *jsRuntime) require(call sobek.FunctionCall) sobek.Value {
	if len(call.Arguments) != 1 {
		r.throw("require takes exactly one argument")
	}
	file := call.Argument(0).String() // The filename as given by the user

	// relFile is the file we're actually going to pass to ReadFile().
	// It defaults to the user-provided name unless it is relative.
	relFile := file
	cleanFile := filepath.Clean(filepath.Join(currentDirectory, file))
	if strings.HasPrefix(file, ".") {
		relFile = cleanFile
	}

	// Record the old currentDirectory so that we can return there.
	currentDirectoryOld := currentDirectory
	// Record the directory path leading up to the file we're about to require.
	currentDirectory = filepath.Dir(cleanFile)

	printer.Debugf("requiring: %s (%s)\n", file, relFile)
	// quick fix, by replacing to linux slashes, to make it work with windows paths too.
	var data []byte
	err := inAllowedDirectory(filepath.ToSlash(relFile), func(root *os.Root, name string) error {
		var err error
		data, err = root.ReadFile(name)
		return err
	})
	if err != nil {
		r.throw(err.Error())
	}

	value := r.vm.ToValue(true)

	// If its a json file return the json value, else default to true
	ext := strings.ToLower(filepath.Ext(relFile))
	if strings.HasSuffix(ext, "json") || strings.HasSuffix(ext, "json5") {
		// Evaluating the file as JavaScript is what makes JSON5 work.
		cmd := fmt.Sprintf("JSON.parse(JSON.stringify(%s\n))", string(data))
		value, err = r.run(relFile, cmd)
	} else {
		_, err = r.run(relFile, string(data))
	}

	if err != nil {
		r.throw(fmt.Sprintf("File %s: %s", filepath.Base(relFile), err.Error()))
	}

	// Pop back to the old directory.
	currentDirectory = currentDirectoryOld

	return value
}

func (r *jsRuntime) listFiles(call sobek.FunctionCall) sobek.Value {
	// Check amount of arguments provided
	if len(call.Arguments) < 1 || len(call.Arguments) > 3 {
		r.throw("glob requires at least one argument: folder (string). " +
			"Optional: recursive (bool) [true], fileExtension (string) [.js]")
	}

	// Check if provided parameters are valid
	// First: Let's check dir.
	if !sobek.IsString(call.Argument(0)) || len(call.Argument(0).String()) == 0 {
		r.throw("glob: first argument needs to be a path, provided as string.")
	}
	dir := call.Argument(0).String() // Path where to start listing
	printer.Debugf("listFiles: cd: %s, user: %s \n", currentDirectory, dir)
	// now we always prepend the current directory we're working in, which is being set within
	// the func ExecuteJavascript() above. So when require("domains/load_all.js") is being used,
	// where glob("customer1/") is being used, we basically search for files in domains/customer1/.
	dir = filepath.ToSlash(filepath.Join(currentDirectory, dir))

	err := inAllowedDirectory(dir, func(root *os.Root, name string) error {
		_, err := root.Stat(name)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		r.throw("glob: provided path does not exist.")
	} else if err != nil {
		r.throw("glob: " + err.Error())
	}

	// Second: Recursive?
	recursive := true
	if arg := call.Argument(1); !sobek.IsUndefined(arg) && !sobek.IsNull(arg) {
		if b, ok := arg.Export().(bool); ok {
			recursive = b // If it should be recursive
		} else {
			r.throw("glob: second argument, if recursive, needs to be bool.")
		}
	}

	// Third: File extension filter.
	fileExtension := ".js"
	if arg := call.Argument(2); !sobek.IsUndefined(arg) && !sobek.IsNull(arg) {
		if sobek.IsString(arg) {
			fileExtension = call.Argument(2).String() // Which file extension to filter for.
			if fileExtension != "*" && !strings.HasPrefix(fileExtension, ".") {
				// If it doesn't start with a dot, probably user forgot it and we do it instead.
				// "*" means no filter, so it must be left alone.
				fileExtension = "." + fileExtension
			}
		} else {
			r.throw("glob: third argument, file extension, needs to be a string. * for no filter.")
		}
	}

	// Now we're doing the actual work: Listing files.
	// With no filter ("*"), directories (including dir itself) are listed too.
	// Additionally, when more smart logic required, user can use regex in JS.
	files := make([]string, 0)      // init files list
	dirClean := filepath.Clean(dir) // let's clean it here once, instead of over-and-over again within loop
	err = filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
		// quick fix to get it working on windows, as it returns paths with double-backslash, what usually
		// require() doesn't seem to handle well. For the sake of compatibility (and because slash looks nicer),
		// we simply replace "\\" to "/" using filepath.ToSlash()..
		path = filepath.ToSlash(filepath.Clean(path)) // convert to slashes for directories
		if !recursive && fi.IsDir() {
			// If recursive is disabled, it is a dir what we're processing, and the path is different
			// than specified, we're apparently in a different folder. Therefore: Skip it.
			// So: Why this way? Because Walk() is always recursive and otherwise would require a complete
			// different function to handle this scenario. This way it's easier to maintain.
			if path != dirClean {
				return filepath.SkipDir
			}
		}
		if fileExtension != "*" && fileExtension != filepath.Ext(path) {
			// ONLY skip, when the file extension is NOT matching, or when filter is NOT disabled.
			return nil
		}
		// dirPath := filepath.ToSlash(filepath.Dir(path)) + "/"
		files = append(files, path)
		return err
	})
	if err != nil {
		r.throw(fmt.Sprintf("dirwalk failed: %v", err.Error()))
	}

	// let's pass the data back to the JS engine.
	items := make([]any, len(files))
	for i, f := range files {
		items[i] = f
	}
	return r.vm.NewArray(items...)
}

func (r *jsRuntime) jsPanic(call sobek.FunctionCall) sobek.Value {
	if len(call.Arguments) != 1 {
		r.throw("PANIC takes exactly one argument")
	}

	message := call.Argument(0).String() // The filename as given by the user
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)

	// Won't be actually executed
	return sobek.Undefined()
}

// deprecateUnderscore makes the first use of "_" print underscoreWarning.
func (r *jsRuntime) deprecateUnderscore() error {
	v, err := r.run("deprecate-underscore.js", deprecateUnderscore)
	if err != nil {
		return err
	}
	install, ok := sobek.AssertFunction(v)
	if !ok {
		return errors.New("deprecate-underscore.js did not return a function")
	}
	warn := func(sobek.FunctionCall) sobek.Value {
		fmt.Fprint(warningWriter, underscoreWarning)
		return sobek.Undefined()
	}
	_, err = install(sobek.Undefined(), r.vm.ToValue(warn))
	return err
}

// throw raises a JavaScript Error with message str.
func (r *jsRuntime) throw(str string) {
	errorCtor, _ := sobek.AssertConstructor(r.vm.Get("Error"))
	e, err := errorCtor(nil, r.vm.ToValue(str))
	if err != nil {
		panic(err)
	}
	panic(e)
}

// filePos implements _filepos(), which returns the position of the
// outermost JavaScript frame on the call stack, as "line:LINE:COLUMN".
// helpers.js records it as each record's filepos. That is the top-level
// statement of the main script (for code in a require()d file, the
// require() call), or, in a timer or Promise callback, the callback.
func (r *jsRuntime) filePos(sobek.FunctionCall) sobek.Value {
	frames := r.vm.CaptureCallStack(0, nil)
	for i := len(frames) - 1; i >= 0; i-- {
		if p := frames[i].Position(); p.Line > 0 {
			col := calleeStart(r.sources[frames[i].SrcName()], p.Line, p.Column)
			return r.vm.ToValue(fmt.Sprintf("line:%d:%d", p.Line, col))
		}
	}
	return r.vm.ToValue("<unknown>")
}

// jsError is an error from the JavaScript engine with a tidier message.
type jsError struct {
	msg string
	err error
}

func (e *jsError) Error() string { return e.msg }
func (e *jsError) Unwrap() error { return e.err }

// stackPC matches the bytecode offset that sobek appends to a source
// position, such as the "(12)" in "dnsconfig.js:2:25(12)".
var stackPC = regexp.MustCompile(`(:\d+:\d+)\(\d+\)`)

// nativeFrame matches the position sobek gives an error thrown by a Go
// builtin, such as " at github.com/.../js.(*jsRuntime).require-fm (native)".
var nativeFrame = regexp.MustCompile(` at \S+ \(native\)`)

// cleanJSError removes engine details that mean nothing to users from
// err's message.
func cleanJSError(err error) error {
	msg := stackPC.ReplaceAllString(err.Error(), "$1")
	msg = nativeFrame.ReplaceAllString(msg, "")
	msg = strings.ReplaceAll(msg, "SyntaxError: SyntaxError: ", "SyntaxError: ")
	if msg == err.Error() {
		return err
	}
	return &jsError{msg: msg, err: err}
}

// calleeStart adjusts the 1-based column of a call: sobek may report the
// position of the call's "(", but filepos has always been the start of the
// callee (e.g. the "A" of `A("@", "1.2.3.4")`), so step back over spaces
// and the callee's name.
func calleeStart(lines []string, line, col int) int {
	if line < 1 || line > len(lines) {
		return col
	}
	text := lines[line-1]
	i := col - 1
	if i < 0 || i >= len(text) || text[i] != '(' {
		return col
	}
	j := i - 1
	for j >= 0 && (text[j] == ' ' || text[j] == '\t') {
		j--
	}
	end := j
	for j >= 0 && isCalleeChar(text[j]) {
		j--
	}
	if j == end { // No name before "(", e.g. `(f)(x)`.
		return col
	}
	return j + 2
}

func isCalleeChar(c byte) bool {
	return c == '_' || c == '$' || c == '.' ||
		('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}

func (r *jsRuntime) reverse(call sobek.FunctionCall) sobek.Value {
	if len(call.Arguments) != 1 {
		r.throw("REV takes exactly one argument")
	}
	dom := call.Argument(0).String()
	rev, err := transform.ReverseDomainName(dom)
	if err != nil {
		r.throw(err.Error())
	}
	return r.vm.ToValue(rev)
}

func (r *jsRuntime) reverseCompat(call sobek.FunctionCall) sobek.Value {
	if len(call.Arguments) != 1 {
		r.throw("REVCOMPAT takes exactly one argument")
	}
	dom := call.Argument(0).String()
	err := rfc4183.SetCompatibilityMode(dom)
	if err != nil {
		r.throw(err.Error())
	}
	return sobek.Null()
}
