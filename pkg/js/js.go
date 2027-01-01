package js

import (
	"bytes"
	_ "embed" // Used to embed helpers.js in the binary.
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/printer"
	"github.com/DNSControl/dnscontrol/v5/pkg/rfc4183"
	"github.com/DNSControl/dnscontrol/v5/pkg/transform"
	"github.com/robertkrimen/otto"              // required by otto
	_ "github.com/robertkrimen/otto/underscore" // load underscore js into vm by default
	"github.com/xddxdd/ottoext/fetch"
	"github.com/xddxdd/ottoext/loop"
	"github.com/xddxdd/ottoext/promise"
	"github.com/xddxdd/ottoext/timers"
)

//go:embed helpers.js
var helpersJsStatic string
var helpersJsFileName = "pkg/js/helpers.js"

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

	return ExecuteJavascriptString(script, devMode, variables)
}

// ExecuteJavascriptString accepts a string containing javascript and runs it, returning the resulting dnsConfig.
func ExecuteJavascriptString(script []byte, devMode bool, variables map[string]string) (*models.DNSConfig, error) {
	vm := otto.New()
	l := loop.New(vm)

	if err := timers.Define(vm, l); err != nil {
		return nil, err
	}
	if err := promise.Define(vm, l); err != nil {
		return nil, err
	}

	// only define fetch() when explicitly enabled
	if EnableFetch {
		if err := fetch.Define(vm, l); err != nil {
			return nil, err
		}
	}

	// add functions to otto
	functions := map[string]any{
		"require":   require,
		"REV":       reverse,
		"REVCOMPAT": reverseCompat,
		"glob":      listFiles, // used for require_glob()
		"PANIC":     jsPanic,
		"HASH":      hashFunc,
	}
	for name, fn := range functions {
		if err := vm.Set(name, fn); err != nil {
			return nil, err
		}
	}

	// add cli variables to otto
	for key, value := range variables {
		if err := vm.Set(key, value); err != nil {
			return nil, err
		}
	}

	helperJs := GetHelpers(devMode)
	// run helper script to prime vm and initialize variables
	if err := l.Eval(helperJs); err != nil {
		return nil, err
	}

	// run user script
	if err := l.Eval(script); err != nil {
		return nil, err
	}

	// wait for event loop to finish
	if err := l.Run(); err != nil {
		return nil, err
	}

	// Direct credential references acquire roles from the completed domains, including any
	// defaults, extensions, helpers and asynchronous changes made by the script.
	if _, err := vm.Call("_finalizeProviders", nil); err != nil {
		return nil, err
	}

	// export conf as string and unmarshal
	value, err := vm.Run(`JSON.stringify(conf)`)
	if err != nil {
		return nil, err
	}
	str, err := value.ToString()
	if err != nil {
		return nil, err
	}
	conf := &models.DNSConfig{}
	if err = json.Unmarshal([]byte(str), conf); err != nil {
		return nil, err
	}
	if err := sortMetadataKeys(conf); err != nil {
		return nil, err
	}
	if err := setDNSProviderOrder(vm, conf); err != nil {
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

// setDNSProviderOrder records the order of each domain's SERVICE() calls.
// otto's JSON.stringify sorts object keys, so the order of the dnsProviders
// object would otherwise be lost; Object.keys() still returns insertion order.
// The result is stored in the IR as "dnsProviderOrder".
func setDNSProviderOrder(vm *otto.Otto, conf *models.DNSConfig) error {
	value, err := vm.Run(`JSON.stringify(conf.domains.map(function (d) { return Object.keys(d.dnsProviders || {}); }))`)
	if err != nil {
		return err
	}
	str, err := value.ToString()
	if err != nil {
		return err
	}
	var order [][]string
	if err := json.Unmarshal([]byte(str), &order); err != nil {
		return err
	}
	if len(order) != len(conf.Domains) {
		return fmt.Errorf("internal error: got SERVICE() order for %d domains, expected %d", len(order), len(conf.Domains))
	}
	for i, dc := range conf.Domains {
		dc.DNSProviderOrder = order[i]
	}
	return nil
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

func require(call otto.FunctionCall) otto.Value {
	if len(call.ArgumentList) != 1 {
		throw(call.Otto, "require takes exactly one argument")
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
		throw(call.Otto, err.Error())
	}

	value := otto.TrueValue()

	// If its a json file return the json value, else default to true
	ext := strings.ToLower(filepath.Ext(relFile))
	if strings.HasSuffix(ext, "json") || strings.HasSuffix(ext, "json5") {
		cmd := fmt.Sprintf(`JSON.parse(JSON.stringify(%s))`, string(data))
		value, err = call.Otto.Run(cmd)
	} else {
		_, err = call.Otto.Run(string(data))
	}

	if err != nil {
		throw(call.Otto, fmt.Sprintf("File %s: %s", filepath.Base(relFile), err.Error()))
	}

	// Pop back to the old directory.
	currentDirectory = currentDirectoryOld

	return value
}

func listFiles(call otto.FunctionCall) otto.Value {
	// Check amount of arguments provided
	if len(call.ArgumentList) < 1 || len(call.ArgumentList) > 3 {
		throw(call.Otto, "glob requires at least one argument: folder (string). "+
			"Optional: recursive (bool) [true], fileExtension (string) [.js]")
	}

	// Check if provided parameters are valid
	// First: Let's check dir.
	if !call.Argument(0).IsDefined() || !call.Argument(0).IsString() ||
		len(call.Argument(0).String()) == 0 {
		throw(call.Otto, "glob: first argument needs to be a path, provided as string.")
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
		throw(call.Otto, "glob: provided path does not exist.")
	} else if err != nil {
		throw(call.Otto, "glob: "+err.Error())
	}

	// Second: Recursive?
	recursive := true
	if call.Argument(1).IsDefined() && !call.Argument(1).IsNull() {
		if call.Argument(1).IsBoolean() {
			recursive, _ = call.Argument(1).ToBoolean() // If it should be recursive
		} else {
			throw(call.Otto, "glob: second argument, if recursive, needs to be bool.")
		}
	}

	// Third: File extension filter.
	fileExtension := ".js"
	if call.Argument(2).IsDefined() && !call.Argument(2).IsNull() {
		if call.Argument(2).IsString() {
			fileExtension = call.Argument(2).String() // Which file extension to filter for.
			if fileExtension != "*" && !strings.HasPrefix(fileExtension, ".") {
				// If it doesn't start with a dot, probably user forgot it and we do it instead.
				// "*" means no filter, so it must be left alone.
				fileExtension = "." + fileExtension
			}
		} else {
			throw(call.Otto, "glob: third argument, file extension, needs to be a string. * for no filter.")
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
		throw(call.Otto, fmt.Sprintf("dirwalk failed: %v", err.Error()))
	}

	// let's pass the data back to the JS engine.
	value, err := call.Otto.ToValue(files)
	if err != nil {
		throw(call.Otto, fmt.Sprintf("converting value failed: %v", err.Error()))
	}

	return value
}

func jsPanic(call otto.FunctionCall) otto.Value {
	if len(call.ArgumentList) != 1 {
		throw(call.Otto, "PANIC takes exactly one argument")
	}

	message := call.Argument(0).String() // The filename as given by the user
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)

	// Won't be actually executed
	v, _ := otto.ToValue(0)
	return v
}

func throw(vm *otto.Otto, str string) {
	panic(vm.MakeCustomError("Error", str))
}

func reverse(call otto.FunctionCall) otto.Value {
	if len(call.ArgumentList) != 1 {
		throw(call.Otto, "REV takes exactly one argument")
	}
	dom := call.Argument(0).String()
	rev, err := transform.ReverseDomainName(dom)
	if err != nil {
		throw(call.Otto, err.Error())
	}
	v, _ := otto.ToValue(rev)
	return v
}

func reverseCompat(call otto.FunctionCall) otto.Value {
	if len(call.ArgumentList) != 1 {
		throw(call.Otto, "REVCOMPAT takes exactly one argument")
	}
	dom := call.Argument(0).String()
	err := rfc4183.SetCompatibilityMode(dom)
	if err != nil {
		throw(call.Otto, err.Error())
	}
	v, _ := otto.ToValue(nil)
	return v
}
