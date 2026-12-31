package postgres

import (
	"context"
	"encoding/json"
	"time"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/apps/alerts/api/internal/outbound/postgres/sqlc"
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
	row, err := sqlc.New(r.db).InsertDelivery(ctx, sqlc.InsertDeliveryParams{
		ReceivedAt:  d.ReceivedAt,
		Source:      d.Source,
		Rule:        d.Rule,
		Fingerprint: d.Fingerprint,
		Severity:    d.Severity,
		Summary:     d.Summary,
		SourceUrl:   d.SourceURL,
		Labels:      raw,
		Destination: d.Destination,
		Status:      d.Status,
		Error:       d.Error,
		Result:      d.Result,
	})
	if err != nil {
		return domain.Delivery{}, err
	}
	d.ID, d.ReceivedAt = row.ID, row.ReceivedAt
	d.Labels = labels
	return d, nil
}

// ListDeliveries returns the newest deliveries first.
func (r *Repository) ListDeliveries(
	ctx context.Context, limit int,
) ([]domain.Delivery, error) {
	limit32 := int32(limit) //nolint:gosec // limit is clamped
	rows, err := sqlc.New(r.db).ListDeliveries(ctx, limit32)
	if err != nil {
		return nil, err
	}
	deliveries := make([]domain.Delivery, 0, len(rows))
	for _, row := range rows {
		d := domain.Delivery{
			ID:          row.ID,
			ReceivedAt:  row.ReceivedAt,
			Source:      row.Source,
			Rule:        row.Rule,
			Fingerprint: row.Fingerprint,
			Severity:    row.Severity,
			Summary:     row.Summary,
			SourceURL:   row.SourceUrl,
			Destination: row.Destination,
			Status:      row.Status,
			Error:       row.Error,
			Result:      row.Result,
			Labels:      map[string]string{},
		}
		if len(row.Labels) > 0 {
			if err = json.Unmarshal(row.Labels, &d.Labels); err != nil {
				return nil, err
			}
		}
		if d.Labels == nil {
			d.Labels = map[string]string{}
		}
		deliveries = append(deliveries, d)
	}
	return deliveries, nil
}
