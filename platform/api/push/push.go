// Package push stores Web Push subscriptions and sends notifications to them.
// Apps opt in on the page side; any part of the platform that has a push
// service can notify a person later, for example a message or an alert.
package push

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

const (
	maxEndpointLength = 2048
	maxKeyLength      = 512
	maxTitleLength    = 200
	maxBodyLength     = 4000
)

var (
	// ErrNotConfigured means the VAPID keys are not set, so nothing can be sent.
	ErrNotConfigured = errors.New("web push is not configured")
	// ErrInvalidSubscription is a subscription that is not a Web Push subscription.
	ErrInvalidSubscription = errors.New("invalid push subscription")
	// ErrGone means the push service no longer knows the subscription.
	ErrGone = errors.New("push subscription is gone")
)

// Notification is what a device shows. URL is opened when it is tapped.
type Notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
}

// Subscription is one browser's push subscription, belonging to one person.
type Subscription struct {
	UserID    string
	Endpoint  string
	P256dh    string
	Auth      string
	CreatedAt time.Time
}

// Input is what a browser sends to subscribe.
type Input struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// Store keeps the subscriptions of a database.
type Store interface {
	Save(ctx context.Context, sub Subscription) error
	Delete(ctx context.Context, userID, endpoint string) error
	List(ctx context.Context, userID string) ([]Subscription, error)
	ListAll(ctx context.Context) ([]Subscription, error)
}

// Sender delivers a notification to one subscription. It returns ErrGone when
// the subscription has expired and must be removed.
type Sender interface {
	Send(ctx context.Context, sub Subscription, n Notification) error
}

// Config is the VAPID key pair and contact the owner supplies as secrets.
type Config struct {
	PublicKey  string
	PrivateKey string
	Subject    string
}

// Enabled reports whether the VAPID settings are complete.
func (c Config) Enabled() bool {
	return c.PublicKey != "" && c.PrivateKey != "" && c.Subject != ""
}

// ReadConfig reads the VAPID settings from the environment. Without any of
// them push is off; a partial or malformed set is an error.
func ReadConfig(env func(string) string) (Config, error) {
	cfg := Config{
		PublicKey:  env("WEB_PUSH_VAPID_PUBLIC_KEY"),
		PrivateKey: env("WEB_PUSH_VAPID_PRIVATE_KEY"),
		Subject:    env("WEB_PUSH_SUBJECT"),
	}
	if cfg.PublicKey == "" && cfg.PrivateKey == "" && cfg.Subject == "" {
		return Config{PublicKey: "", PrivateKey: "", Subject: ""}, nil
	}
	if !cfg.Enabled() {
		return Config{}, errors.New("WEB_PUSH_VAPID_PUBLIC_KEY, " +
			"WEB_PUSH_VAPID_PRIVATE_KEY and WEB_PUSH_SUBJECT must all be set")
	}
	if !strings.HasPrefix(cfg.Subject, "mailto:") &&
		!strings.HasPrefix(cfg.Subject, "https://") {
		return Config{}, errors.New("WEB_PUSH_SUBJECT must be a mailto: or https: address")
	}
	return cfg, nil
}

// Service keeps subscriptions and sends notifications to a person's devices.
type Service struct {
	store     Store
	sender    Sender
	publicKey string
	logger    *slog.Logger
}

// NewService returns the service. sender is nil when push is not configured.
func NewService(
	store Store, sender Sender, publicKey string, logger *slog.Logger,
) *Service {
	return &Service{
		store: store, sender: sender, publicKey: publicKey, logger: logger,
	}
}

// PublicKey is the VAPID public key a browser subscribes with. Empty disables
// the permission flow.
func (s *Service) PublicKey() string { return s.publicKey }

// Subscribe saves a browser's subscription for userID.
func (s *Service) Subscribe(ctx context.Context, userID string, in Input) error {
	if s.sender == nil {
		return ErrNotConfigured
	}
	sub, err := validSubscription(userID, in)
	if err != nil {
		return err
	}
	return s.store.Save(ctx, sub)
}

