package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/family"
)

// movedMovies is what Taste, the home page and programs such as Claude still use of
// Movies here, in Movies' own database.
type movedMovies struct {
	movedApp

	movies  *movies.Movies
	account func(ctx context.Context, userID string) (string, error)
	// here are the families of this server, there those of the Family app.
	here  *family.Repository
	there movies.Families
	db    postgres.DB
}

func newMovedMovies(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	here *family.Repository,
) movedMovies {
	there := family.NewClient(cfg.FamilyAddress, cfg.MoviesFamilyKey)
	app := movies.New(
		ctx, authService, logger, cfg, ownDB(logger, cfg.MoviesDBDsn, db), there,
	)
	account := accountIn(db)
	return movedMovies{
		movedApp: movedApp{
			App: app, MCPToolProvider: app.ToolsFor(account),
			migrate: cfg.MoviesDBDsn == "",
		},
		movies: app, account: account, here: here, there: there, db: db,
	}
}

// sharedList returns the shared list in Movies of a family here. It is empty unless
// everyone in it is together in the Family app too: someone who left there may not
// see the list any more, whatever the old family says.
func (m movedMovies) sharedList(ctx context.Context, subject string) (string, error) {
	id, err := uuid.Parse(subject[strings.Index(subject, ":")+1:])
	if err != nil {
		return "", err
	}
	members, err := m.here.ListMembers(ctx, id)
	if err != nil {
		return "", err
	}
	list := ""
	for _, member := range members {
		account, accountErr := m.account(ctx, member)
		if errors.Is(accountErr, errNotLinked) {
			return "", nil
		}
		if accountErr != nil {
			return "", accountErr
		}
		theirs, familyErr := m.there.EnsureFamily(ctx, account)
		if familyErr != nil {
			return "", familyErr
		}
		found := consumption.SharedSubject(theirs)
		if list != "" && list != found {
			return "", nil
		}
		list = found
	}
	return list, nil
}

// ownerOf is who has the list of subject in Movies: a person, or their family. It is
// empty for who has nothing there.
func (m movedMovies) ownerOf(ctx context.Context, subject string) (string, error) {
	if consumption.IsSharedSubject(subject) {
		return m.sharedList(ctx, subject)
	}
	account, err := m.account(ctx, subject)
	if errors.Is(err, errNotLinked) {
		return "", nil
	}
	return account, err
}

// ListConsumption returns what subject watched, for Taste.
func (m movedMovies) ListConsumption(
	ctx context.Context, subject string,
) ([]consumption.Event, error) {
	owner, err := m.ownerOf(ctx, subject)
	if err != nil || owner == "" {
		return nil, err
	}
	return m.movies.ListConsumption(ctx, owner)
}

// ListBacklog returns what subject still wants to watch, for Taste.
func (m movedMovies) ListBacklog(
	ctx context.Context, subject string,
) ([]consumption.BacklogItem, error) {
	owner, err := m.ownerOf(ctx, subject)
	if err != nil || owner == "" {
		return nil, err
	}
	return m.movies.ListBacklog(ctx, owner)
}

// ListSharedSubjects returns the families here whose list in Movies has a title.
// Taste keeps what it knows of them under the ID they have here.
func (m movedMovies) ListSharedSubjects(ctx context.Context) ([]string, error) {
	lists, err := m.movies.ListSharedSubjects(ctx)
	if err != nil || len(lists) == 0 {
		return nil, err
	}
	var ids []uuid.UUID
	err = m.db.QueryRow(ctx,
		"SELECT coalesce(array_agg(id ORDER BY id), '{}') FROM global.families",
	).Scan(&ids)
	if err != nil {
		return nil, err
	}
	var subjects []string
	for _, id := range ids {
		subject := consumption.SharedSubject(id)
		list, listErr := m.sharedList(ctx, subject)
		if listErr != nil {
			return nil, listErr
		}
		if list != "" && slices.Contains(lists, list) {
			subjects = append(subjects, subject)
		}
	}
	return subjects, nil
}

// ListWatching returns what userID is watching, for the home page.
func (m movedMovies) ListWatching(
	ctx context.Context, userID string, limit int32,
) ([]movies.WatchingTitle, error) {
	owner, err := m.ownerOf(ctx, userID)
	if err != nil || owner == "" {
		return nil, err
	}
	return m.movies.ListWatching(ctx, owner, limit)
}

// FindTitle looks a recommended title up, for Taste.
func (m movedMovies) FindTitle(
	ctx context.Context, userID, mediaType, title string, year int,
) (*consumption.CatalogMatch, error) {
	owner, err := m.ownerOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	return m.movies.FindTitle(ctx, owner, mediaType, title, year)
}

// WantTitle puts a title on the list of userID, for Taste.
func (m movedMovies) WantTitle(ctx context.Context, userID, ref string) error {
	account, err := m.account(ctx, userID)
	if err != nil {
		return err
	}
	return m.movies.WantTitle(ctx, account, ref)
}

// MarkTitleSeen marks a title as seen by userID, for Taste.
func (m movedMovies) MarkTitleSeen(
	ctx context.Context, userID, ref string, seen consumption.Seen,
) error {
	account, err := m.account(ctx, userID)
	if err != nil {
		return err
	}
	return m.movies.MarkTitleSeen(ctx, account, ref, seen)
}
