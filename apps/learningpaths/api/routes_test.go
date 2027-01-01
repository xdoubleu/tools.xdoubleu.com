package learningpaths_test

import (
	"testing"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
)

func TestRoutesAddsNothing(_ *testing.T) {
	var app learningpaths.LearningPaths
	app.Routes("learningpaths", nil)
}
