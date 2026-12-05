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

func TestRootedPanicsOnInvalidDir(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	ui.Rooted(ui.FS(), "../x")
}
