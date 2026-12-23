package services

import "strings"

// testVendor stands in for Todoist; tests replace NewClient with a mock.
func testVendor() TodoistVendor {
	return TodoistVendor{
		NewClient: nil,
		ScopeParam: func(scopes []string) string {
			return strings.Join(scopes, ",")
		},
		RequiredScopes: []string{"data:read_write", "data:delete", "project:delete"},
	}
}
