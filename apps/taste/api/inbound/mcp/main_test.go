package mcp_test

import (
	"os"
	"testing"

	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
)

func TestMain(m *testing.M) {
	tastetest.Setup()
	os.Exit(m.Run())
}
