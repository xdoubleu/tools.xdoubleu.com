package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

func TestParseSourceRefs(t *testing.T) {
	cases := map[string][]models.SourceRef{
		"":               {},
		"no source here": {},
		"Sentry: https://xdoubleu.sentry.io/issues/4501/": {
			{Source: "sentry", ExternalID: "4501",
				URL: "https://xdoubleu.sentry.io/issues/4501/"},
		},
		// Markdown trailing punctuation does not stick to the link.
		"see (https://xdoubleu.sentry.io/issues/4501).": {
			{Source: "sentry", ExternalID: "4501",
				URL: "https://xdoubleu.sentry.io/issues/4501"},
		},
		"https://github.com/o/r/security/dependabot/7": {
			{Source: "dependabot", ExternalID: "o/r#7",
				URL: "https://github.com/o/r/security/dependabot/7"},
		},
		"https://github.com/o/r/security/code-scanning/9 and " +
			"https://github.com/o/r/security/secret-scanning/3": {
			{Source: "code_scanning", ExternalID: "o/r#9",
				URL: "https://github.com/o/r/security/code-scanning/9"},
			{Source: "secret_scanning", ExternalID: "o/r#3",
				URL: "https://github.com/o/r/security/secret-scanning/3"},
		},
		// The same event twice is one ref.
		"https://xdoubleu.sentry.io/issues/4501/ twice " +
			"https://xdoubleu.sentry.io/issues/4501/": {
			{Source: "sentry", ExternalID: "4501",
				URL: "https://xdoubleu.sentry.io/issues/4501/"},
		},
	}
	for text, want := range cases {
		assert.Equal(t, want, models.ParseSourceRefs(text), text)
	}
}
