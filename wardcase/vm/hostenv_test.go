package vm_test

import (
	"os"
	"strings"
)

// hostEnv is the test process's environment without the variables a job running
// these tests carries (its board and direct-API settings), which a script under
// test would read.
func hostEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "WARDCASE_BOARD_") &&
			!strings.HasPrefix(kv, "WARDCASE_API_DIRECT=") {
			env = append(env, kv)
		}
	}
	return env
}
