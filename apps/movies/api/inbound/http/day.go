package http

import "time"

// Day is a calendar day, without a time or a time zone: "2026-12-27".
type Day time.Time

// MarshalText writes the day as YYYY-MM-DD.
func (d Day) MarshalText() ([]byte, error) {
	return []byte(time.Time(d).Format(time.DateOnly)), nil
}

// UnmarshalText reads YYYY-MM-DD.
func (d *Day) UnmarshalText(text []byte) error {
	day, err := time.Parse(time.DateOnly, string(text))
	*d = Day(day)
	return err
}
