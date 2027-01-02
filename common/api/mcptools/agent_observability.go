package mcptools

import (
	"context"
	"slices"

	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
)

// ObservabilityGrant is the app grant that lets an agent account call the
// observability tools in agentObservabilityTools. Only a routine
// job's account holds it.
const ObservabilityGrant = "observability"

// agentObservabilityTools are the observability tools a grant opens: the
// tools-apps-native reads (its own data, Prometheus metrics, and its own
// cross-source correlation). Vendor wrappers (Sentry, GitHub) are reached
// through wardcase.
//
//nolint:gochecknoglobals // read-only allowlist
var agentObservabilityTools = []string{
	"get_alerts", "get_database_stats", "get_job_stats", "get_logs",
	"get_notification_settings", "get_oauth_connections",
	"get_project_issues_by_status", "get_slow_transactions",
	"get_storage_stats", "get_usage_stats", "prom_query",
}

// agentMayObserve reports whether an agent holding apps may call the tool.
func agentMayObserve(apps []string, tool string) bool {
	return slices.Contains(apps, ObservabilityGrant) &&
		slices.Contains(agentObservabilityTools, tool)
}

// CanObserve reports whether the caller may use the observability tool: an
// admin, the service role, or an agent granted it.
func CanObserve(ctx context.Context, tool string) bool {
	user := contexttools.GetValue[domain.User](ctx, constants.UserContextKey)
	if user == nil {
		return false
	}
	switch user.Role {
	case domain.RoleAdmin, domain.RoleService:
		return true
	case domain.RoleAgent:
		return agentMayObserve(user.AppAccess, tool)
	case domain.RoleUser:
		return false
	}
	return false
}
