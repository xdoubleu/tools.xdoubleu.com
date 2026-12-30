package plugin

import (
	"go/ast"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var goroutineMarker = regexp.MustCompile(`// goroutine: [^ ]`)

// goroutineAnalyzer requires a documented waiter for bare `go` statements in apps.
var goroutineAnalyzer = &analysis.Analyzer{
	Name: "xdoubleu_goroutine",
	Doc:  "A bare go statement under apps needs // goroutine: <what waits for it>.",
	Run:  runGoroutines,
}

func runGoroutines(pass *analysis.Pass) (any, error) {
	root := findRoot(pass)
	for _, file := range pass.Files {
		pos := pass.Fset.Position(file.Pos())
		rel, ok := relPath(root, pos.Filename)
		if !ok || !strings.HasPrefix(rel, "apps/") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		src, err := os.ReadFile(pos.Filename)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(string(src), "\n")
		ast.Inspect(file, func(n ast.Node) bool {
			stmt, ok := n.(*ast.GoStmt)
			if !ok {
				return true
			}
			line := pass.Fset.Position(stmt.Pos()).Line
			prev := ""
			if line >= 2 && line-2 < len(lines) {
				prev = lines[line-2]
			}
			if !goroutineMarker.MatchString(prev) {
				pass.Reportf(stmt.Pos(), "bare go statement; use Base.Background.Go or add // goroutine: <what waits for it>")
			}
			return true
		})
	}
	return nil, nil
}

func findRoot(pass *analysis.Pass) string {
	for _, file := range pass.Files {
		name := pass.Fset.Position(file.Pos()).Filename
		if root := findRootFrom(filepath.Dir(name)); root != "" {
			return root
		}
	}
	return ""
}

func findRootFrom(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".golangci.yml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func relPath(root, name string) (string, bool) {
	if root != "" {
		if rel, err := filepath.Rel(root, name); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel), true
		}
	}
	return filepath.ToSlash(name), true
}
