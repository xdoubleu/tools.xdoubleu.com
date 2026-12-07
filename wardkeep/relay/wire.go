// Package relay lets the owner reach a paired local Wardkeep from a phone: the
// server queues each browser request, the local app polls for it, replays it
// against its own board and posts the answer back. It holds no board.
package relay

import "net/http"

// Request is a browser request waiting for the local app.
type Request struct {
	ID     string      `json:"id"`
	Method string      `json:"method"`
	Path   string      `json:"path"`
	Header http.Header `json:"header"`
	Body   []byte      `json:"body"`
}

// Response is the local app's answer to a Request.
type Response struct {
	Status int         `json:"status"`
	Header http.Header `json:"header"`
	Body   []byte      `json:"body"`
}

// PairRequest trades a pairing code for a device token.
type PairRequest struct {
	Code string `json:"code"`
}

// PairResponse carries the device token, shown once.
type PairResponse struct {
	Token string `json:"token"`
}

// CodeResponse carries a pairing code, shown once.
type CodeResponse struct {
	Code string `json:"code"`
}

// Status is whether a local app is paired and heard from recently.
type Status struct {
	Paired bool `json:"paired"`
	Online bool `json:"online"`
}

// TokenPrefix marks a device token.
const TokenPrefix = "wkt_"
