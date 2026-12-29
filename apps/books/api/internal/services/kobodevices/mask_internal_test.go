package kobodevices

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaskedBody(t *testing.T) {
	for body, want := range map[string]string{
		`{"url":"https://x/books/kobo/Ab_1-c/v1"}`: `{"url":` +
			`"https://x/books/kobo/redacted/v1"}`,
		`https:\/\/x\/kobo\/Ab1\/v1`: `https:\/\/x\/kobo\/redacted\/v1`,
		`{"UserKey":"a\"b","AccessToken":"c"}`: `{"UserKey":"redacted",` +
			`"AccessToken":"redacted"}`,
		`{"refresh_token": "d","Id":"e"}`: `{"refresh_token": "redacted","Id":"e"}`,
		// Cut off halfway.
		`{"RefreshToken":"abc`:         `{"RefreshToken":"redacted`,
		`{"RefreshToken":"abc\`:        `{"RefreshToken":"redacted`,
		`{"TokenList":["BookEntry"]}`:  `{"TokenList":["BookEntry"]}`,
		`UserKey=abc&x=1`:              `UserKey=redacted&x=1`,
		"cut \xe2\x82":                 "cut ",
		"\x1f\x8b\xff\xfe\x00\x01\x02": "(not text, so not shown)",
		"":                             "",
	} {
		assert.Equal(t, want, maskedBody(body), body)
	}
}

// Whoever reads the log, by whatever way, gets no secret out of it.
func TestLogStoreKeepsNoSecrets(t *testing.T) {
	store := NewLogStore()
	store.SetEnabled("kobo", true)
	sync := map[string]string{"x-kobo-sync": "/kobo/secret/v1"}
	store.Append("kobo", LogEntry{
		Time: time.Time{}, Method: "POST", Status: 200,
		Path: "/books/kobo/secret/v1/auth/device", Query: "userkey=secret",
		Notes:       "upstream: /kobo/secret/v1",
		RequestBody: `{"UserKey":"secret"}`, ResponseBody: `{"AccessToken":"secret"}`,
		RequestHeaders: sync, ResponseHeaders: sync, UpstreamHeaders: sync,
	})
	kept := store.List("kobo")
	require.Len(t, kept, 1)
	assert.NotContains(t, fmt.Sprintf("%+v", kept[0]), "secret")
	assert.Equal(t, "/books/kobo/redacted/v1/auth/device", kept[0].Path)
	assert.Equal(t, "/kobo/secret/v1", sync["x-kobo-sync"],
		"the request itself is left alone")
}
