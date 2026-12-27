package access

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOf(t *testing.T) {
	assert.Equal(t, Groups{Users: "books", Admins: "books_admin"}, Of("books"))
	assert.Equal(t, Groups{Users: "food", Admins: ""}, Of("food"))
	assert.Equal(t, Groups{Users: "", Admins: ""}, Of("unknown"))
}

func TestABrokenListStopsTheServer(t *testing.T) {
	assert.Panics(t, func() { mustParse([]byte("{")) })
}
