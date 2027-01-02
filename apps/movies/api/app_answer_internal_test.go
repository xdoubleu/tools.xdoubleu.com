package movies

import (
	"errors"
	"testing"

	iapp "tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/kit/logging"
)

func TestAppAnswerHandlesErrors(t *testing.T) {
	ctx := t.Context()
	own := iapp.NewBadRequestError("bad")
	if err := appAnswer(ctx, logging.NewNopLogger(), own); err == nil {
		t.Fatal("HTTPError was not answered")
	}
	if err := appAnswer(ctx, logging.NewNopLogger(), errors.New("boom")); err == nil {
		t.Fatal("unknown error was not answered")
	}
}
