package vm_test

import "tools.xdoubleu.com/wardcase/vm"

// The harnesses on their default providers.
func zeroClaude() vm.ClaudeCode { return vm.ClaudeCode{Provider: ""} }
func zeroCodex() vm.Codex       { return vm.Codex{Model: "", Provider: ""} }
func zeroGemini() vm.Gemini     { return vm.Gemini{Provider: ""} }
func zeroOpenCode() vm.OpenCode { return vm.OpenCode{Model: "a/b", Provider: ""} }

func zeroHermes() vm.Hermes { return vm.Hermes{Model: "a/b", Provider: ""} }
