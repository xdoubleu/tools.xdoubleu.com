package sites

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
)

const (
	steamSignIn = "https://steamcommunity.com/openid/login"
	openID      = "http://specs.openid.net/auth/2.0"
	anyAccount  = openID + "/identifier_select"
	maxAnswer   = 4 << 10
)

var (
	errNotSteam = errors.New("not a valid answer of Steam")

	steamAccount = regexp.MustCompile(
		`^https://steamcommunity\.com/openid/id/([0-9]{17})$`,
	)
)

// steam signs in with OpenID 2.0, the only way Steam has. It gives no token: what
// an app needs is the ID of the account, and that stays the same.
type steam struct {
	address string
	client  *http.Client
}

// comeBack holds the state, since Steam has no other place for it. Steam signs
// this address.
func (s steam) comeBack(state string) string {
	return callback(s.address, domain.Steam) + "?" + url.Values{"state": {state}}.Encode()
}

func (s steam) SignIn(state string) string {
	return steamSignIn + "?" + url.Values{
		"openid.ns":         {openID},
		"openid.mode":       {"checkid_setup"},
		"openid.return_to":  {s.comeBack(state)},
		"openid.realm":      {s.address},
		"openid.identity":   {anyAccount},
		"openid.claimed_id": {anyAccount},
	}.Encode()
}

// Finish checks the answer as OpenID 2.0 section 11 asks: that it is for this
// sign-in, that Steam signed all of what counts, and with Steam itself, which
// says yes once.
func (s steam) Finish(
	ctx context.Context, state string, answer url.Values,
) (*oauth2.Token, error) {
	check := url.Values{}
	for name, values := range answer {
		if !strings.HasPrefix(name, "openid.") {
			continue
		}
		if len(values) != 1 {
			return nil, errNotSteam
		}
		check[name] = values
	}
	account := steamAccount.FindStringSubmatch(check.Get("openid.claimed_id"))
	signed := strings.Split(check.Get("openid.signed"), ",")
	for _, field := range []string{
		"op_endpoint", "claimed_id", "identity", "return_to", "response_nonce",
	} {
		if !slices.Contains(signed, field) {
			return nil, errNotSteam
		}
	}
	if account == nil || check.Get("openid.mode") != "id_res" ||
		check.Get("openid.ns") != openID ||
		check.Get("openid.op_endpoint") != steamSignIn ||
		check.Get("openid.identity") != check.Get("openid.claimed_id") ||
		check.Get("openid.return_to") != s.comeBack(state) {
		return nil, errNotSteam
	}
	if err := s.confirm(ctx, check); err != nil {
		return nil, err
	}
	//nolint:exhaustruct // an ID doesn't end and needs no renewal
	return &oauth2.Token{AccessToken: account[1]}, nil
}

// confirm asks Steam whether it gave this answer.
func (s steam) confirm(ctx context.Context, check url.Values) error {
	check.Set("openid.mode", "check_authentication")
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, steamSignIn, strings.NewReader(check.Encode()),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("steam answered %d", res.StatusCode)
	}
	if !slices.Contains(strings.Split(string(body), "\n"), "is_valid:true") {
		return errNotSteam
	}
	return nil
}

func (steam) Renew(context.Context, *oauth2.Token) (*oauth2.Token, error) {
	return nil, domain.ErrWithdrawn
}

// Cancel has nothing to do: an ID opens nothing.
func (steam) Cancel(context.Context, *oauth2.Token) error { return nil }

func (steam) Scopes() []string { return nil }
