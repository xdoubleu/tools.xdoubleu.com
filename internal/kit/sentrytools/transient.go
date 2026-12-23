package sentrytools

import (
	"errors"
	"net/http"
	"regexp"

	"golang.org/x/oauth2"
)

var gatewayStatusRe = regexp.MustCompile(`\bstatus 50[234]\b`)

// IsTransientUpstream reports whether err is a single upstream gateway outage
// (502/503/504, or an OAuth token fetch failing with one) that is not worth a
// Sentry event.
func IsTransientUpstream(err error) bool {
	if err == nil {
		return false
	}
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && re.Response != nil {
		switch re.Response.StatusCode {
		case http.StatusBadGateway,
			http.StatusServiceUnavailable,
			http.StatusGatewayTimeout:
			return true
		}
	}
	return gatewayStatusRe.MatchString(err.Error())
}
