package protomap_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/protomap"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
)

func TestSeriesFromProto(t *testing.T) {
	assert.Nil(t, protomap.SeriesFromProto("  ", nil))

	pos := func(f float64) *float64 { return &f }
	for _, tc := range []struct {
		in   *float64
		want *float64
	}{
		{nil, nil},
		{pos(0), pos(0)},
		{pos(1.5), pos(1.5)},
		{pos(-1), nil},
		{pos(math.NaN()), nil},
		{pos(math.Inf(1)), nil},
	} {
		got := protomap.SeriesFromProto(" Discworld ", tc.in)
		require.NotNil(t, got)
		assert.Equal(t, "Discworld", got.Name)
		assert.Equal(t, tc.want, got.Position)
		assert.Nil(t, got.Total)
	}
}

func TestProtoBookToModel_PositionEnd(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name string
		pos  *float64
		end  *float64
		want *float64
	}{
		{"range", f(1), f(5), f(5)},
		{"end not past position", f(3), f(3), nil},
		{"no position", nil, f(5), nil},
		{"no end", f(1), nil, nil},
		{"NaN end", f(1), f(math.NaN()), nil},
		{"infinite end", f(1), f(math.Inf(1)), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := protomap.ProtoBookToModel(&booksv1.Book{ //nolint:exhaustruct // partial
				Title: "T", SeriesName: "S",
				SeriesPosition: tc.pos, SeriesPositionEnd: tc.end,
			})
			require.NotNil(t, got.Series)
			assert.Equal(t, tc.want, got.Series.PositionEnd)
		})
	}
}
