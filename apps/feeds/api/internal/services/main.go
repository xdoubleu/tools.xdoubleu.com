package services

import (
	"log/slog"

	"tools.xdoubleu.com/kit/api/threading"
	"tools.xdoubleu.com/kit/api/webfetch"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/notifications"
)

type Services struct {
	Auth  auth.Service
	Feeds *FeedService
	Email *DailyEmailService
}

// Stores are the storage ports the services run on.
type Stores struct {
	Feeds       feedsStore
	Items       itemsStore
	FilterRules filterRulesStore
	Email       emailPreferencesStore
}

func New(
	logger *slog.Logger,
	background *threading.Background,
	stores Stores,
	webFetchClient webfetch.Client,
	inboundDomain string,
	authService auth.Service,
	notifications *notifications.Service,
	users userLookup,
	webURL string,
	mail ReceivedMail,
) *Services {
	feedService := NewFeedService(
		logger,
		background,
		stores.Feeds,
		stores.Items,
		stores.FilterRules,
		webFetchClient,
		inboundDomain,
		notifications,
		users,
		webURL,
		mail,
	)
	return &Services{
		Auth:  authService,
		Feeds: feedService,
		Email: NewDailyEmailService(
			logger,
			stores.Email,
			feedService,
			stores.Feeds,
			notifications,
			users,
			webURL,
		),
	}
}
