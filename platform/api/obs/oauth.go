package obs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	observabilityv1 "tools.xdoubleu.com/gen/observability/v1"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/oauthconn"
)

// allOAuthProviders lists every provider the admin UI shows a card for.
//
//nolint:gochecknoglobals // fixed provider list, not runtime-configurable
var allOAuthProviders = []domain.OAuthProvider{
	domain.OAuthProviderGithub,
	domain.OAuthProviderSentry,
}

func (h *obsConnectHandler) ListOAuthConnections(
	ctx context.Context,
	_ *observabilityv1.ListOAuthConnectionsRequest,
) (*observabilityv1.ListOAuthConnectionsResponse, error) {
	if err := RequireFactoryAdmin(ctx); err != nil {
		return nil, err
	}

	res, err := h.oauthConnections(ctx)
	if err != nil {
		return nil, err
	}
	return res, nil
}

// oauthConnections builds each provider's status for Connect and MCP.
func (h *obsConnectHandler) oauthConnections(
	ctx context.Context,
) (*observabilityv1.ListOAuthConnectionsResponse, error) {
	connections, err := h.deps.OAuthConnRepo.List(ctx)
	if err != nil {
		return nil, err
	}

	byProvider := make(
		map[domain.OAuthProvider]domain.OAuthConnection,
		len(connections),
	)
	for _, c := range connections {
		byProvider[c.Provider] = c
	}

	statuses := make([]*observabilityv1.OAuthConnectionStatus, len(allOAuthProviders))
	for i, provider := range allOAuthProviders {
		required := strings.Join(h.requiredScopes(provider), " ")

		conn, ok := byProvider[provider]
		if !ok || h.scopeIsStale(&conn) {
			status := &observabilityv1.OAuthConnectionStatus{
				Provider:      string(provider),
				Connected:     false,
				RequiredScope: required,
			}
			if ok {
				// Report the stale scope so the mismatch is visible.
				status.RequestedScope = conn.RequestedScope
				status.GrantedScope = conn.GrantedScope
			}
			statuses[i] = status
			continue
		}
		statuses[i] = &observabilityv1.OAuthConnectionStatus{
			Provider:       string(provider),
			Connected:      true,
			ConnectedBy:    h.resolveConnectedBy(ctx, conn.ConnectedBy),
			ConnectedAt:    conn.ConnectedAt.Format(time.RFC3339),
			ExpiresAt:      formatExpiresAt(conn.ExpiresAt),
			Config:         ProtoProviderConfig(provider, conn.Config),
			RequestedScope: conn.RequestedScope,
			GrantedScope:   conn.GrantedScope,
			RequiredScope:  required,
		}
	}

	return &observabilityv1.ListOAuthConnectionsResponse{
		Connections: statuses,
	}, nil
}

// scopeIsStale reports whether a connection lacks scopes the provider now
// requires; it's then shown as not connected so "Connect" is the fix.
func (h *obsConnectHandler) scopeIsStale(conn *domain.OAuthConnection) bool {
	return oauthconn.ScopesAreStale(conn, h.requiredScopes(conn.Provider))
}

// requiredScopes is the provider's current scopes, or nil without OAuth config.
func (h *obsConnectHandler) requiredScopes(
	provider domain.OAuthProvider,
) []string {
	def, ok := oauthProviderConfig(string(provider))
	if !ok {
		return nil
	}
	return def.conf(h.deps.Config).Scopes
}

// resolveConnectedBy maps a user ID to email, falling back to the ID.
func (h *obsConnectHandler) resolveConnectedBy(
	ctx context.Context,
	userID string,
) string {
	user, err := h.deps.AppUsersRepo.GetByID(ctx, userID)
	if err != nil || user == nil {
		return userID
	}
	return user.Email
}

