package domain

import "errors"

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
