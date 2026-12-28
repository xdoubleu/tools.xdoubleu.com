package http

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// Kepub says whether a book can go to a Kobo yet.
type Kepub struct {
	HasEPUB bool `json:"hasEpub"`
	HasPDF  bool `json:"hasPdf"`
	// Empty when nobody asked for one.
	Status string `json:"status,omitempty" enum:"ready,converting,failed"`
}

func (h *Handler) kepub(ctx context.Context, in *Path) (*answer[Kepub], error) {
	return one(ctx, h, func(v services.KEPUBStatusView) Kepub {
		return Kepub{HasEPUB: v.HasEPUB, HasPDF: v.HasPDF, Status: v.KepubStatus}
	})(h.services.Library.KEPUBStatus(ctx, visitor(ctx), idOf(in.ID)))
}

func (h *Handler) convert(ctx context.Context, in *Path) (*struct{}, error) {
	_, err := h.services.Library.RequestKEPUB(ctx, visitor(ctx), idOf(in.ID))
	return h.done(ctx, err)
}

// koboSync also has the file made that a Kobo reads.
func (h *Handler) koboSync(ctx context.Context, in *Path) (*struct{}, error) {
	_, err := h.services.Library.EnableKoboSync(ctx, visitor(ctx), idOf(in.ID))
	return h.done(ctx, err)
}

func (h *Handler) koboUnsync(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.services.Books.SetTag(
		ctx, visitor(ctx), idOf(in.ID), domain.TagKoboSync, false,
	))
}

// Device is a Kobo that someone connected.
type Device struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Serial     string     `json:"serial,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastSeenAt *time.Time `json:"lastSeenAt,omitempty"`
	// Whether its requests are being logged.
	Logging bool `json:"logging"`
}

// NewDevice is a Kobo to connect.
type NewDevice struct {
	Body struct {
		Name   string `json:"name" minLength:"1" maxLength:"100"`
		Serial string `json:"serial,omitempty" maxLength:"100"`
	}
}

// Connected is a Kobo that was just connected.
type Connected struct {
	ID string `json:"id"`
	// Where it syncs from now on. This holds its secret, and is told only once.
	Path string `json:"path"`
}

func (h *Handler) connect(
	ctx context.Context, in *NewDevice,
) (*answer[Connected], error) {
	device, token, err := h.services.Kobo.RegisterKoboDevice(
		ctx, visitor(ctx), in.Body.Name, in.Body.Serial,
	)
	return one(ctx, h, func(d domain.KoboDevice) Connected {
		return Connected{ID: d.ID, Path: "/books/kobo/" + token}
	})(device, err)
}

func (h *Handler) devices(ctx context.Context, _ *struct{}) (*answers[Device], error) {
	return many(ctx, h, func(d domain.KoboDevice) Device {
		return Device{
			ID: d.ID, Name: d.Name, Serial: d.Serial,
			CreatedAt: d.CreatedAt, LastSeenAt: d.LastSeenAt,
			Logging: d.LoggingEnabled,
		}
	})(h.services.Library.KoboDevices(ctx, visitor(ctx)))
}

func (h *Handler) disconnect(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.services.Kobo.DisconnectKoboDevice(
		ctx, visitor(ctx), idOf(in.ID),
	))
}
