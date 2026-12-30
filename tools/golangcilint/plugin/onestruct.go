package plugin

import (
	"go/ast"
	"go/token"
	"path/filepath"

	"golang.org/x/tools/go/analysis"
)

var oneStructPackages = map[string]bool{
	"tools.xdoubleu.com/apps/factory/api/internal/alerting":    true,
	"tools.xdoubleu.com/apps/factory/api/internal/ciagreement": true,
	"tools.xdoubleu.com/apps/factory/api/internal/jobaccounts": true,
	"tools.xdoubleu.com/apps/factory/api/internal/joblog":      true,
	"tools.xdoubleu.com/apps/factory/api/internal/routines":    true,
	"tools.xdoubleu.com/apps/factory/api/internal/slacktext":   true,
}

var oneStructAnalyzer = &analysis.Analyzer{
	Name: "xdoubleu_onestruct",
	Doc:  "A Go file in the listed packages declares at most one struct.",
	Run:  runOneStruct,
}

func runOneStruct(pass *analysis.Pass) (any, error) {
	root := findRoot(pass)
	for _, file := range pass.Files {
		rel, _ := relPath(root, pass.Fset.Position(file.Pos()).Filename)
		pkgPath := "tools.xdoubleu.com/" + filepath.ToSlash(filepath.Dir(rel))
		if !oneStructPackages[pkgPath] {
			continue
		}
		if ast.IsGenerated(file) {
			continue
		}
		path := pass.Fset.Position(file.Pos()).Filename
		for _, spec := range oneStructViolations(file) {
			pass.Reportf(spec.Pos(), "struct %s needs its own file, %s already has %s",
				spec.Name.Name, filepath.Base(path), topLevelStructs(file)[0].Name.Name)
		}
	}
	return nil, nil
}

func oneStructViolations(file *ast.File) []*ast.TypeSpec {
	structs := topLevelStructs(file)
	if len(structs) <= 1 {
		return nil
	}
	return structs[1:]
}

func topLevelStructs(file *ast.File) []*ast.TypeSpec {
	var out []*ast.TypeSpec
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			t, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			if _, isStruct := t.Type.(*ast.StructType); isStruct {
				out = append(out, t)
			}
		}
	}
	return out
}
