package http_test

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	steamPath = "/personal/steam"
	steamID   = "76561198000000001"
	claimed   = "https://steamcommunity.com/openid/id/" + steamID
	valid     = "ns:http://specs.openid.net/auth/2.0\nis_valid:true\n"
)

// fromSteam is what Steam sends along after to.
func fromSteam(to *url.URL, state string) url.Values {
	return url.Values{
		"state":                 {state},
		"openid.ns":             {"http://specs.openid.net/auth/2.0"},
		"openid.mode":           {"id_res"},
		"openid.op_endpoint":    {"https://steamcommunity.com/openid/login"},
		"openid.claimed_id":     {claimed},
		"openid.identity":       {claimed},
		"openid.return_to":      {to.Query().Get("openid.return_to")},
		"openid.assoc_handle":   {"1234567890"},
		"openid.response_nonce": {"2026-12-28T00:00:00Zabc"},
		"openid.signed": {
			"signed,op_endpoint,claimed_id,identity,return_to,response_nonce,assoc_handle",
		},
		"openid.sig": {"c2ln"},
	}
}

func TestSigningInWithSteam(t *testing.T) {
	w := newWorld(t)
	w.answers(steamCheck, ok, valid)
	me := someone("games")
	to, state := w.starts(me, steamPath)
	assert.Equal(t, "https://connections.xdoubleu.com", to.Query().Get("openid.realm"))
	assert.Equal(t, noContent, w.finishes(me, steamPath, fromSteam(to, state)))

	asked := w.asked(steamCheck)
	require.Len(t, asked, 1)
	sent, err := url.ParseQuery(asked[0].Sent)
	require.NoError(t, err)
	assert.Equal(t, "check_authentication", sent.Get("openid.mode"))
	assert.Equal(t, claimed, sent.Get("openid.claimed_id"))
	assert.Empty(t, sent.Get("state"))

	w.inPocketID(me, false, "games")
	assert.Equal(t, steamID, w.gets("games", "/people/"+me.id+"/steam/token"))
	assert.True(t, w.disconnects(me, steamPath).Cancelled)
}

func TestAMadeUpAnswerOfSteamIsRefused(t *testing.T) {
	for name, change := range map[string]func(url.Values){
		"nothing": func(a url.Values) {
			for field := range a {
				if field != "state" {
					a.Del(field)
				}
			}
		},
		"cancelled":        func(a url.Values) { a.Set("openid.mode", "cancel") },
		"another protocol": func(a url.Values) { a.Set("openid.ns", "x") },
		"another provider": func(a url.Values) {
			a.Set("openid.op_endpoint", "https://evil.example/openid/login")
		},
		"an account elsewhere": func(a url.Values) {
			a.Set("openid.claimed_id", "https://evil.example/openid/id/"+steamID)
			a.Set("openid.identity", a.Get("openid.claimed_id"))
		},
		"more than an account": func(a url.Values) {
			a.Set("openid.claimed_id", claimed+"/x")
			a.Set("openid.identity", claimed+"/x")
		},
		"two accounts": func(a url.Values) { a.Add("openid.claimed_id", claimed) },
		"another identity": func(a url.Values) {
			a.Set("openid.identity", claimed[:len(claimed)-1]+"2")
		},
		"for another site": func(a url.Values) {
			a.Set("openid.return_to", "https://evil.example/?state="+a.Get("state"))
		},
		"for another sign-in": func(a url.Values) {
			a.Set("openid.return_to",
				"https://connections.xdoubleu.com/callback/steam?state=other")
		},
		"the account isn't signed": func(a url.Values) {
			a.Set("openid.signed", "op_endpoint,identity,return_to,response_nonce")
		},
	} {
		w := newWorld(t)
		w.answers(steamCheck, ok, valid)
		me := someone("games")
		to, state := w.starts(me, steamPath)
		answer := fromSteam(to, state)
		change(answer)
		assert.Equal(t, invalid, w.finishes(me, steamPath, answer), name)
		assert.Empty(t, w.asked(steamCheck), name)
	}
}

func TestSteamItselfHasTheLastWord(t *testing.T) {
	for body, status := range map[string]int{
		"ns:x\nis_valid:false\n":     ok,
		"error:xis_valid:true maybe": ok,
		"":                           ok,
		valid:                        outOfOrder,
	} {
		w := newWorld(t)
		w.answers(steamCheck, status, body)
		me := someone("games")
		to, state := w.starts(me, steamPath)
		assert.Equal(t, invalid, w.finishes(me, steamPath, fromSteam(to, state)), body)
		assert.Nil(t, w.sees(me, "/personal")["steam"].ConnectedAt)
	}
}
