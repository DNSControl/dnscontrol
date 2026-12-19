package js

import (
	"reflect"
	"slices"
	"sort"
	"testing"

	"github.com/grafana/sobek/ast"
	"github.com/grafana/sobek/file"
	"github.com/grafana/sobek/parser"
	"github.com/grafana/sobek/token"
)

// TestHelpersNoUndeclaredAssignments checks that helpers.js never assigns
// to a variable that it does not declare. helpers.js is in strict mode
// ("use strict"), where such an assignment throws a ReferenceError, but
// only when that line runs, so tests that miss the line would not notice.
//
// Scopes are per function: a name declared anywhere in a function (or at
// the top level) counts as declared throughout it and the functions in it.
func TestHelpersNoUndeclaredAssignments(t *testing.T) {
	prog, err := parser.ParseFile(nil, "helpers.js", helpersJsStatic, 0)
	if err != nil {
		t.Fatal(err)
	}
	var undeclared []string
	checkScope(reflect.ValueOf(prog.Body), nil, func(name string) {
		undeclared = append(undeclared, name)
	})
	sort.Strings(undeclared)
	undeclared = slices.Compact(undeclared)
	if len(undeclared) > 0 {
		t.Errorf("helpers.js assigns to undeclared variables (add a var declaration): %v", undeclared)
	}
}

// checkScope checks the function body (or program) body, whose enclosing
// scopes are parents, and calls report for each undeclared assignment.
func checkScope(body reflect.Value, parents []map[string]bool, report func(string)) {
	declared := map[string]bool{}
	var assigned []string
	var children []*ast.FunctionLiteral

	declare := func(target any) {
		if id, ok := target.(*ast.Identifier); ok && id != nil {
			declared[id.Name.String()] = true
		}
	}
	assign := func(target ast.Expression) {
		if id, ok := target.(*ast.Identifier); ok {
			assigned = append(assigned, id.Name.String())
		}
	}

	walkAST(body, func(n any) bool {
		switch n := n.(type) {
		case *ast.FunctionLiteral:
			declare(n.Name) // A function declaration's name is in this scope.
			children = append(children, n)
			return false // Its body is its own scope.
		case *ast.ClassLiteral:
			declare(n.Name)
		case *ast.Binding:
			declare(n.Target)
		case *ast.CatchStatement:
			declare(n.Parameter)
		case *ast.ForDeclaration:
			declare(n.Target)
		case *ast.AssignExpression:
			assign(n.Left)
		case *ast.UnaryExpression:
			if n.Operator == token.INCREMENT || n.Operator == token.DECREMENT {
				assign(n.Operand)
			}
		case *ast.ForIntoExpression:
			assign(n.Expression)
		}
		return true
	})

	scopes := append(slices.Clone(parents), declared)
	for _, name := range assigned {
		if !slices.ContainsFunc(scopes, func(s map[string]bool) bool { return s[name] }) {
			report(name)
		}
	}
	for _, fn := range children {
		// The function's own name and parameters are in its scope.
		own := map[string]bool{}
		if fn.Name != nil {
			own[fn.Name.Name.String()] = true
		}
		walkAST(reflect.ValueOf(fn.ParameterList), func(n any) bool {
			if b, ok := n.(*ast.Binding); ok {
				if id, ok := b.Target.(*ast.Identifier); ok {
					own[id.Name.String()] = true
				}
			}
			return true
		})
		checkScope(reflect.ValueOf(fn.Body), append(slices.Clone(scopes), own), report)
	}
}

// walkAST calls fn on every AST node (pointer to struct) reachable from v.
// It does not descend into a node for which fn returns false.
func walkAST(v reflect.Value, fn func(any) bool) {
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			walkAST(v.Elem(), fn)
		}
	case reflect.Pointer:
		if v.IsNil() || v.Elem().Kind() != reflect.Struct {
			return
		}
		if v.Type() == reflect.TypeFor[*file.File]() {
			return // Source text, not syntax.
		}
		if fn(v.Interface()) {
			walkAST(v.Elem(), fn)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				walkAST(v.Field(i), fn)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			walkAST(v.Index(i), fn)
		}
	}
}
