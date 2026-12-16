package vm

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// CredentialPlaceholder is the value the VM gets in place of a credential; the proxy
// replaces it with the real Authorization.
const CredentialPlaceholder = "wardcase"

// CredentialsEnv lists, space separated, the credential routes the proxy serves at
// /cred-<name>/ (names are validated, so the list is safe in a shell).
const CredentialsEnv = "WARDCASE_CREDENTIALS" //nolint:gosec // an env var name

// CredentialRoute is an HTTPS API the VM reaches at /cred-<Name>/ through the proxy,
// which adds the host's session as Authorization, if the request passes Rules.
type CredentialRoute struct {
	// Name is lower-case letters, digits and dashes.
	Name string
	// Host is the API host, like api.github.com; the upstream is https://<Host>.
	Host string
	// Token returns the credential to add, without a scheme; one that starts with
	// "Basic " is sent as it is (git over HTTPS takes HTTP Basic).
	Token func(ctx context.Context) (string, error)
	// Rejected, when set, is called when the host answers 401, so a stale token is
	// read again.
	Rejected func()
	// Allow and Deny are rules like "GET /**" ("*" is one path segment, "**" any
	// number); a request needs a match in Allow and none in Deny.
	Allow []string
	Deny  []string
}

var credName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// CredentialName reports whether name can name a credential route.
func CredentialName(name string) bool { return credName.MatchString(name) }

// ValidRule reports whether rule is "METHOD /path-glob".
func ValidRule(rule string) bool {
	method, glob, ok := strings.Cut(rule, " ")
	if !ok || !strings.HasPrefix(glob, "/") || strings.ContainsAny(glob, " \n\r") {
		return false
	}
	return method == "*" || validMethod(method)
}

func validMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// ruleMatches reports whether the request's method and path match rule.
func ruleMatches(rule, method, reqPath string) bool {
	m, glob, _ := strings.Cut(rule, " ")
	if m != "*" && m != method {
		return false
	}
	return globMatch(strings.Split(strings.Trim(glob, "/"), "/"),
		strings.Split(strings.Trim(reqPath, "/"), "/"))
}

func globMatch(glob, segs []string) bool {
	if len(glob) == 0 {
		return len(segs) == 0
	}
	if glob[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if globMatch(glob[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	ok, err := path.Match(glob[0], segs[0])
	return err == nil && ok && globMatch(glob[1:], segs[1:])
}

// permits reports whether the route's rules let the request through.
func (rt *route) permits(method, reqPath string) bool {
	for _, d := range rt.deny {
		if ruleMatches(d, method, reqPath) {
			return false
		}
	}
	for _, a := range rt.allow {
		if ruleMatches(a, method, reqPath) {
			return true
		}
	}
	return false
}

// addCredentials adds each credential's route, /cred-<name>/.
func (p *EgressProxy) addCredentials(creds []CredentialRoute) error {
	for _, c := range creds {
		if !CredentialName(c.Name) || c.Token == nil || c.Host == "" ||
			strings.ContainsAny(c.Host, "/@ ") {
			return errBadCredential(c.Name)
		}
		for _, rule := range append(append([]string{}, c.Allow...), c.Deny...) {
			if !ValidRule(rule) {
				return errBadCredential(c.Name)
			}
		}
		token := c.Token
		err := p.addRoute("cred-"+c.Name, "/cred-"+c.Name+"/", false, "https://"+c.Host,
			func(ctx context.Context) (string, error) {
				t, err := token(ctx)
				if strings.HasPrefix(t, "Basic ") {
					return t, err
				}
				return "Bearer " + t, err
			}, c.Rejected)
		if err != nil {
			return err
		}
		rt := &p.routes[len(p.routes)-1]
		rt.rules, rt.allow, rt.deny = true, c.Allow, c.Deny
		// Actions logs answer with a redirect to a signed blob-store URL.
		if c.Host == "api.github.com" {
			rt.followHosts = []string{"*.blob.core.windows.net"}
		}
	}
	return nil
}

func errBadCredential(name string) error {
	return fmt.Errorf("egress route: bad credential %q", name)
}
