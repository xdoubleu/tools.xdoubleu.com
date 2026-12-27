// Package ical serves a plan as an iCal feed.
package ical

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/services"
)

const hoursPerDay = 24

// Handler serves plan feeds by iCal token.
type Handler struct {
	plans  *services.PlanService
	access Access
	app    string
	logger *slog.Logger
}

// Access says whether someone may open an app now.
type Access interface {
	CanOpen(ctx context.Context, userID, appName string) (bool, error)
}

// NewHandler returns a Handler backed by plans. A plan's feed works while its owner
// can open app.
func NewHandler(
	plans *services.PlanService, access Access, app string, logger *slog.Logger,
) *Handler {
	return &Handler{plans: plans, access: access, app: app, logger: logger}
}

func renderICalFeed(plan *domain.Plan, meals []domain.PlanMeal) string {
	var sb strings.Builder

	writeln := func(s string) {
		sb.WriteString(s)
		sb.WriteString("\r\n")
	}

	hideSlots := make(map[string]bool, len(plan.ICalHideSlots))
	for _, s := range plan.ICalHideSlots {
		hideSlots[s] = true
	}
	today := time.Now().UTC().Truncate(hoursPerDay * time.Hour)

	writeln("BEGIN:VCALENDAR")
	writeln("VERSION:2.0")
	writeln("PRODID:-//tools.xdoubleu.com//MealPlans//EN")
	writeln("CALSCALE:GREGORIAN")
	writeln("X-WR-CALNAME:" + escapeICalText(plan.Name))

	for _, meal := range meals {
		if hideSlots[meal.MealSlot] {
			continue
		}
		if plan.ICalHidePast && meal.MealDate.Before(today) {
			continue
		}
		dateStr := meal.MealDate.Format("20060102")

		var slot, dtstart, dtend string
		switch meal.MealSlot {
		case domain.SlotBreakfast:
			slot = "Breakfast"
			dtstart = dateStr + "T080000"
			dtend = dateStr + "T090000"
		case "evening":
			slot = "Evening"
			dtstart = dateStr + "T190000"
			dtend = dateStr + "T200000"
		default: // noon
			slot = "Noon"
			dtstart = dateStr + "T120000"
			dtend = dateStr + "T130000"
		}

		name := displayCustomName(meal.CustomName)
		if meal.RecipeName != "" {
			name = meal.RecipeName
		}
		summary := fmt.Sprintf("%s – %s (×%d)", slot, name, meal.Servings)

		dtstamp := time.Now().UTC().Format("20060102T150405Z")
		writeln("BEGIN:VEVENT")
		writeln("UID:" + meal.ID.String() + "@tools.xdoubleu.com")
		writeln("DTSTAMP:" + dtstamp)
		writeln("DTSTART:" + dtstart)
		writeln("DTEND:" + dtend)
		writeln("SUMMARY:" + escapeICalText(summary))
		writeln("END:VEVENT")
	}

	writeln("END:VCALENDAR")
	return sb.String()
}

func escapeICalText(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, ";", `\;`)
	s = strings.ReplaceAll(s, ",", `\,`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}

// ServeHTTP writes the feed for the token in the last path segment.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimSuffix(r.URL.Path, "/"), "/")
	raw := parts[len(parts)-1]
	raw = strings.TrimSuffix(raw, ".ics")

	token, err := uuid.Parse(raw)
	if err != nil {
		http.Error(w, "Plan not found", http.StatusNotFound)
		return
	}

	plan, err := h.plans.GetByICalToken(r.Context(), token)
	if err != nil {
		http.Error(w, "Plan not found", http.StatusNotFound)
		return
	}

	open, err := h.access.CanOpen(r.Context(), plan.OwnerUserID, h.app)
	if err != nil {
		http.Error(w, "Try again later", http.StatusServiceUnavailable)
		return
	}
	if !open {
		http.Error(w, "Plan not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="meal-plan.ics"`)
	if _, err = fmt.Fprint(w, renderICalFeed(plan, plan.Meals)); err != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write ical response",
			"error",
			err,
		)
	}
}
