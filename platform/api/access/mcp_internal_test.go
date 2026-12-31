package access

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestForProgram(t *testing.T) {
	groups := []string{"food", "books", "todos", "books_admin"}
	for name, test := range map[string]struct {
		groups, scopes, read, write []string
	}{
		"nothing allowed": {groups, []string{"openid", "groups"}, []string{}, []string{}},
		"read only": {
			groups, []string{"food:read"}, []string{"food"}, []string{},
		},
		"read and write": {
			groups, []string{"food:read", "food:write"},
			[]string{"food"}, []string{"food"},
		},
		"write alone":   {groups, []string{"food:write"}, []string{}, []string{}},
		"not the group": {groups, []string{"feeds:read"}, []string{}, []string{}},
		"no groups":     {[]string{""}, []string{"food:read"}, []string{}, []string{}},
		"a right the app doesn't offer": {
			groups, []string{"books:read", "books:write"}, []string{"books"}, []string{},
		},
		"not offered": {
			[]string{"polls"}, []string{"polls:read"}, []string{}, []string{},
		},
	} {
		got := ForProgram(test.groups, test.scopes)
		assert.Equal(t, test.read, got.Read, name)
		assert.Equal(t, test.write, got.Write, name)
	}
}

func TestABrokenListOfProgramsStopsTheServer(t *testing.T) {
	assert.Panics(t, func() { mustParsePrograms([]byte("{")) })
}
