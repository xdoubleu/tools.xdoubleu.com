package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/platform/api/domain"
)

func TestAccess(t *testing.T) {
	tests := map[string]struct {
		role   domain.Role
		grants []string
		open   bool
		manage bool
	}{
		"an admin opens nothing by being one": {domain.RoleAdmin, nil, false, false},
		"the app's grant opens it": {
			domain.RoleUser, []string{"books"}, true, false,
		},
		"managing is a grant of its own": {
			domain.RoleUser, []string{"books_admin"}, false, true,
		},
		"another app's grants give nothing": {
			domain.RoleAdmin, []string{"factory", "factory_admin"}, false, false,
		},
		"an agent never manages": {
			domain.RoleAgent, []string{"books", "books_admin"}, true, false,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			//nolint:exhaustruct // only what decides on access
			user := domain.User{Role: tt.role, AppAccess: tt.grants}
			assert.Equal(t, tt.open, user.CanOpen("books"))
			assert.Equal(t, tt.manage, user.CanManage("books"))
		})
	}
}
