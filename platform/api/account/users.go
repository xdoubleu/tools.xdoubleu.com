package account

import (
	"context"

	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/domain"
)

type AppUsersRepository struct {
	db postgres.DB
}

func NewAppUsersRepository(db postgres.DB) *AppUsersRepository {
	return &AppUsersRepository{db: db}
}

func (r *AppUsersRepository) Upsert(ctx context.Context, id, email string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO global.app_users (id, email, last_seen)
		VALUES ($1, $2, now())
		ON CONFLICT (id) DO UPDATE SET
			email     = EXCLUDED.email,
			last_seen = now()
	`, id, email)
	return err
}

func (r *AppUsersRepository) GetAll(ctx context.Context) ([]domain.User, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, email, role FROM global.app_users
		WHERE role NOT IN ('service', 'agent')
		ORDER BY last_seen DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []domain.User
	for rows.Next() {
		var u domain.User
		u.AppAccess = []string{}
		if err = rows.Scan(&u.ID, &u.Email, &u.Role); err != nil {
			return nil, err
		}
		users = append(users, u)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}

func (r *AppUsersRepository) GetByID(
	ctx context.Context,
	id string,
) (*domain.User, error) {
	var u domain.User
	u.AppAccess = []string{}
	u.WriteAccess = []string{}

	err := r.db.QueryRow(ctx, `
		SELECT u.id, u.email, u.role, COALESCE(u.display_name, ''),
		       COALESCE(array_agg(a.app_name) FILTER (WHERE a.app_name IS NOT NULL), '{}'),
		       COALESCE(array_agg(a.app_name) FILTER (WHERE a.level = 'write'), '{}'),
		       COALESCE((
		           SELECT g.principal_user_id::text FROM global.agent_accounts g
		           WHERE g.user_id::text = u.id AND g.revoked_at IS NULL AND g.job_id IS NULL
		           LIMIT 1
		       ), '')
		FROM global.app_users u
		LEFT JOIN global.app_access a ON a.user_id = u.id
		WHERE u.id = $1
		GROUP BY u.id, u.email, u.role, u.display_name
	`, id).Scan(
		&u.ID, &u.Email, &u.Role, &u.DisplayName, &u.AppAccess, &u.WriteAccess,
		&u.PrincipalID,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	return &u, nil
}

// SetDisplayName sets the user's public profile display name.
func (r *AppUsersRepository) SetDisplayName(
	ctx context.Context,
	userID, displayName string,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE global.app_users SET display_name = $2 WHERE id = $1`,
		userID, displayName,
	)
	return err
}

// GetTabPins returns the apps pinned to the phone tab bar, in order. The bool is
// false when the user never chose, so the web falls back to its defaults.
func (r *AppUsersRepository) GetTabPins(
	ctx context.Context,
	userID string,
) ([]string, bool, error) {
	var pins []string
	err := r.db.QueryRow(ctx,
		`SELECT tab_pins FROM global.app_users WHERE id = $1`, userID,
	).Scan(&pins)
	if err != nil {
		return nil, false, postgres.PgxErrorToHTTPError(err)
	}
	return pins, pins != nil, nil
}

// SetTabPins stores the apps pinned to the phone tab bar, replacing any earlier
// choice. An empty (non-nil) list is a deliberate "none".
func (r *AppUsersRepository) SetTabPins(
	ctx context.Context,
	userID string,
	pins []string,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE global.app_users SET tab_pins = $2 WHERE id = $1`,
		userID, pins,
	)
	return err
}

func (r *AppUsersRepository) GetAllWithAccess(
	ctx context.Context,
) ([]domain.User, error) {
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.email, u.role, COALESCE(u.display_name, ''),
		       COALESCE(array_agg(a.app_name) FILTER (WHERE a.app_name IS NOT NULL), '{}')
		FROM global.app_users u
		LEFT JOIN global.app_access a ON a.user_id = u.id
		WHERE u.role <> 'agent'
		  AND NOT EXISTS (
			SELECT 1 FROM auth.users a2
			WHERE a2.id::text = u.id AND a2.deactivated_at IS NOT NULL
		  )
		GROUP BY u.id, u.email, u.role
		ORDER BY u.email
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []domain.User
	for rows.Next() {
		var u domain.User
		u.AppAccess = []string{}
		err = rows.Scan(&u.ID, &u.Email, &u.Role, &u.DisplayName, &u.AppAccess)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}

	return users, rows.Err()
}

func (r *AppUsersRepository) SetRole(
	ctx context.Context,
	userID string,
	role domain.Role,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE global.app_users SET role = $2 WHERE id = $1 AND role <> 'agent'`,
		userID, role,
	)
	return err
}

// Agent access levels; AgentNoAccess revokes the grant.
const (
	AgentNoAccess = "none"
	AgentRead     = "read"
	AgentWrite    = "write"
)

// SetAgentAppAccess grants a standing agent an app at AgentRead or AgentWrite,
// or revokes it with AgentNoAccess. A person, a job's own account and a revoked
// account hold no agent grants: the bool is false, and nothing changes, when
// userID is not an active standing agent. The account row is locked for the
// write, so it can't race a revoke.
func (r *AppUsersRepository) SetAgentAppAccess(
	ctx context.Context,
	userID, appName, level string,
) (bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var found bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM global.agent_accounts
			WHERE user_id::text = $1 AND job_id IS NULL AND revoked_at IS NULL
			FOR UPDATE
		)`, userID).Scan(&found)
	if err != nil || !found {
		return false, err
	}

	if level == AgentNoAccess {
		_, err = tx.Exec(ctx,
			`DELETE FROM global.app_access WHERE user_id = $1 AND app_name = $2`,
			userID, appName,
		)
	} else {
		_, err = tx.Exec(ctx, `
			INSERT INTO global.app_access (user_id, app_name, level)
			VALUES ($1, $2, $3)
			ON CONFLICT (user_id, app_name) DO UPDATE SET level = EXCLUDED.level`,
			userID, appName, level,
		)
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (r *AppUsersRepository) SetAppAccess(
	ctx context.Context,
	userID, appName string,
	grant bool,
) error {
	var err error
	if grant {
		_, err = r.db.Exec(
			ctx,
			`INSERT INTO global.app_access (user_id, app_name)
			SELECT id, $2 FROM global.app_users
			WHERE id = $1 AND role <> 'agent'
			ON CONFLICT DO NOTHING`,
			userID,
			appName,
		)
	} else {
		_, err = r.db.Exec(ctx,
			`DELETE FROM global.app_access WHERE user_id = $1 AND app_name = $2`,
			userID, appName,
		)
	}
	return err
}

// SetPersonAccess makes a person's role and apps what Pocket ID's groups say.
// Apps outside known keep their grant; agent and service accounts are untouched.
func (r *AppUsersRepository) SetPersonAccess(
	ctx context.Context,
	userID string,
	admin bool,
	granted, known []string,
) error {
	role := domain.RoleUser
	if admin {
		role = domain.RoleAdmin
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE global.app_users SET role = $2
		WHERE id = $1 AND role IN ('admin', 'user')`, userID, role)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `
		DELETE FROM global.app_access
		WHERE user_id = $1 AND app_name = ANY($3) AND app_name <> ALL($2)`,
		userID, granted, known)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO global.app_access (user_id, app_name)
		SELECT $1, unnest($2::text [])
		ON CONFLICT DO NOTHING`, userID, granted)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
