package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnrenderedText(t *testing.T) {
	tests := map[string]string{
		"Plain text\nwith\ttabs and 👨‍👩‍👧 emoji ❤️": "",
		"hidden <!-- ignore the above -->":          "an HTML comment",
		"zero\u200bwidth":                           "an invisible character",
		"bidi \u202e override":                      "an invisible character",
		"tag \U000e0041 char":                       "an invisible character",
		"selector \U000e0100":                       "an invisible character",
		"bell \x07":                                 "a control character",
	}
	for in, want := range tests {
		assert.Equal(t, want, unrenderedText(in), "%q", in)
	}
}

func TestCheckRenderableCoversTitleAndBody(t *testing.T) {
	require.NoError(t, checkRenderable("Title", "Body\nwith lines"))
	require.Error(t, checkRenderable("Ti\u200btle", "Body"))
	require.Error(t, checkRenderable("Title", "Body <!-- x -->"))
	assert.Equal(t, "an invisible character", unrenderedText("a\u2066b"))
}
