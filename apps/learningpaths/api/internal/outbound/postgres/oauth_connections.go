package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/oauthconn"
)

// OAuthConnectionsRepository stores one encrypted OAuth connection per
// (user, provider) in learningpaths.oauth_connections, separate from the
// provider-keyed global.oauth_connections.
type OAuthConnectionsRepository struct {
	db     postgres.DB
	sealer *crypto.Sealer
}

func NewOAuthConnectionsRepository(
	db postgres.DB, sealer *crypto.Sealer,
) *OAuthConnectionsRepository {
	return &OAuthConnectionsRepository{db: db, sealer: sealer}
}

type oauthConnectionRow struct {
	accessToken    []byte
	refreshToken   []byte
	expiresAt      *time.Time
	connectedAt    time.Time
	updatedAt      time.Time
	requestedScope *string
}

// Get returns the decrypted token and metadata for (userID, provider), or
// database.ErrResourceNotFound if not connected.
func (r *OAuthConnectionsRepository) Get(
	ctx context.Context, userID string, provider shareddomain.OAuthProvider,
) (*oauth2.Token, *shareddomain.OAuthConnection, error) {
	got, err := sqlc.New(r.db).GetOAuthConnection(
		ctx,
		sqlc.GetOAuthConnectionParams{UserID: userID, Provider: string(provider)},
	)
	if err != nil {
		return nil, nil, postgres.PgxErrorToHTTPError(err)
	}
	row := oauthConnectionRow{
		accessToken:    got.AccessToken,
		refreshToken:   got.RefreshToken,
		expiresAt:      timestamptzPtr(got.ExpiresAt),
		connectedAt:    got.ConnectedAt.Time,
		updatedAt:      got.UpdatedAt.Time,
		requestedScope: textPtr(got.RequestedScope),
	}

	tok, err := oauthconn.UnsealToken(
		r.sealer, row.accessToken, row.refreshToken, row.expiresAt,
	)
	if err != nil {
		return nil, nil, err
	}

	return tok, rowToConnection(provider, userID, row), nil
}

// Upsert stores a token for (userID, provider), replacing any existing one.
// requestedScope is recorded for oauthconn.ScopesAreStale.
func (r *OAuthConnectionsRepository) Upsert(
	ctx context.Context,
	userID string,
	provider shareddomain.OAuthProvider,
	tok *oauth2.Token,
	requestedScope string,
) error {
	access, refresh, err := oauthconn.SealToken(r.sealer, tok)
	if err != nil {
		return err
	}

	err = sqlc.New(r.db).UpsertOAuthConnection(ctx, sqlc.UpsertOAuthConnectionParams{
		UserID:         userID,
		Provider:       string(provider),
		AccessToken:    access,
		RefreshToken:   refresh,
		ExpiresAt:      toTimestamptz(expiryPtr(tok)),
		RequestedScope: pgtype.Text{String: requestedScope, Valid: true},
	})
	return err
}

// UpdateToken stores a refreshed token, preserving connected_at.
func (r *OAuthConnectionsRepository) UpdateToken(
	ctx context.Context,
	userID string,
	provider shareddomain.OAuthProvider,
	tok *oauth2.Token,
) error {
	access, refresh, err := oauthconn.SealToken(r.sealer, tok)
	if err != nil {
		return err
	}

	err = sqlc.New(r.db).UpdateOAuthToken(ctx, sqlc.UpdateOAuthTokenParams{
		UserID:       userID,
		Provider:     string(provider),
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresAt:    toTimestamptz(expiryPtr(tok)),
	})
	return err
}

// Delete removes userID's connection to provider, if any.
func (r *OAuthConnectionsRepository) Delete(
	ctx context.Context, userID string, provider shareddomain.OAuthProvider,
) error {
	err := sqlc.New(r.db).DeleteOAuthConnection(
		ctx,
		sqlc.DeleteOAuthConnectionParams{
			UserID: userID, Provider: string(provider),
		},
	)
	return err
}

// GetStatus returns connection metadata without the token, or
// database.ErrResourceNotFound if not connected.
func (r *OAuthConnectionsRepository) GetStatus(
	ctx context.Context, userID string, provider shareddomain.OAuthProvider,
) (*shareddomain.OAuthConnection, error) {
	got, err := sqlc.New(r.db).GetOAuthConnectionStatus(
		ctx,
		sqlc.GetOAuthConnectionStatusParams{
			UserID: userID, Provider: string(provider),
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	row := oauthConnectionRow{ //nolint:exhaustruct // token fields not read here
		connectedAt:    got.ConnectedAt.Time,
		updatedAt:      got.UpdatedAt.Time,
		requestedScope: textPtr(got.RequestedScope),
	}
	return rowToConnection(provider, userID, row), nil
}

// Status is GetStatus for the user's Todoist connection; it satisfies the
// todoistConnections interface the service depends on.
func (r *OAuthConnectionsRepository) Status(
	ctx context.Context, userID string,
) (*shareddomain.OAuthConnection, error) {
	return r.GetStatus(ctx, userID, shareddomain.OAuthProviderTodoist)
}

// TodoistUserIDs lists every user with a Todoist connection.
func (r *OAuthConnectionsRepository) TodoistUserIDs(
	ctx context.Context,
) ([]string, error) {
	userIDs, err := sqlc.New(r.db).ListTodoistUserIDs(
		ctx, string(shareddomain.OAuthProviderTodoist),
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return userIDs, nil
}

// ForUser binds userID so the repository structurally satisfies oauthconn's
// provider-only connectionStore interface for that user.
func (r *OAuthConnectionsRepository) ForUser(userID string) oauthconn.Store {
	return UserScopedOAuthStore{repo: r, userID: userID}
}

// UserScopedOAuthStore is OAuthConnectionsRepository bound to one userID.
type UserScopedOAuthStore struct {
	repo   *OAuthConnectionsRepository
	userID string
}

func (u UserScopedOAuthStore) Get(
	ctx context.Context, provider shareddomain.OAuthProvider,
) (*oauth2.Token, *shareddomain.OAuthConnection, error) {
	return u.repo.Get(ctx, u.userID, provider)
}

func (u UserScopedOAuthStore) UpdateToken(
	ctx context.Context, provider shareddomain.OAuthProvider, tok *oauth2.Token,
) error {
	return u.repo.UpdateToken(ctx, u.userID, provider, tok)
}

func rowToConnection(
	provider shareddomain.OAuthProvider, userID string, row oauthConnectionRow,
) *shareddomain.OAuthConnection {
	//nolint:exhaustruct // GrantedScope/Config not tracked here
	conn := &shareddomain.OAuthConnection{
		Provider: provider,
		// Per-user table: the owner is always who connected it.
		ConnectedBy: userID,
		ConnectedAt: row.connectedAt,
		UpdatedAt:   row.updatedAt,
		ExpiresAt:   row.expiresAt,
	}
	if row.requestedScope != nil {
		conn.RequestedScope = *row.requestedScope
	}
	return conn
}

func expiryPtr(tok *oauth2.Token) *time.Time {
	if tok.Expiry.IsZero() {
		return nil
	}
	return &tok.Expiry
}
