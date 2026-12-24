package mcp

import (
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"tools.xdoubleu.com/apps/food/api/internal/recipes/services"
)

type stubVideoFetcher struct {
	video *services.Video
	err   error
	got   string
}

func (s *stubVideoFetcher) Fetch(
	_ context.Context, rawURL string,
) (*services.Video, error) {
	s.got = rawURL
	return s.video, s.err
}

func handlerWithFetcher(f services.VideoFetcher) *recipesTools {
	//nolint:exhaustruct // only videos are used
	return &recipesTools{videos: services.NewVideoService(f)}
}

func TestMCPFetchVideo(t *testing.T) {
	stub := &stubVideoFetcher{
		video: &services.Video{
			Platform:    "youtube",
			URL:         "https://www.youtube.com/shorts/XsipAaImDVc",
			Title:       "White Sauce Pasta",
			Description: "INGREDIENTS:\n2 cups Penne Pasta",
		},
		err: nil,
		got: "",
	}

	msg, err := handlerWithFetcher(stub).mcpFetchVideo(
		context.Background(),
		mcpFetchVideoArgs{URL: "https://youtu.be/XsipAaImDVc"},
	)
	require.NoError(t, err)
	assert.Equal(t, "https://youtu.be/XsipAaImDVc", stub.got)

	result, ok := msg.(*structpb.Struct)
	require.True(t, ok)
	assert.Equal(t, map[string]any{
		"platform":    "youtube",
		"url":         "https://www.youtube.com/shorts/XsipAaImDVc",
		"title":       "White Sauce Pasta",
		"description": "INGREDIENTS:\n2 cups Penne Pasta",
	}, result.AsMap())
}

func TestMCPFetchVideo_Errors(t *testing.T) {
	tests := []struct {
		err  error
		code connect.Code
	}{
		{services.ErrVideoInstagram, connect.CodeInvalidArgument},
		{services.ErrVideoUnsupportedURL, connect.CodeInvalidArgument},
		{services.ErrVideoNotFound, connect.CodeNotFound},
		{fmt.Errorf("%w: HTTP 429", services.ErrVideoFetch), connect.CodeUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			_, err := handlerWithFetcher(
				&stubVideoFetcher{video: nil, err: tt.err, got: ""},
			).mcpFetchVideo(context.Background(), mcpFetchVideoArgs{URL: "x"})
			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.code, connect.CodeOf(err))
		})
	}
}
