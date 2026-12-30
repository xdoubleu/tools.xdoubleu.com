package movies

import (
	"errors"
	"testing"

	"tools.xdoubleu.com/kit/api/logging"
	iapp "tools.xdoubleu.com/platform/api/app"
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
