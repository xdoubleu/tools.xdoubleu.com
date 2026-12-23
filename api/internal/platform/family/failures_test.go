package family_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/family"
)

func TestGetInviteReturnsADatabaseFailure(t *testing.T) {
	injected := errors.New("injected")
	f := &testhelper.Fuse{Left: 0, Err: injected, Blown: false}
	repo := family.NewFamilyRepository(testhelper.FailingDB{DB: nil, Fuse: f})

	_, pending, err := repo.GetInvite(context.Background(), "u")

	assert.ErrorIs(t, err, injected)
	assert.False(t, pending)
}
