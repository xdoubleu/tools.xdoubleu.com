package slacktext_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/factory/api/internal/slacktext"
)

func TestEscapeDefusesLinksAndMentions(t *testing.T) {
	assert.Equal(t, "&lt;!channel&gt; &amp;", slacktext.Escape("<!channel> &"))
}
