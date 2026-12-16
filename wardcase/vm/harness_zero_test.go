package vm_test

import "tools.xdoubleu.com/wardcase/vm"

// The harnesses on their default providers.
func zeroClaude() vm.ClaudeCode { return vm.ClaudeCode{Provider: ""} }
func zeroOpenCode() vm.OpenCode { return vm.OpenCode{Model: "a/b", Provider: ""} }
