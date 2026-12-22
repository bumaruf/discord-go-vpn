package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The frontend calls the Go side by name, so nothing else notices a method that was renamed.
// Read as text, because the package itself needs Wails and the app tag.
func TestFrontendCallsExistingMethods(t *testing.T) {
	api, err := os.ReadFile("frontend/src/api.ts")
	if err != nil {
		t.Fatal(err)
	}
	for object, methods := range map[string]map[string]bool{
		"core":  methodsOf(t, "../../internal/desktop", "App"),
		"shell": methodsOf(t, ".", "shell"),
	} {
		calls := regexp.MustCompile(`\b`+object+`\('(\w+)'`).FindAllSubmatch(api, -1)
		if len(calls) == 0 {
			t.Errorf("no %s call in api.ts", object)
		}
		for _, call := range calls {
			if name := string(call[1]); !methods[name] {
				t.Errorf("api.ts calls %s.%s, which doesn't exist", object, name)
			}
		}
	}
}

func methodsOf(t *testing.T, dir, receiver string) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]bool{}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			if on, ok := ptr.X.(*ast.Ident); ok && on.Name == receiver {
				methods[fn.Name.Name] = true
			}
		}
	}
	return methods
}
