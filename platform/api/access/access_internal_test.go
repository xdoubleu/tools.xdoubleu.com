package access

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOf(t *testing.T) {
	assert.Equal(t, Groups{
		Users: "books", Admins: "books_admin", Needs: nil, Through: nil,
	}, Of("books"))
	assert.Equal(t, Groups{
		Users: "food", Admins: "", Needs: []string{"family"}, Through: nil,
	}, Of("food"))
	assert.Equal(t, Groups{
		Users: "", Admins: "", Needs: nil, Through: nil,
	}, Of("unknown"))
}

func TestFamilyOpensThroughTheAppsThatNeedIt(t *testing.T) {
	needing := []string{"food", "movies", "taste"}
	assert.Equal(t, needing, NeededBy("family"))
	assert.Equal(t, Groups{
		Users: "", Admins: "", Needs: nil, Through: needing,
	}, Of("family"))
	assert.Empty(t, NeededBy("food"))
}

func TestWhatAnAppNeedsIsInTheList(t *testing.T) {
	for name, app := range apps {
		for _, needed := range app.Needs {
			assert.Contains(t, apps, needed, name)
		}
	}
}

func TestABrokenListStopsTheServer(t *testing.T) {
	assert.Panics(t, func() { mustParse([]byte("{")) })
}
