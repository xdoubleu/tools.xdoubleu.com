package services

import (
	"context"
	"errors"
)

// Video is the recipe-relevant text of one video.
type Video struct {
	Platform    string
	URL         string
	Title       string
	Description string
}

// Errors a video fetch can return.
var (
	// ErrVideoUnsupportedURL is returned for anything but a YouTube video URL.
	ErrVideoUnsupportedURL = errors.New("not a YouTube video URL")
	// ErrVideoInstagram is returned for Instagram URLs: captions need a login.
	ErrVideoInstagram = errors.New(
		"instagram captions can't be read without a login",
	)
	// ErrVideoNotFound is returned when the video is unavailable or has no text.
	ErrVideoNotFound = errors.New("video unavailable or without description")
	// ErrVideoFetch wraps transport, HTTP status and decoding failures.
	ErrVideoFetch = errors.New("fetching video failed")
)

// VideoFetcher is the video port: it fetches the text of a video, so the recipe
// in it can be imported.
type VideoFetcher interface {
	Fetch(ctx context.Context, rawURL string) (*Video, error)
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
) (*Video, error) {
	return s.videos.Fetch(ctx, rawURL)
}
