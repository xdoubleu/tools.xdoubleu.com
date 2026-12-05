package ui_test

import (
	"io/fs"
	"testing"

	"tools.xdoubleu.com/wardkeep/ui"
)

func TestFSIsRootedAtDist(t *testing.T) {
	if _, err := fs.Stat(ui.FS(), ".gitkeep"); err != nil {
		t.Fatalf("expected the dist root, got %v", err)
	}
}
