package pocketid

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"

	"golang.org/x/oauth2"
)

// Attempt is one trip to Pocket ID and back. It travels in a cookie, so only
// the browser that started it can finish it.
type Attempt struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	// Next is the local path to open after signing in.
	Next string `json:"next,omitempty"`
	// LinkUserID is set when the trip links an account instead of signing in.
	LinkUserID string `json:"link_user_id,omitempty"`
	// Confirm asks for the passkey again, even with an open Pocket ID session.
	Confirm bool `json:"confirm,omitempty"`
}

// NewSignIn starts a sign-in that ends at next.
func NewSignIn(next string) Attempt {
	return newAttempt(next, "")
}

// NewConfirmation is NewSignIn that always asks for the passkey.
func NewConfirmation(next string) Attempt {
	a := newAttempt(next, "")
	a.Confirm = true
	return a
}

// NewLink starts linking a Pocket ID account to userID.
func NewLink(userID string) Attempt {
	return newAttempt("", userID)
}

func newAttempt(next, linkUserID string) Attempt {
	return Attempt{
		State:      rand.Text(),
		Nonce:      rand.Text(),
		Verifier:   oauth2.GenerateVerifier(),
		Next:       next,
		LinkUserID: linkUserID,
		Confirm:    false,
	}
}

func (a Attempt) encode() (string, error) {
	data, err := json.Marshal(a)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeAttempt(value string) (Attempt, bool) {
	var a Attempt
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || json.Unmarshal(data, &a) != nil {
		return Attempt{}, false //nolint:exhaustruct //no attempt
	}
	return a, a.State != "" && a.Nonce != "" && a.Verifier != ""
}
