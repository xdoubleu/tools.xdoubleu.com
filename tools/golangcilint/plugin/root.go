package plugin

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"
)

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
