package services

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"golang.org/x/sync/errgroup"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/kit/pagination"
)

// BacklogSource is an app exporting the items waiting in its backlog. An app
// with a shared list accepts the shared subject as userID.
type BacklogSource interface {
	GetName() string
	ListBacklog(ctx context.Context, userID string) ([]consumption.BacklogItem, error)
}

// BacklogService reads what the scope's apps hold on their backlogs. It only
// reads; triage suggestions never write back.
type BacklogService struct {
	sources []BacklogSource
	family  familyStore
}

func NewBacklogService(sources []BacklogSource, family familyStore) *BacklogService {
	return &BacklogService{sources: sources, family: family}
}

// Backlog returns a page of the scope's backlog of domain (every domain when
// empty), newest added first, and whether more follow. A personal scope also
// includes the family's shared list of the shared app, marked as such.
func (s *BacklogService) Backlog(
	ctx context.Context,
	sc Scope,
	domain consumption.Domain,
	limit, offset int32,
) ([]consumption.BacklogItem, bool, error) {
	if domain != "" && !IsDomain(domain) {
		return nil, false, app.NewBadRequestError("unknown domain")
	}
	if offset < 0 {
		return nil, false, app.NewBadRequestError("offset must not be negative")
	}

	sharedSubject, personal, err := s.owners(ctx, sc)
	if err != nil {
		return nil, false, err
	}

	perSource := make([][]consumption.BacklogItem, len(s.sources))
	g, gctx := errgroup.WithContext(ctx)
	for n, src := range s.sources {
		if !sc.Access(src.GetName()) {
			continue
		}
		g.Go(func() error {
			items, readErr := readBacklog(gctx, src, sc.User, sharedSubject, personal)
			if readErr != nil {
				return fmt.Errorf("%s: %w", src.GetName(), readErr)
			}
			perSource[n] = items
			return nil
		})
	}
	if err = g.Wait(); err != nil {
		return nil, false, err
	}

	items := slices.Concat(perSource...)
	if domain != "" {
		items = slices.DeleteFunc(items, func(i consumption.BacklogItem) bool {
			return i.Domain != domain
		})
	}
	sortBacklog(items)

	size, _ := pagination.Clamp(limit)
	start := min(int(offset), len(items))
	end := min(start+size, len(items))
	return items[start:end], end < len(items), nil
}

// sortBacklog orders items by added date descending, undated last, then by
// domain, source, title and id so pages are stable.
func sortBacklog(items []consumption.BacklogItem) {
	slices.SortStableFunc(items, func(a, b consumption.BacklogItem) int {
		if a.AddedAt.IsZero() != b.AddedAt.IsZero() {
			if a.AddedAt.IsZero() {
				return 1
			}
			return -1
		}
		return cmp.Or(
			b.AddedAt.Compare(a.AddedAt),
			cmp.Compare(a.Domain, b.Domain),
			cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.Source, b.Source),
			cmp.Compare(a.ItemID, b.ItemID),
		)
	})
}

// owners returns the family's shared subject and whether the scope also
// covers the caller's own lists.
func (s *BacklogService) owners(ctx context.Context, sc Scope) (string, bool, error) {
	if consumption.IsSharedSubject(sc.Subject) {
		return sc.Subject, false, nil
	}
	fid, err := s.family.EnsureFamily(ctx, sc.User)
	if err != nil {
		return "", false, err
	}
	return consumption.SharedSubject(fid), true, nil
}

// readBacklog reads src's own list when personal, and its shared list when
// src is the shared app.
func readBacklog(
	ctx context.Context,
	src BacklogSource,
	user, sharedSubject string,
	personal bool,
) ([]consumption.BacklogItem, error) {
	var items []consumption.BacklogItem
	if personal {
		mine, err := src.ListBacklog(ctx, user)
		if err != nil {
			return nil, err
		}
		items = mine
	}
	if src.GetName() != SharedApp {
		return items, nil
	}
	theirs, err := src.ListBacklog(ctx, sharedSubject)
	if err != nil {
		return nil, err
	}
	for i := range theirs {
		theirs[i].Source = consumption.SourceShared
	}
	return slices.Concat(items, theirs), nil
}

// Owned returns every item on subject's own lists in the apps include
// accepts. A shared subject's list is marked as shared.
func (s *BacklogService) Owned(
	ctx context.Context,
	subject string,
	include func(appName string) bool,
) ([]consumption.BacklogItem, error) {
	perSource := make([][]consumption.BacklogItem, len(s.sources))
	g, gctx := errgroup.WithContext(ctx)
	for n, src := range s.sources {
		if !include(src.GetName()) {
			continue
		}
		g.Go(func() error {
			items, err := src.ListBacklog(gctx, subject)
			if err != nil {
				return fmt.Errorf("%s: %w", src.GetName(), err)
			}
			if consumption.IsSharedSubject(subject) {
				for i := range items {
					items[i].Source = consumption.SourceShared
				}
			}
			perSource[n] = items
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return slices.Concat(perSource...), nil
}
