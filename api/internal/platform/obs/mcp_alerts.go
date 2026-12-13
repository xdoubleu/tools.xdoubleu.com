package obs

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tools.xdoubleu.com/internal/platform/communication/httptools"
)

// alertsTimeout bounds one Prometheus rules call.
const alertsTimeout = httptools.UpstreamTimeout

// alertsArgs are get_alerts's optional arguments.
type alertsArgs struct {
	// RuleName restricts the response to the rule with this exact name.
	RuleName string `json:"rule_name,omitempty"`
}

// registerAlertsMCPTool registers get_alerts. The alert rules live in
// Prometheus and Alertmanager delivers them to the factory, so the rules
// endpoint is the same state the factory acts on. Proxies Prometheus's JSON.
func registerAlertsMCPTool(srv *mcp.Server, deps *Deps) {
	//nolint:exhaustruct // name/description are the only fields tools need
	mcp.AddTool(srv, &mcp.Tool{
		Name: "get_alerts",
		Description: "Returns Prometheus alert rules' current state " +
			"(inactive/pending/firing) with their labels (severity, routine), " +
			"annotations (summary, description) and active instances " +
			"(activeAt = since when), from Prometheus's /api/v1/rules. These " +
			"are the alerts Alertmanager delivers to the factory. Pass " +
			"rule_name to check one rule (\"is alert X firing?\") instead of " +
			"pulling every rule. Returns Prometheus's raw API JSON " +
			"({\"status\":\"success\",\"data\":{\"groups\":[...]}}), " +
			"filtered to groups containing the requested rule when rule_name " +
			"is set.",
	}, func(
		ctx context.Context,
		_ *mcp.CallToolRequest,
		args alertsArgs,
	) (*mcp.CallToolResult, any, error) {
		if err := RequireObservability(ctx, "get_alerts"); err != nil {
			return nil, nil, err
		}
		body, err := PromAlerts(ctx, deps.Config.PrometheusURL)
		if err == nil && args.RuleName != "" {
			body, err = FilterAlertRules(body, args.RuleName)
		}
		if err != nil {
			return nil, nil, err
		}
		//nolint:exhaustruct // only Content carries the tool output
		return &mcp.CallToolResult{
			//nolint:exhaustruct // TextContent needs only Text
			Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
		}, nil, nil
	})
}

// PromAlerts returns Prometheus's alerting-rules body.
func PromAlerts(ctx context.Context, prometheusURL string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, alertsTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(
		reqCtx, http.MethodGet, prometheusURL+"/api/v1/rules?type=alert", nil,
	)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	return io.ReadAll(resp.Body)
}

// FilterAlertRules keeps only groups containing ruleName, preserving the
// envelope. No match yields empty groups, not an error. Filtering is
// client-side; the endpoint has no rule filter.
func FilterAlertRules(body []byte, ruleName string) ([]byte, error) {
	// Groups stay raw JSON and are re-emitted untouched.
	var payload struct {
		Data struct {
			Groups []json.RawMessage `json:"groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}

	filtered := make([]json.RawMessage, 0, len(payload.Data.Groups))
	for _, group := range payload.Data.Groups {
		var rules struct {
			Rules []struct {
				Name string `json:"name"`
			} `json:"rules"`
		}
		if err := json.Unmarshal(group, &rules); err != nil {
			return nil, err
		}
		for _, rule := range rules.Rules {
			if rule.Name == ruleName {
				filtered = append(filtered, group)
				break
			}
		}
	}

	// Round-trip through a map so unmodeled envelope fields survive.
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	data, ok := envelope["data"].(map[string]any)
	if !ok {
		data = map[string]any{}
		envelope["data"] = data
	}
	data["groups"] = filtered

	return json.Marshal(envelope)
}
