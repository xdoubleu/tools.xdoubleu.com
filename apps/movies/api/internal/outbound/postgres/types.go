package postgres

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func datePtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	return &d.Time
}

func dateOf(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{Time: time.Time{}, InfinityModifier: pgtype.Finite, Valid: false}
	}
	return pgtype.Date{Time: *t, InfinityModifier: pgtype.Finite, Valid: true}
}

func intPtr(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func int4Of(n *int) pgtype.Int4 {
	if n == nil {
		return pgtype.Int4{Int32: 0, Valid: false}
	}
	return pgtype.Int4{Int32: int32(*n), Valid: true} //nolint:gosec // small values
}

func int2Ptr(v pgtype.Int2) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int16)
	return &n
}

func int2Of(n *int) pgtype.Int2 {
	if n == nil {
		return pgtype.Int2{Int16: 0, Valid: false}
	}
	return pgtype.Int2{Int16: int16(*n), Valid: true} //nolint:gosec // 1-5 rating
}

func timesOf(ts []pgtype.Timestamptz) []*time.Time {
	out := make([]*time.Time, len(ts))
	for i, t := range ts {
		if t.Valid {
			v := t.Time
			out[i] = &v
		}
	}
	return out
}

func timestampsOf(ts []*time.Time) []pgtype.Timestamptz {
	out := make([]pgtype.Timestamptz, len(ts))
	for i, t := range ts {
		if t != nil {
			out[i] = pgtype.Timestamptz{
				Time: *t, InfinityModifier: pgtype.Finite, Valid: true,
			}
		}
	}
	return out
}
