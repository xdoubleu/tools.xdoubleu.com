package oauth2as

import "context"

// MachineSubjects resolves the user a client_credentials client's tokens act
// as. A token without a subject is rejected by ResolveAccessToken.
type MachineSubjects func(ctx context.Context, clientID string) (string, bool, error)

// NewMachineSubjects returns subjects from lookup, which may be nil.
func NewMachineSubjects(lookup MachineSubjects) MachineSubjects {
	if lookup == nil {
		return func(context.Context, string) (string, bool, error) {
			return "", false, nil
		}
	}
	return lookup
}
