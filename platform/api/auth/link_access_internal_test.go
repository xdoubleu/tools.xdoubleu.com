package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/platform/api/domain"
)

// linkOwner is the stored user behind a link, and what Pocket ID says of them.
type linkOwner struct {
	appUsersStore

	apps      []string
	storeErr  error
	peopleErr error
}

func (o linkOwner) GetByID(context.Context, string) (*domain.User, error) {
	//nolint:exhaustruct // only the apps are read
	return &domain.User{AppAccess: o.apps}, o.storeErr
}

func (o linkOwner) Confirm(context.Context, string) error { return o.peopleErr }

func TestCanOpen(t *testing.T) {
	down := errors.New("down")
	//nolint:exhaustruct // each case names what differs
	for name, tc := range map[string]struct {
		owner linkOwner
		open  bool
		err   error
	}{
		"allowed":        {owner: linkOwner{apps: []string{"food"}}, open: true},
		"another app":    {owner: linkOwner{apps: []string{"books"}}},
		"unknown person": {owner: linkOwner{storeErr: database.ErrResourceNotFound}},
		"database down":  {owner: linkOwner{storeErr: down}, err: down},
		"not confirmed": {
			owner: linkOwner{apps: []string{"food"}, peopleErr: down}, err: down,
		},
	} {
		t.Run(name, func(t *testing.T) {
			//nolint:exhaustruct // only these two are used
			service := &LocalService{appUsersRepo: tc.owner, People: tc.owner}
			open, err := service.CanOpen(t.Context(), "owner", "food")
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.open, open)
		})
	}
}
