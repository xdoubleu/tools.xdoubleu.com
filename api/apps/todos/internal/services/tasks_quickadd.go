package services

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/internal/models"
)

// QuickParse is the result of reading a quick-add line. Project and Labels are
// names, resolved against the user's own by QuickAdd.
type QuickParse struct {
	Title    string
	Project  string
	Labels   []string
	Priority int
	Due      *time.Time
	Deadline *time.Time
	// RecurRule is the stored form, empty for a one-off task.
	RecurRule string
}

const (
	p3Offset = 2
	p4Offset = 3
)

// priorityByToken maps p1 (most urgent) to p4 onto the task priority scale.
var priorityByToken = map[string]int{ //nolint:gochecknoglobals //constant lookup
	"p1": models.MaxPriority,
	"p2": models.MaxPriority - 1,
	"p3": models.MaxPriority - p3Offset,
	"p4": models.MaxPriority - p4Offset,
}

// parseDeadlineTok parses a "!<date>" token. skip is the number of extra
// tokens consumed ("!next friday"); ok is false when the token is not a date
// and stays in the title.
func parseDeadlineTok(
	tok string, tokens []string, i int, now time.Time,
) (*time.Time, int, bool) {
	raw := tok[1:]
	skip := 0
	if strings.EqualFold(raw, "next") && i+1 < len(tokens) {
		raw += " " + tokens[i+1]
		skip = 1
	}
	d, _, err := parseHumanDate(raw, now, false)
	if err != nil || d == nil {
		return nil, 0, false
	}
	return d, skip, true
}

// ParseQuickAdd reads Todoist-style shortcuts from input: #project, @label,
// p1-p4, !deadline, an ISO or natural-language date, and "every …" recurrence.
// Everything else is the title.
func ParseQuickAdd(input string, now time.Time) QuickParse {
	var p QuickParse
	tokens := strings.Fields(input)
	titleTokens := make([]string, 0, len(tokens))

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		prio, isPrio := priorityByToken[strings.ToLower(tok)]
		switch {
		case isPrio:
			p.Priority = prio
		case strings.HasPrefix(tok, "@") && len(tok) > 1:
			p.Labels = append(p.Labels, tok[1:])
		case strings.HasPrefix(tok, "#") && len(tok) > 1:
			p.Project = tok[1:]
		case strings.HasPrefix(tok, "!") && len(tok) > 1:
			d, skip, ok := parseDeadlineTok(tok, tokens, i, now)
			if !ok {
				titleTokens = append(titleTokens, tok)
				continue
			}
			p.Deadline = d
			i += skip
		case isoDatePattern.MatchString(tok) && p.Due == nil:
			if d, err := time.Parse(time.DateOnly, tok); err == nil {
				p.Due = &d
			} else {
				titleTokens = append(titleTokens, tok)
			}
		default:
			titleTokens = append(titleTokens, tok)
		}
	}

	title, due, rule, _ := parseDateFromTitle(strings.Join(titleTokens, " "), now)
	if due != nil {
		p.Due = due
	}
	p.RecurRule = rule
	p.Title = strings.Join(strings.Fields(title), " ")
	return p
}

// FormatRecur converts a stored recurrence rule to its input form, such as
// "every thursday"; unknown rules give "".
func FormatRecur(rule string) string {
	return recurRuleToInput(rule)
}

// ParseQuickAdd previews what QuickAdd would read from input, without storing
// anything. today is the caller's local date; the zero time means the server's.
func (s *TodosService) ParseQuickAdd(input string, today time.Time) QuickParse {
	return ParseQuickAdd(input, s.day(today))
}

func (s *TodosService) day(today time.Time) time.Time {
	if today.IsZero() {
		today = s.now().UTC()
	}
	return time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
}

// QuickAdd creates a task from input. Unknown #project and @label names are
// created. A valid id makes a replayed add idempotent.
func (s *TodosService) QuickAdd(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	input string,
	today time.Time,
) (models.Task, error) {
	p := ParseQuickAdd(input, s.day(today))
	in := models.TaskInput{
		Title:       p.Title,
		Description: "",
		ProjectID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		DueDate:     p.Due,
		Deadline:    p.Deadline,
		RecurRule:   FormatRecur(p.RecurRule),
		Priority:    p.Priority,
		LabelIDs:    nil,
	}
	// Validate before creating projects and labels the task would not use.
	if _, err := normalizeTask(in); err != nil {
		return models.Task{}, err
	}

	if p.Project != "" {
		id, err := s.projectByName(ctx, userID, p.Project)
		if err != nil {
			return models.Task{}, err
		}
		in.ProjectID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if len(p.Labels) > 0 {
		ids, err := s.labelsByName(ctx, userID, p.Labels)
		if err != nil {
			return models.Task{}, err
		}
		in.LabelIDs = ids
	}
	return s.CreateTask(ctx, userID, id, in)
}

func (s *TodosService) projectByName(
	ctx context.Context,
	userID, name string,
) (uuid.UUID, error) {
	projects, err := s.projects.ListProjects(ctx, userID)
	if err != nil {
		return uuid.Nil, err
	}
	for _, p := range projects {
		if strings.EqualFold(p.Name, name) {
			return uuid.Parse(p.ID)
		}
	}
	created, err := s.CreateProject(
		ctx, userID, uuid.NullUUID{UUID: uuid.Nil, Valid: false}, name, "",
	)
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.Parse(created.ID)
}

func (s *TodosService) labelsByName(
	ctx context.Context,
	userID string,
	names []string,
) ([]uuid.UUID, error) {
	labels, err := s.labels.ListLabels(ctx, userID)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]string, len(labels))
	for _, l := range labels {
		byName[strings.ToLower(l.Name)] = l.ID
	}
	ids := make([]uuid.UUID, 0, len(names))
	for _, name := range names {
		raw, ok := byName[strings.ToLower(name)]
		if !ok {
			created, createErr := s.CreateLabel(
				ctx, userID, uuid.NullUUID{UUID: uuid.Nil, Valid: false}, name, "",
			)
			if createErr != nil {
				return nil, createErr
			}
			raw = created.ID
			byName[strings.ToLower(name)] = raw
		}
		id, parseErr := uuid.Parse(raw)
		if parseErr != nil {
			return nil, parseErr
		}
		ids = append(ids, id)
	}
	return ids, nil
}
