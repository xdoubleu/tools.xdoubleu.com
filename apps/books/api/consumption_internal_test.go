package books

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

// userBook builds a UserBook with only what bookSignal reads.
func userBook(
	status string,
	rating *int16,
	tags []string,
	finished []time.Time,
) domain.UserBook {
	//nolint:exhaustruct // only what bookSignal reads
	return domain.UserBook{
		Status: status, Rating: rating, Tags: tags, FinishedAt: finished,
	}
}

func TestBookSignal(t *testing.T) {
	two := int16(2)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		ub     domain.UserBook
		signal consumption.Signal
		reason string
		ok     bool
	}{
		{"to read", userBook(domain.StatusToRead, nil, nil, nil), 0, "", false},
		{
			"reading", userBook(domain.StatusReading, nil, nil, nil),
			consumption.Neutral, "reading", true,
		},
		{
			"re-reading a favourite",
			userBook(domain.StatusReading, nil, []string{domain.TagFavourite}, nil),
			consumption.StrongPositive, "favourite", true,
		},
		{
			"rating wins over dropped",
			userBook(domain.StatusDropped, &two, nil, nil),
			consumption.Negative, "rated 2★", true,
		},
		{
			"dropped", userBook(domain.StatusDropped, nil, nil, nil),
			consumption.Negative, "abandoned", true,
		},
		{
			"favourite",
			userBook(domain.StatusRead, nil, []string{domain.TagFavourite}, nil),
			consumption.StrongPositive, "favourite", true,
		},
		{
			"re-read",
			userBook(domain.StatusRead, nil, nil, []time.Time{day, day}),
			consumption.StrongPositive, "re-read", true,
		},
		{
			"finished", userBook(domain.StatusRead, nil, nil, nil),
			consumption.Positive, "finished", true,
		},
		{
			"finished once",
			userBook(domain.StatusRead, nil, nil, []time.Time{day}),
			consumption.Positive, "finished", true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signal, reason, ok := bookSignal(tt.ub)
			assert.Equal(t, tt.signal, signal)
			assert.Equal(t, tt.reason, reason)
			assert.Equal(t, tt.ok, ok)
		})
	}
}
