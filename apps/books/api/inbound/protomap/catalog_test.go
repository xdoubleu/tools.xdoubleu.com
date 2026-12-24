//nolint:testpackage,exhaustruct // partial fixtures
package protomap

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
)

func TestSourceStatsResponse_SeriesComparison(t *testing.T) {
	one := []domain.SeriesSources{{}}
	resp := SourceStatsResponse(&services.SourceStats{}, &services.SeriesComparison{
		Agree:         one,
		Disagree:      append(one, one...),
		HardcoverOnly: nil,
		WikidataOnly:  one,
		Unchecked:     5,
	})
	sc := resp.GetSeriesComparison()
	assert.EqualValues(t, 1, sc.GetAgree())
	assert.EqualValues(t, 2, sc.GetDisagree())
	assert.EqualValues(t, 0, sc.GetHardcoverOnly())
	assert.EqualValues(t, 1, sc.GetWikidataOnly())
	assert.EqualValues(t, 5, sc.GetUnchecked())
}