func formatExpiresAt(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func (h *obsConnectHandler) DisconnectOAuthConnection(
	ctx context.Context,
	req *observabilityv1.DisconnectOAuthConnectionRequest,
) (*observabilityv1.DisconnectOAuthConnectionResponse, error) {
	if err := RequireFactoryAdmin(ctx); err != nil {
		return nil, err
	}

	provider := domain.OAuthProvider(req.GetProvider())
	if err := h.deps.OAuthConnRepo.Delete(ctx, provider); err != nil {
		h.deps.Logger.WarnContext(ctx, "failed to delete oauth connection",
			slog.String("provider", string(provider)), slog.Any("error", err))
		return nil, err
	}

	return &observabilityv1.DisconnectOAuthConnectionResponse{}, nil
}

// githubConfigJSON/sentryConfigJSON mirror the private config shapes in
// internal/{github,sentryapi}/client.go; keep them in sync.
type githubConfigJSON struct {
	Repo string `json:"repo"`
}

type sentryConfigJSON struct {
	Org      string   `json:"org"`
	Projects []string `json:"projects"`
}

// ProtoProviderConfig decodes stored config into the proto oneof, or nil.
func ProtoProviderConfig(
	provider domain.OAuthProvider, raw json.RawMessage,
) *observabilityv1.ProviderConfig {
	if len(raw) == 0 {
		return nil
	}

	switch provider {
	case domain.OAuthProviderGithub:
		var cfg githubConfigJSON
		if json.Unmarshal(raw, &cfg) != nil || cfg.Repo == "" {
			return nil
		}
		return &observabilityv1.ProviderConfig{
			Config: &observabilityv1.ProviderConfig_Github{
				Github: &observabilityv1.GithubConfig{Repo: cfg.Repo},
			},
		}
	case domain.OAuthProviderSentry:
		var cfg sentryConfigJSON
		if json.Unmarshal(raw, &cfg) != nil || cfg.Org == "" {
			return nil
		}
		return &observabilityv1.ProviderConfig{
			Config: &observabilityv1.ProviderConfig_Sentry{
				Sentry: &observabilityv1.SentryConfig{
					Org: cfg.Org, Projects: cfg.Projects,
				},
			},
		}
	case domain.OAuthProviderTodoist:
		// Todoist connections live in learningpaths.oauth_connections, never here.
		return nil
	default:
		return nil
	}
}

// GetProviderOptions lists a connected provider's pickable identifiers.
func (h *obsConnectHandler) GetProviderOptions(
	ctx context.Context,
	req *observabilityv1.GetProviderOptionsRequest,
) (*observabilityv1.GetProviderOptionsResponse, error) {
	if err := RequireFactoryAdmin(ctx); err != nil {
		return nil, err
	}

	var (
		resp *observabilityv1.GetProviderOptionsResponse
		err  error
	)

	switch domain.OAuthProvider(req.GetProvider()) {
	case domain.OAuthProviderGithub:
		resp, err = h.githubOptions(ctx)
	case domain.OAuthProviderSentry:
		resp, err = h.sentryOptions(ctx, req.GetSentryOrg())
	// Todoist connections live in learningpaths.oauth_connections, never here.
	case domain.OAuthProviderTodoist:
		fallthrough
	default:
		return nil, connect.NewError(
			connect.CodeInvalidArgument, "unknown provider",
		)
	}
	if err != nil {
		return nil, err
	}

	return resp, nil
}

func (h *obsConnectHandler) githubOptions(
	ctx context.Context,
) (*observabilityv1.GetProviderOptionsResponse, error) {
	repos, err := h.deps.GithubClient.ListRepos(ctx)
	if err != nil {
		return nil, ProviderOptionsError(err)
	}

	resp := &observabilityv1.GetProviderOptionsResponse{}
	for _, r := range repos {
		resp.Repos = append(resp.Repos, r.FullName)
	}
	return resp, nil
}

func (h *obsConnectHandler) sentryOptions(
	ctx context.Context, org string,
) (*observabilityv1.GetProviderOptionsResponse, error) {
	resp := &observabilityv1.GetProviderOptionsResponse{}

	if org == "" {
		orgs, err := h.deps.SentryClient.ListOrgs(ctx)
		if err != nil {
			return nil, ProviderOptionsError(err)
		}
		for _, o := range orgs {
			resp.SentryOrgs = append(resp.SentryOrgs, o.Slug)
		}
		return resp, nil
	}

	projects, err := h.deps.SentryClient.ListProjects(ctx, org)
	if err != nil {
		return nil, ProviderOptionsError(err)
	}
	for _, p := range projects {
		resp.SentryProjects = append(resp.SentryProjects, p.Slug)
	}
	return resp, nil
}

// ProviderOptionsError maps "not connected" to a client error, not a 500.
func ProviderOptionsError(err error) error {
	if errors.Is(err, oauthconn.ErrNotConnected) {
		return connect.NewError(connect.CodeFailedPrecondition, err.Error()).WithCause(err)
	}
	if errors.Is(err, domain.ErrDecryptFailed) {
		return connect.NewError(connect.CodeFailedPrecondition,
			"this connection can no longer be decrypted and must be reconnected",
		)
	}
	return connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
}

// SetProviderConfig stores the admin-picked identifiers for a provider.
func (h *obsConnectHandler) SetProviderConfig(
	ctx context.Context,
	req *observabilityv1.SetProviderConfigRequest,
) (*observabilityv1.SetProviderConfigResponse, error) {
	if err := RequireFactoryAdmin(ctx); err != nil {
		return nil, err
	}

	provider := domain.OAuthProvider(req.GetProvider())

	raw, err := configJSON(provider, req.GetConfig())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error()).WithCause(err)
	}

	if setErr := h.deps.OAuthConnRepo.SetConfig(ctx, provider, raw); setErr != nil {
		h.deps.Logger.WarnContext(ctx, "failed to set oauth connection config",
			slog.String("provider", string(provider)), slog.Any("error", setErr))
		return nil, connect.NewError(connect.CodeInternal, setErr.Error()).WithCause(setErr)
	}

	return &observabilityv1.SetProviderConfigResponse{}, nil
}

// configJSON marshals the request's ProviderConfig to stored JSON, checking it
// matches provider.
func configJSON(
	provider domain.OAuthProvider, cfg *observabilityv1.ProviderConfig,
) ([]byte, error) {
	switch provider {
	case domain.OAuthProviderGithub:
		gh := cfg.GetGithub()
		if gh == nil || gh.GetRepo() == "" {
			return nil, errors.New("repo is required")
		}
		return json.Marshal(githubConfigJSON{Repo: gh.GetRepo()})
	case domain.OAuthProviderSentry:
		s := cfg.GetSentry()
		if s == nil || s.GetOrg() == "" || len(s.GetProjects()) == 0 {
			return nil, errors.New("org and at least one project are required")
		}
		return json.Marshal(
			sentryConfigJSON{Org: s.GetOrg(), Projects: s.GetProjects()},
		)
	// Todoist connections live in learningpaths.oauth_connections, never here.
	case domain.OAuthProviderTodoist:
		fallthrough
	default:
		return nil, errors.New("unknown provider")
	}
}
