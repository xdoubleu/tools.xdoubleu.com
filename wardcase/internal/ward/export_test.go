package ward

import "tools.xdoubleu.com/wardcase/vm"

// AddHostGitForTest adds the host git route when the backend clones for itself.
func (r *Runner) AddHostGitForTest(egress *vm.EgressConfig) { r.addHostGit(egress) }
