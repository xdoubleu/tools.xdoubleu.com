package obs

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"

	observabilityv1 "tools.xdoubleu.com/gen/observability/v1"
)

// WindowArgs/NoArgs are structs so their JSON schema is an object, as MCP
// requires.
type WindowArgs struct {
	WindowDays int32 `json:"window_days,omitempty" jsonschema:"days to look back"`
}

type NoArgs struct{}

// projectIssuesByStatusArgs is the input for get_project_issues_by_status.
type projectIssuesByStatusArgs struct {
	ProjectNumber int32  `json:"project_number"   jsonschema:"board number (required)"`
	Status        string `json:"status,omitempty" jsonschema:"e.g. Ready"`
}

// promQueryArgs is the input for prom_query.
type promQueryArgs struct {
	Query string `json:"query" jsonschema:"a PromQL expression, e.g. up{job='api'}"`
}

// logsArgs is the input for get_logs. Empty fields match any.
type logsArgs struct {
	Source   string `json:"source,omitempty"    jsonschema:"api, web or web-client"`
	MinLevel string `json:"min_level,omitempty" jsonschema:"min DEBUG|INFO|WARN|ERROR"`
	Since    string `json:"since,omitempty"     jsonschema:"RFC3339, inclusive"`
	Until    string `json:"until,omitempty"     jsonschema:"RFC3339, exclusive"`
	Contains string `json:"contains,omitempty"  jsonschema:"substring of message or attrs"`
}

// RegisterMCPTools registers the admin observability tools on srv. Most wrap
// shared ObservabilityService methods; prom_query and get_grafana_alerts proxy
// Prometheus/Grafana directly.
func RegisterMCPTools(srv *mcp.Server, deps *Deps) {
	h := &obsConnectHandler{deps: deps}

	addObsTool(srv, "get_job_stats",
		"Background job run statistics and recent runs (global.job_runs).",
		func(ctx context.Context, a WindowArgs) (proto.Message, error) {
			return h.jobStats(ctx, a.WindowDays)
		})
	addObsTool(srv, "get_usage_stats",
		"Per-day request counts and response bytes by app and endpoint "+
			"(global.usage_daily). Bytes measure what left the api, a proxy "+
			"for what it read out of the database — sort by it to find the "+
			"endpoints driving database egress.",
		func(ctx context.Context, a WindowArgs) (proto.Message, error) {
			return h.usageStats(ctx, a.WindowDays)
		})
	addObsTool(srv, "get_storage_stats",
		"Latest R2 object-store snapshot plus recent history.",
		func(ctx context.Context, _ NoArgs) (proto.Message, error) {
			return h.storageStats(ctx)
		})
	addObsTool(srv, "get_database_stats",
		"Total database size and per-schema sizes (live pg_* queries). "+
			"Growth-over-time now lives in Grafana/Prometheus — use prom_query "+
			"(e.g. pg_database_size_bytes via postgres_exporter) for a trend.",
		func(ctx context.Context, _ NoArgs) (proto.Message, error) {
			return h.databaseStats(ctx)
		})
	addObsTool(srv, "get_oauth_connections",
		"Connection state of each external provider (GitHub, Sentry, "+
			"DigitalOcean), with the scopes each connection was authorized "+
			"with, the scopes the provider echoed back, and the scopes "+
			"required today — the three that explain a provider reporting "+
			"itself not connected.",
		func(ctx context.Context, _ NoArgs) (proto.Message, error) {
			return h.oauthConnections(ctx)
		})
	addObsTool(srv, "get_slow_transactions",
		"Slow API endpoints/pages: currently-slowest transactions (live from "+
			"Sentry) plus ones regressing over time (from stored history).",
		func(ctx context.Context, _ NoArgs) (proto.Message, error) {
			return h.slowTransactions(ctx)
		})
	registerAlertMCPTools(srv, h)
}

// registerAlertMCPTools registers get_logs, get_notification_settings and
// prom_query (split out for the function-length lint).
func registerAlertMCPTools(srv *mcp.Server, h *obsConnectHandler) {
	addObsTool(srv, "get_logs",
		"Application logs forwarded from api and web, newest first, at most "+
			"1000 per call (default: last 30 days). Filter by source, min_level "+
			"(at least), since/until, and a contains substring over message "+
			"and attrs; page back by passing the oldest occurred_at as until.",
		func(ctx context.Context, a logsArgs) (proto.Message, error) {
			return h.logs(ctx, &observabilityv1.GetLogsRequest{
				Source:   a.Source,
				MinLevel: a.MinLevel,
				Since:    a.Since,
				Until:    a.Until,
				Contains: a.Contains,
			})
		})
	addObsTool(srv, "get_notification_settings",
		"Per-source enabled/disabled state of the email notifications "+
			"WeeklyDigestJob sends (unhealthy_feeds, open_feed_items) — "+
			"explains why an expected notification email didn't go out.",
		func(ctx context.Context, _ NoArgs) (proto.Message, error) {
			return h.notificationSettings(ctx)
		})
	registerPromQueryMCPTool(srv, h.deps)
	registerGrafanaAlertsMCPTool(srv, h.deps)
	addObsToolWithDefaults(srv, "get_project_issues_by_status",
		"Open issues on the configured repository owner's GitHub Projects "+
			"(v2) board whose Status column matches the given name (e.g. "+
			"\"Ready\"). The generic GitHub MCP server can't resolve custom "+
			"fields on a personal (user-owned) project board, so this is the "+
			"only way to answer \"which issues are in column X\". "+
			"project_number is required — pass the board's number explicitly "+
			"(there is no configured default).",
		func(ctx context.Context, a projectIssuesByStatusArgs) (proto.Message, error) {
			return h.projectIssuesByStatus(ctx, a.ProjectNumber, a.Status)
		})
}
