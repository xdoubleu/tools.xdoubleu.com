package services

import (
	"context"
	"errors"
)

// ErrShowNotInCatalog is returned by Lookup for an unknown or feedless show.
var ErrShowNotInCatalog = errors.New("show not found")

// CatalogShow is a podcast with a feed to poll.
type CatalogShow struct {
	ID         int64
	Title      string
	Author     string
	ArtworkURL string
	FeedURL    string
	AppleURL   string
}

// ShowCatalog is the port to the podcast directory behind the favourites.
type ShowCatalog interface {
	// Search returns podcasts matching query; shows without a feed are dropped.
	Search(ctx context.Context, query string) ([]CatalogShow, error)
	// Lookup returns ErrShowNotInCatalog for an unknown ID or a show without a feed.
	Lookup(ctx context.Context, id int64) (*CatalogShow, error)
}
