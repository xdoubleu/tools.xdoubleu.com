package movies

import (
	"context"
	"strconv"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/common/api/consumption"
	"tools.xdoubleu.com/common/api/kit/pagination"
)

const mediaSeries = "series"

// ListBacklog returns the titles on userID's want list, newest first, for the
// taste app's backlog triage; userID may be a family's shared subject.
func (a *Movies) ListBacklog(
	ctx context.Context,
	userID string,
) ([]consumption.BacklogItem, error) {
	var items []consumption.BacklogItem
	for offset := int32(0); ; offset += pagination.MaxLimit {
		entries, hasMore, err := a.services.Movies.List(
			ctx, userID, domain.ListFilter{
				Status: domain.StatusWant, MediaType: "", Sort: domain.SortAdded,
				Search: "", NewSeason: false, OnMyServices: false,
				Limit: pagination.MaxLimit, Offset: offset,
			},
		)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			items = append(items, backlogItem(a.GetName(), e))
		}
		if !hasMore {
			return items, nil
		}
	}
}

func backlogItem(appName string, e domain.Entry) consumption.BacklogItem {
	domain := consumption.DomainMovies
	if e.Title.MediaType == mediaSeries {
		domain = consumption.DomainSeries
	}
	year := 0
	if e.Title.ReleaseDate != nil {
		year = e.Title.ReleaseDate.Year()
	}
	return consumption.BacklogItem{
		Domain:  domain,
		App:     appName,
		ItemID:  e.Title.MediaType + ":" + strconv.FormatInt(e.Title.TMDBID, 10),
		Title:   e.Title.Title,
		Creator: "",
		Year:    year,
		AddedAt: e.AddedAt,
		Source:  consumption.SourcePersonal,
		Reason:  "on your want list",
	}
}
