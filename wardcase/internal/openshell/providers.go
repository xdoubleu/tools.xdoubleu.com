package openshell

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"tools.xdoubleu.com/wardcase/internal/openshell/gen/datamodelv1"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
)

// ProviderSpec is a provider the gateway keeps credentials for: a sandbox it is
// attached to sees a placeholder per credential, and the gateway swaps in the
// secret on the wire (docs/engineering/factory.md).
type ProviderSpec struct {
	Name string
	// Type is the profile the provider is created from.
	Type string
	// CustomProfile says Type is a profile imported into the workspace; without
	// it Type is looked up among the gateway's platform profiles.
	CustomProfile bool
	// Credentials maps an environment variable name to its secret.
	Credentials map[string]string
}

// CreateProvider stores a provider.
func (c *Client) CreateProvider(ctx context.Context, p ProviderSpec) error {
	profileWorkspace := ""
	if p.CustomProfile {
		profileWorkspace = Workspace
	}
	_, err := c.rpc.CreateProvider(ctx, &pb.CreateProviderRequest{
		WorkspaceScope: workspace(),
		Provider: &datamodelv1.Provider{
			Metadata:         &datamodelv1.ObjectMeta{Name: p.Name},
			Type:             p.Type,
			Credentials:      p.Credentials,
			ProfileWorkspace: profileWorkspace,
		},
	})
	if err != nil {
		return fmt.Errorf("create provider %s: %w", p.Name, err)
	}
	return nil
}

// UpdateProviderCredentials replaces the secrets of provider name; a sandbox it
// is attached to keeps its placeholders.
func (c *Client) UpdateProviderCredentials(
	ctx context.Context,
	name string,
	credentials map[string]string,
) error {
	_, err := c.rpc.UpdateProvider(ctx, &pb.UpdateProviderRequest{
		WorkspaceScope: workspace(),
		Provider: &datamodelv1.Provider{
			Metadata:    &datamodelv1.ObjectMeta{Name: name},
			Credentials: credentials,
		},
	})
	if err != nil {
		return fmt.Errorf("update provider %s: %w", name, err)
	}
	return nil
}

// DeleteProvider removes a provider; one already gone is not an error.
func (c *Client) DeleteProvider(ctx context.Context, name string) error {
	_, err := c.rpc.DeleteProvider(ctx, &pb.DeleteProviderRequest{
		WorkspaceScope: workspace(), Name: name, AllowMissing: true,
	})
	return err
}

// ImportProfile stores a custom provider profile in the workspace; one that is
// already there is kept as it is.
func (c *Client) ImportProfile(ctx context.Context, p *pb.ProviderProfile) error {
	resp, err := c.rpc.ImportProviderProfiles(ctx, &pb.ImportProviderProfilesRequest{
		WorkspaceScope: workspace(),
		Profiles:       []*pb.ProviderProfileImportItem{{Profile: p, Source: "wardcase"}},
	})
	if status.Code(err) == codes.AlreadyExists {
		return nil
	}
	if err != nil {
		return fmt.Errorf("import provider profile %s: %w", p.GetId(), err)
	}
	// The gateway answers a profile it refuses with success and the reasons; one
	// already stored (by a job running beside this one) is what is wanted.
	if !resp.GetImported() && !alreadyStored(resp.GetDiagnostics()) {
		return fmt.Errorf("import provider profile %s: refused: %s",
			p.GetId(), diagnostics(resp.GetDiagnostics()))
	}
	return nil
}

func alreadyStored(ds []*pb.ProviderProfileDiagnostic) bool {
	for _, d := range ds {
		if strings.Contains(d.GetMessage(), "already exists") {
			return true
		}
	}
	return false
}

func diagnostics(ds []*pb.ProviderProfileDiagnostic) string {
	if len(ds) == 0 {
		return "no reason given"
	}
	parts := make([]string, 0, len(ds))
	for _, d := range ds {
		parts = append(parts, d.GetField()+": "+d.GetMessage())
	}
	return strings.Join(parts, "; ")
}
