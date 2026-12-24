package todoist

import "tools.xdoubleu.com/apps/learningpaths/api/internal/services"

// Vendor is the live Todoist the service talks to.
func Vendor() services.TodoistVendor {
	return services.TodoistVendor{
		NewClient:      NewClient,
		ScopeParam:     ScopeParam,
		RequiredScopes: RequiredScopes(),
	}
}
