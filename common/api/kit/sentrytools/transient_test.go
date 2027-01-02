package sentrytools_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/common/api/kit/sentrytools"
)

func TestIsTransientUpstream(t *testing.T) {
	oauthErr := func(code int) error {
		return fmt.Errorf("x: %w", &oauth2.RetrieveError{
			Response: &http.Response{StatusCode: code},
			Body:     nil, ErrorCode: "", ErrorDescription: "", ErrorURI: "",
		})
	}
	assert.False(t, sentrytools.IsTransientUpstream(nil))
	assert.True(t, sentrytools.IsTransientUpstream(errors.New("github: status 503")))
	assert.True(t, sentrytools.IsTransientUpstream(errors.New("check-runs: status 502")))
	assert.True(t, sentrytools.IsTransientUpstream(oauthErr(503)))
	assert.False(t, sentrytools.IsTransientUpstream(oauthErr(400)))
	assert.False(t, sentrytools.IsTransientUpstream(errors.New("status 500")))
	assert.False(t, sentrytools.IsTransientUpstream(errors.New("boom")))
}
