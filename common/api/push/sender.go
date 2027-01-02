package push

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

const (
	pushTTL      = 24 * time.Hour
	clientTimout = 10 * time.Second
)

// WebPushSender sends notifications with the Web Push protocol and VAPID.
type WebPushSender struct {
	config Config
	client *http.Client
}

// NewWebPushSender returns a sender for config.
func NewWebPushSender(config Config) *WebPushSender {
	return &WebPushSender{
		config: config,
		client: &http.Client{Timeout: clientTimout},
	}
}

// Send delivers n to sub.
func (s *WebPushSender) Send(
	ctx context.Context, sub Subscription, n Notification,
) error {
	payload, err := json.Marshal(n)
	if err != nil {
		return fmt.Errorf("encode push payload: %w", err)
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload,
		&webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys: webpush.Keys{
				Auth: sub.Auth, P256dh: sub.P256dh,
			},
		},
		&webpush.Options{
			HTTPClient:      s.client,
			RecordSize:      0,
			Subscriber:      s.config.Subject,
			Topic:           "",
			TTL:             int(pushTTL.Seconds()),
			Urgency:         webpush.UrgencyNormal,
			VAPIDPublicKey:  s.config.PublicKey,
			VAPIDPrivateKey: s.config.PrivateKey,
			VapidExpiration: time.Time{},
		},
	)
	if err != nil {
		return fmt.Errorf("send push: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	default:
		return fmt.Errorf("push service answered %d", resp.StatusCode)
	}
}
