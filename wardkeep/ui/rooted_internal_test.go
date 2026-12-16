package ui

import "testing"

func TestRootedPanicsOnInvalidDir(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	rooted(dist, "../x")
}
