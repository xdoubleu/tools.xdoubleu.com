package jobapitest_test

import (
	"testing"

	"tools.xdoubleu.com/wardkeep/runner/jobapitest"
)

func TestInProcessJobAPIMeetsTheContract(t *testing.T) {
	jobapitest.Run(t, func(t *testing.T) jobapitest.Fixture {
		f, _ := jobapitest.InProcess(t)
		return f
	})
}
