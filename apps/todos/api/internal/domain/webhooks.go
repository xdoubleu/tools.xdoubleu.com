package domain

import "time"

// Webhook is a named inbound hook owned by a user and bound to a project. Its
// bearer token is Pocket ID's access token and is never stored.
type Webhook struct {
	ID          string
	OwnerUserID string
	ProjectID   string
	Name        string
	CreatedAt   time.Time
}

// WebhookEnvelope is the payload a webhook accepts. Pointer fields distinguish
// an omitted field from an explicit empty value on updates.
type WebhookEnvelope struct {
	ExternalID  string    `json:"externalId,omitempty"`
	Title       *string   `json:"title,omitempty"`
	Description *string   `json:"description,omitempty"`
	Section     *string   `json:"section,omitempty"`
	Labels      *[]string `json:"labels,omitempty"`
	Priority    *int      `json:"priority,omitempty"`
	Comment     *string   `json:"comment,omitempty"`
}
