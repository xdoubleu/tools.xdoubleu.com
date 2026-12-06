package local

// NewTestKeychain is a Keychain over a fake `security`.
func NewTestKeychain(run func(args ...string) ([]byte, int, error)) *Keychain {
	return &Keychain{run: run}
}

// RunSecurity runs the real `security` command.
func RunSecurity(args ...string) ([]byte, int, error) { return runSecurity(args...) }