func validSubscription(userID string, in Input) (Subscription, error) {
	endpoint := strings.TrimSpace(in.Endpoint)
	p256dh := strings.TrimSpace(in.P256dh)
	auth := strings.TrimSpace(in.Auth)
	if userID == "" || endpoint == "" || p256dh == "" || auth == "" ||
		len(endpoint) > maxEndpointLength || len(p256dh) > maxKeyLength ||
		len(auth) > maxKeyLength {
		return Subscription{}, ErrInvalidSubscription
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return Subscription{}, ErrInvalidSubscription
	}
	// The browser sends base64url without padding.
	for _, value := range []string{p256dh, auth} {
		if strings.IndexFunc(value, isNotBase64URL) >= 0 {
			return Subscription{}, ErrInvalidSubscription
		}
	}
	return Subscription{
		UserID: userID, Endpoint: endpoint, P256dh: p256dh, Auth: auth,
		CreatedAt: time.Now(),
	}, nil
}

// Unsubscribe removes the subscription of userID at endpoint.
func (s *Service) Unsubscribe(
	ctx context.Context, userID, endpoint string,
) error {
	return s.store.Delete(ctx, userID, strings.TrimSpace(endpoint))
}

// Notify sends n to every device of userID and returns how many got it. A
// subscription the push service forgot is removed. One failing device does not
// stop the others.
func (s *Service) Notify(
	ctx context.Context, userID string, n Notification,
) (int, error) {
	if s.sender == nil {
		return 0, ErrNotConfigured
	}
	subs, err := s.store.List(ctx, userID)
	if err != nil {
		return 0, err
	}
	return s.sendAll(ctx, subs, n)
}

// NotifyAll sends n to every subscribed device of every user and returns how
// many got it. It serves alerts that belong to the owner of the whole instance.
func (s *Service) NotifyAll(
	ctx context.Context, n Notification,
) (int, error) {
	if s.sender == nil {
		return 0, ErrNotConfigured
	}
	subs, err := s.store.ListAll(ctx)
	if err != nil {
		return 0, err
	}
	return s.sendAll(ctx, subs, n)
}

func (s *Service) sendAll(
	ctx context.Context, subs []Subscription, n Notification,
) (int, error) {
	n.Title = strings.TrimSpace(n.Title)
	if n.Title == "" {
		n.Title = "Notification"
	}
	if len(n.Title) > maxTitleLength {
		n.Title = n.Title[:maxTitleLength]
	}
	if len(n.Body) > maxBodyLength {
		n.Body = n.Body[:maxBodyLength]
	}
	sent := 0
	var failed error
	for _, sub := range subs {
		sendErr := s.sender.Send(ctx, sub, n)
		switch {
		case sendErr == nil:
			sent++
		case errors.Is(sendErr, ErrGone):
			if delErr := s.store.Delete(ctx, sub.UserID, sub.Endpoint); delErr != nil {
				s.logger.ErrorContext(ctx, "could not delete an expired push subscription",
					slog.Any("error", delErr))
			}
		default:
			s.logger.ErrorContext(ctx, "could not send a push notification",
				slog.Any("error", sendErr))
			failed = errors.Join(failed, sendErr)
		}
	}
	if sent == 0 && failed != nil {
		return 0, fmt.Errorf("push notification failed: %w", failed)
	}
	return sent, nil
}

func isNotBase64URL(r rune) bool {
	return !strings.ContainsRune(
		"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_=", r,
	)
}

type serviceContextKey struct{}

// WithService puts svc on ctx so an app can notify people with it.
func WithService(ctx context.Context, svc *Service) context.Context {
	return context.WithValue(ctx, serviceContextKey{}, svc)
}

// FromContext returns the push service of the process, or nil when push is off.
func FromContext(ctx context.Context) *Service {
	svc, _ := ctx.Value(serviceContextKey{}).(*Service)
	return svc
}
