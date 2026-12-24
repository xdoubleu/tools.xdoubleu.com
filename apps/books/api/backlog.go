package books

import (
	"context"
	"strings"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

// ListBacklog returns userID's to-read books, for the taste app's backlog
// triage; URL-ingested articles aren't books and are left out.
func (app *Books) ListBacklog(
	ctx context.Context,
	userID string,
) ([]consumption.BacklogItem, error) {
	library, err := app.services.Books.GetByStatus(ctx, userID, domain.StatusToRead)
	if err != nil {
		return nil, err
	}

	return backlogItems(app.GetName(), library), nil
}

func backlogItems(appName string, library []domain.UserBook) []consumption.BacklogItem {
	items := make([]consumption.BacklogItem, 0, len(library))
	for _, ub := range library {
		if ub.Book == nil || ub.Book.SourceURL != nil {
			continue
		}
		items = append(items, consumption.BacklogItem{
			Domain: consumption.DomainBooks,
			App:    appName,
			ItemID: ub.BookID.String(),
			Title:  ub.Book.Title,
			Creator: strings.Join(
				ub.Book.Authors[:min(len(ub.Book.Authors), maxAuthors)],
				", ",
			),
			Year:    0,
			AddedAt: ub.AddedAt,
			Source:  consumption.SourcePersonal,
			Reason:  "on your reading list",
		})
	}
	return items
}
