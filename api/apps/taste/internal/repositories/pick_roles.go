package repositories

import "tools.xdoubleu.com/apps/taste/internal/services"

var (
	_ services.PickReader    = (*RecommendationsRepository)(nil)
	_ services.PickResponder = (*RecommendationsRepository)(nil)
	_ services.PickRuns      = (*RecommendationsRepository)(nil)
)
