package vm

import (
	"fmt"

	"tools.xdoubleu.com/wardcase/internal/openshell"
)

// OpenShellGateway is the gateway's name in `openshell`'s own config, which holds
// the client certificate this runner dials with.
const OpenShellGateway = "openshell"

// httpsPort is where the sandbox reaches the hosts below.
const httpsPort = 443

// jobEgressHosts are what a job's own tools reach directly: Nix fetches its flake
// inputs and binaries; everything else goes through the egress proxy.
//
//nolint:gochecknoglobals // a constant table
var jobEgressHosts = []string{
	"cache.nixos.org", "api.github.com", "github.com", "codeload.github.com",
	"channels.nixos.org", "releases.nixos.org", "tarballs.nixos.org",
	"objects.githubusercontent.com", "raw.githubusercontent.com",
}

// NewOpenShellSandbox dials the runner's gateway and returns the sandbox for jobs
// on image, and the function that closes the connection.
func NewOpenShellSandbox(image string) (*OpenShellSandbox, func() error, error) {
	dir, err := openshell.MTLSDir(OpenShellGateway)
	if err != nil {
		return nil, nil, fmt.Errorf("openshell gateway: %w", err)
	}
	client, err := openshell.Dial(openshell.DefaultEndpoint, dir)
	if err != nil {
		return nil, nil, fmt.Errorf("openshell gateway: %w", err)
	}
	return jobSandbox(client, image), client.Close, nil
}

func jobSandbox(client *openshell.Client, image string) *OpenShellSandbox {
	return &OpenShellSandbox{ //nolint:exhaustruct // the rest is zero
		Client: client, Image: image, Egress: jobEgress(),
	}
}

func jobEgress() []EgressRule {
	rules := make([]EgressRule, 0, len(jobEgressHosts))
	for _, h := range jobEgressHosts {
		rules = append(rules, EgressRule{
			Host: h, Port: httpsPort, ReadOnly: false, Inspect: false,
			Binaries: []string{anyBinary},
		})
	}
	return rules
}
