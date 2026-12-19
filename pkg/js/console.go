package js

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/grafana/sobek"
)

// consoleOut is where console output goes. Tests may replace it.
var consoleOut io.Writer = os.Stdout

// defineConsole adds a console object to vm. sobek, unlike otto (the
// previous engine), does not provide one. This matches otto's: log, debug,
// info, error and warn print their arguments, separated by spaces, to
// stdout; dir, time, timeEnd, trace and assert do nothing.
func defineConsole(vm *sobek.Runtime) error {
	printArgs := func(call sobek.FunctionCall) sobek.Value {
		parts := make([]string, len(call.Arguments))
		for i, arg := range call.Arguments {
			parts[i] = arg.String()
		}
		fmt.Fprintln(consoleOut, strings.Join(parts, " "))
		return sobek.Undefined()
	}
	noop := func(sobek.FunctionCall) sobek.Value { return sobek.Undefined() }

	console := vm.NewObject()
	for _, name := range []string{"log", "debug", "info", "error", "warn"} {
		if err := console.Set(name, printArgs); err != nil {
			return err
		}
	}
	for _, name := range []string{"dir", "time", "timeEnd", "trace", "assert"} {
		if err := console.Set(name, noop); err != nil {
			return err
		}
	}
	return vm.Set("console", console)
}
