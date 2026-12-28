package http

import "time"

// Day is a calendar day, without a time or a time zone: "2026-12-27".
type Day time.Time

// UnmarshalText reads YYYY-MM-DD.
func (d *Day) UnmarshalText(text []byte) error {
	day, err := time.Parse(time.DateOnly, string(text))
	*d = Day(day)
	return err
}
