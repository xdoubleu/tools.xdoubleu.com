package services

import (
	"log/slog"

	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/kit/threading"
	"tools.xdoubleu.com/common/api/kit/webfetch"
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
	mail Mail,
	webURL string,
	received ReceivedMail,
	pushNotifier PushNotifier,
) *Services {
	feedService := NewFeedService(
		logger,
		background,
		stores.Feeds,
		stores.Items,
		stores.FilterRules,
		webFetchClient,
		inboundDomain,
		mail,
		webURL,
		received,
	)
	feedService.emailPrefs = stores.Email
	feedService.push = pushNotifier
	email := NewDailyEmailService(
		logger,
		stores.Email,
		feedService,
		stores.Feeds,
		mail,
		webURL,
	)
	email.push = pushNotifier
	return &Services{
		Auth:  authService,
		Feeds: feedService,
		Email: email,
	}
}
