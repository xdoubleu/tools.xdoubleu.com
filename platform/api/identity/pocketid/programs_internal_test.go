package pocketid

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/domain"
)

// program is one program's token, what Pocket ID says about it, and the person.
type program struct {
	token ProgramToken
	who   Identity
	err   error
	asked int
	delay time.Duration

	linkErr   error
	activeErr error
}

func (p *program) ReadToken(_ context.Context, raw string) (ProgramToken, error) {
	if raw != "token" {
		return ProgramToken{}, errDown
	}
	return p.token, nil
}

func (p *program) WhoGave(ctx context.Context, _ string) (Identity, error) {
	p.asked++
	select {
	case <-time.After(p.delay):
	case <-ctx.Done():
		return p.who, ctx.Err()
	}
	return p.who, p.err
}

func (p *program) UserFor(context.Context, string) (string, error) {
	return "u", p.linkErr
}

func (p *program) Link(context.Context, string, Identity) error { return nil }

func (p *program) ActiveUser(_ context.Context, id string) (*domain.User, error) {
	//nolint:exhaustruct //what the person has here must not count
	return &domain.User{
		ID: id, Role: domain.RoleAdmin,
		AppAccess: []string{"trains"}, WriteAccess: []string{"trains"},
	}, p.activeErr
}

// allowed is a program with these permissions, for a person in these groups.
func allowed(scopes, groups []string) (*program, *Programs) {
	p := &program{ //nolint:exhaustruct //zero values are a healthy Pocket ID
		token: ProgramToken{
			Subject: "s", Scopes: append([]string{openIDScope, groupsScope}, scopes...),
			Expiry: time.Now().Add(time.Hour),
		},
		who: Identity{ //nolint:exhaustruct //the rest isn't read
			Subject: "s", Groups: groups,
		},
	}
	return p, NewPrograms(p, p, p, func() []string {
		return []string{"food", "books", "trains"}
	}, logging.NewNopLogger())
}

func TestAProgramMayDoOnlyWhatBothAllow(t *testing.T) {
	for name, tc := range map[string]struct {
		scopes, groups, open, write []string
		role                        domain.Role
	}{
		"read only": {
			[]string{"food:read"}, []string{"food"},
			[]string{"food"}, []string{}, domain.RoleUser,
		},
		"writing includes reading": {
			[]string{"food:write"}, []string{"food"},
			[]string{"food"}, []string{"food"}, domain.RoleUser,
		},
		"the person isn't in the group": {
			[]string{"books:write", "books_admin:write", "tools_admin:read"},
			[]string{"food"}, []string{}, []string{}, domain.RoleUser,
		},
		"the program didn't get the permission": {
			nil, []string{"food", "books_admin", AdminGroup},
			[]string{}, []string{}, domain.RoleUser,
		},
		"managing": {
			[]string{"books:write", "books_admin:write", "tools_admin:read"},
			[]string{"books", "books_admin", AdminGroup},
			[]string{"books", "books_admin"}, []string{"books"}, domain.RoleAdmin,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, programs := allowed(tc.scopes, tc.groups)
			user, err := programs.ResolveToken(t.Context(), "token")
			require.NoError(t, err)
			assert.True(t, user.Program)
			assert.Equal(t, tc.open, user.AppAccess)
			assert.Equal(t, tc.write, user.WriteAccess)
			assert.Equal(t, tc.role, user.Role)
		})
	}
}

func TestAProgramIsRefused(t *testing.T) {
	for name, change := range map[string]func(p *program){
		"without groups": func(p *program) { p.token.Scopes = []string{openIDScope} },
		"without openid": func(p *program) { p.token.Scopes = []string{groupsScope} },
		"withdrawn":      func(p *program) { p.err = ErrRefused },
		"unreachable":    func(p *program) { p.err = errDown },
		"someone else":   func(p *program) { p.who.Subject = "other" },
		"not linked":     func(p *program) { p.linkErr = ErrNotLinked },
		"deactivated":    func(p *program) { p.activeErr = errDown },
	} {
		t.Run(name, func(t *testing.T) {
			p, programs := allowed([]string{"food:read"}, []string{"food"})
			change(p)
			_, err := programs.ResolveToken(t.Context(), "token")
			require.Error(t, err)
		})
	}
	_, programs := allowed(nil, nil)
	_, err := programs.ResolveToken(t.Context(), "forged")
	require.ErrorIs(t, err, errDown)
}

func TestWithdrawnProgramAccessCountsWithinSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, programs := allowed([]string{"food:read"}, []string{"food"})
		_, err := programs.ResolveToken(t.Context(), "token")
		require.NoError(t, err)
		p.err = ErrRefused
		_, err = programs.ResolveToken(t.Context(), "token")
		require.NoError(t, err, "asked a moment ago")

		time.Sleep(askEvery)
		_, err = programs.ResolveToken(t.Context(), "token")
		require.ErrorIs(t, err, ErrRefused)

		// Pocket ID going down doesn't bring the old answer back.
		p.err = errDown
		time.Sleep(askEvery)
		_, err = programs.ResolveToken(t.Context(), "token")
		require.ErrorIs(t, err, errDown)
	})
}

func TestProgramsGoOnForAWhileWithoutPocketID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, programs := allowed([]string{"food:read"}, []string{"food"})
		_, err := programs.ResolveToken(t.Context(), "token")
		require.NoError(t, err)

		p.err = errDown
		time.Sleep(trustFor - time.Second)
		user, err := programs.ResolveToken(t.Context(), "token")
		require.NoError(t, err)
		assert.Equal(t, []string{"food"}, user.AppAccess)

		time.Sleep(askEvery)
		_, err = programs.ResolveToken(t.Context(), "token")
		require.ErrorIs(t, err, errDown)
	})
}

func TestAProgramsRequestsAtOnceAskOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, programs := allowed([]string{"food:read"}, []string{"food"})
		p.delay = time.Second
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				_, err := programs.ResolveToken(t.Context(), "token")
				assert.NoError(t, err)
			})
		}
		wg.Wait()
		assert.Equal(t, 1, p.asked)
	})
}

func TestEndedTokensAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, programs := allowed(nil, nil)
		_, err := programs.ResolveToken(t.Context(), "token")
		require.NoError(t, err)
		require.Len(t, programs.known, 1)

		time.Sleep(2 * time.Hour)
		programs.remember([32]byte{1}, programAnswer{ //nolint:exhaustruct //any other
			expiry: time.Now().Add(time.Hour), err: errors.New("x"),
		})
		assert.Len(t, programs.known, 1)
		assert.Equal(t, 1, p.asked)
	})
}

func TestScopesNameEveryPermission(t *testing.T) {
	_, programs := allowed(nil, nil)
	assert.Equal(t, []string{
		"openid", "groups", "offline_access",
		"food:read", "food:write", "books:read", "books:write",
		"trains:read", "trains:write",
		"books_admin:write", "factory_admin:write", "tools_admin:read",
	}, programs.Scopes())
}
