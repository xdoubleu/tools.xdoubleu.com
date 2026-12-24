package rpc_test

import (
	"os"
	"testing"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
)

func TestMain(m *testing.M) {
	feedstest.Setup()
	os.Exit(m.Run())
}
