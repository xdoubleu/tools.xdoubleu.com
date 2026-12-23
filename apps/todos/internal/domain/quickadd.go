package domain

import (
	"strings"
	"time"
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
	"p1": MaxPriority,
	"p2": MaxPriority - 1,
	"p3": MaxPriority - p3Offset,
	"p4": MaxPriority - p4Offset,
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

	title, due, rule, _ := ParseDateFromTitle(strings.Join(titleTokens, " "), now)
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
