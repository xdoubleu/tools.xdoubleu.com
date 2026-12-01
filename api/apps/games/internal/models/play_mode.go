package models

import "fmt"

// PlayMode filters library reads by the user-set co-op flag.
type PlayMode int

const (
	PlayModeAll PlayMode = iota
	PlayModeSolo
	PlayModeCoOp
)

// CoOpFilter is the co_op value a read matches; nil matches every game.
func (m PlayMode) CoOpFilter() *bool {
	if m == PlayModeSolo || m == PlayModeCoOp {
		coOp := m == PlayModeCoOp
		return &coOp
	}
	return nil
}

// Matches reports whether a game's co-op flag passes the filter.
func (m PlayMode) Matches(coOp bool) bool {
	filter := m.CoOpFilter()
	return filter == nil || *filter == coOp
}

// ParsePlayMode parses a named play-mode filter; "" and "all" mean every game.
func ParsePlayMode(value string) (PlayMode, error) {
	switch value {
	case "", "all":
		return PlayModeAll, nil
	case "solo":
		return PlayModeSolo, nil
	case "co-op":
		return PlayModeCoOp, nil
	default:
		return PlayModeAll, fmt.Errorf("invalid play mode %q", value)
	}
}
