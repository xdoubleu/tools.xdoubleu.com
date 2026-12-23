package services

import (
	"context"

	"tools.xdoubleu.com/apps/recipes/api/internal/domain"
)

// VideoFetcher is the video port: it fetches the text of a video, so the recipe
// in it can be imported.
type VideoFetcher interface {
	Fetch(ctx context.Context, rawURL string) (*domain.Video, error)
}

// NewVideoService returns a VideoService over fetcher.
func NewVideoService(videos VideoFetcher) *VideoService {
	return &VideoService{videos: videos}
}

// VideoService fetches video text over a video port.
type VideoService struct {
	videos VideoFetcher
}

// Fetch returns the video behind rawURL.
func (s *VideoService) Fetch(
	ctx context.Context,
	rawURL string,
) (*domain.Video, error) {
	return s.videos.Fetch(ctx, rawURL)
}
