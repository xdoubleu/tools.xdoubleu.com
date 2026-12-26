// Command onestruct fails when a Go file in the given directories declares more
// than one struct. A struct and its methods get a file of their own.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run checks every Go file directly in each directory, tests included, and
// returns the exit code.
func run(dirs []string, out io.Writer) int {
	code := 0
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err == nil && len(files) == 0 {
			err = fmt.Errorf("%s: no Go files", dir)
		}
		if err != nil {
			fmt.Fprintln(out, err)
			return 1
		}
		for _, file := range files {
			if !check(file, out) {
				code = 1
			}
		}
	}
	return code
}

// check reports each struct after the first in a hand-written file.
func check(path string, out io.Writer) bool {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		fmt.Fprintln(out, err)
		return false
	}
	if ast.IsGenerated(file) {
		return true
	}
	structs := topLevelStructs(file)
	if len(structs) <= 1 {
		return true
	}
	for _, s := range structs[1:] {
		fmt.Fprintf(out, "%s: struct %s needs its own file, %s already has %s\n",
			fset.Position(s.Pos()), s.Name.Name, filepath.Base(path),
			structs[0].Name.Name)
	}
	return false
}

// topLevelStructs lists the structs a file declares outside any function.
func topLevelStructs(file *ast.File) []*ast.TypeSpec {
	var out []*ast.TypeSpec
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			t, isType := spec.(*ast.TypeSpec)
			if !isType {
				continue
			}
			if _, isStruct := t.Type.(*ast.StructType); isStruct {
				out = append(out, t)
			}
		}
	}
	return out
}
