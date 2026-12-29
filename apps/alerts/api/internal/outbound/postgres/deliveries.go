package postgres

import (
	"context"
	"encoding/json"
	"time"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
)

// InsertDelivery stores one delivery and returns its id and receipt time.
func (r *Repository) InsertDelivery(
	ctx context.Context, d domain.Delivery,
) (domain.Delivery, error) {
	labels := d.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	raw, err := json.Marshal(labels)
	if err != nil {
		return domain.Delivery{}, err
	}
	if d.ReceivedAt.IsZero() {
		d.ReceivedAt = time.Now().UTC()
	}
	err = r.db.QueryRow(ctx, `
		INSERT INTO alerts.deliveries (
			received_at, source, rule, fingerprint, severity, summary, source_url,
			labels, destination, status, error, result
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10, $11, $12)
		RETURNING id::text, received_at`,
		d.ReceivedAt, d.Source, d.Rule, d.Fingerprint, d.Severity, d.Summary,
		d.SourceURL, string(raw), d.Destination, d.Status, d.Error, d.Result,
	).Scan(&d.ID, &d.ReceivedAt)
	if err != nil {
		return domain.Delivery{}, err
	}
	d.Labels = labels
	return d, nil
}

// ListDeliveries returns the newest deliveries first.
func (r *Repository) ListDeliveries(
	ctx context.Context, limit int,
) ([]domain.Delivery, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, received_at, source, rule, fingerprint, severity,
			summary, source_url, labels, destination, status, error, result
		FROM alerts.deliveries
		ORDER BY received_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	deliveries := []domain.Delivery{}
	for rows.Next() {
		var (
			d   domain.Delivery
			raw []byte
		)
		if err = rows.Scan(
			&d.ID, &d.ReceivedAt, &d.Source, &d.Rule, &d.Fingerprint,
			&d.Severity, &d.Summary, &d.SourceURL, &raw, &d.Destination,
			&d.Status, &d.Error, &d.Result,
		); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			if err = json.Unmarshal(raw, &d.Labels); err != nil {
				return nil, err
			}
		}
		if d.Labels == nil {
			d.Labels = map[string]string{}
		}
		deliveries = append(deliveries, d)
	}
	return deliveries, rows.Err()
}
