// Package joblog is a job's log: the harness's output lines, kept for a while.
package joblog

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

const (
	// Retention is how long a job's log is kept.
	Retention = 30 * 24 * time.Hour

	maxEventsPerCall = 200
	maxEventsPerJob  = 5000
	maxEventBytes    = 32 * 1024
	maxKindLen       = 40
	// DefaultTail and MaxTail bound Tail.
	DefaultTail = 50
	MaxTail     = 200
	// readLimit is the most events one Read returns.
	readLimit = 500
	rawKind   = "raw"
)

// typePattern finds the type of a stream-json line that is no longer valid JSON
// because it was cut.
var typePattern = regexp.MustCompile(`^\{\s*"type"\s*:\s*"([A-Za-z0-9_]{1,40})"`)

// kindOf is a stream-json line's `type`, or "raw" for anything else.
func kindOf(line string) string {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal([]byte(line), &head) == nil {
		if head.Type == "" || len(head.Type) > maxKindLen {
			return rawKind
		}
		return head.Type
	}
	if m := typePattern.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return rawKind
}

// truncate keeps the first maxEventBytes of a line, on a rune boundary.
func truncate(line string) string {
	if len(line) <= maxEventBytes {
		return line
	}
	cut := line[:maxEventBytes]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}

// Jobs looks up the job a log belongs to.
type Jobs interface {
	Get(ctx context.Context, id uuid.UUID) (*domain.Job, error)
}

// Store is the storage of job events.
type Store interface {
	After(
		ctx context.Context,
		jobID uuid.UUID,
		afterSeq, limit int,
	) ([]domain.JobEvent, error)
	Append(
		ctx context.Context,
		jobID uuid.UUID,
		seqs []int32,
		kinds, payloads []string,
	) error
	DeleteBefore(
		ctx context.Context,
		cutoff time.Time,
	) (int64, error)
	Last(
		ctx context.Context,
		jobID uuid.UUID,
		limit int,
	) ([]domain.JobEvent, error)
}

// Log reads and writes job logs.
type Log struct {
	jobs   Jobs
	events Store
	now    func() time.Time
}

// New returns the job log over events.
func New(jobs Jobs, events Store) *Log {
	return &Log{jobs: jobs, events: events, now: time.Now}
}

// Append adds a batch of the harness's output lines to a running job's
// log, under the seq the runner numbered them with; those outside 1..5000 are
// dropped. The runner has already removed credential values. A job that is not
// running takes none, so a stopped job's runner stops being heard.
func (l *Log) Append(
	ctx context.Context,
	jobID uuid.UUID,
	lines []domain.JobLine,
) error {
	if len(lines) > maxEventsPerCall {
		return domain.Invalid("too many events in one call")
	}
	job, err := l.jobs.Get(ctx, jobID)
	if err != nil {
		return err
	}
	if job.Status != domain.JobRunning {
		return domain.Conflict("the job is no longer running")
	}
	seqs := make([]int32, 0, len(lines))
	kinds := make([]string, 0, len(lines))
	payloads := make([]string, 0, len(lines))
	for _, l := range lines {
		if l.Seq < 1 || l.Seq > maxEventsPerJob {
			continue
		}
		// Postgres text can't hold a NUL.
		line := strings.ReplaceAll(l.Line, "\x00", "")
		seqs = append(seqs, int32(l.Seq))
		kinds = append(kinds, kindOf(line))
		payloads = append(payloads, truncate(line))
	}
	return l.events.Append(ctx, jobID, seqs, kinds, payloads)
}

// Read is a job's log after afterSeq, for a human admin in a browser: it
// can hold code and file contents.
func (l *Log) Read(
	ctx context.Context,
	actor domain.Actor,
	jobID uuid.UUID,
	afterSeq int,
) ([]domain.JobEvent, error) {
	if !actor.IsBrowserAdmin() {
		return nil, domain.Forbidden(
			"only a human admin in a browser session can read a job log",
		)
	}
	if _, err := l.jobs.Get(ctx, jobID); err != nil {
		return nil, err
	}
	return l.events.After(ctx, jobID, max(afterSeq, 0), readLimit)
}

// Tail is a job and the last n events of its log (n capped at
// MaxTail), for any agent with factory read access, not only a human admin:
// the events have credential values removed, and the owner accepts that code and
// file contents of the job's repo reach those agents.
func (l *Log) Tail(
	ctx context.Context,
	jobID uuid.UUID,
	n int,
) (*domain.Job, []domain.JobEvent, error) {
	job, err := l.jobs.Get(ctx, jobID)
	if err != nil {
		return nil, nil, err
	}
	events, err := l.events.Last(ctx, jobID, min(max(n, 1), MaxTail))
	if err != nil {
		return nil, nil, err
	}
	return job, events, nil
}

// Prune deletes logs older than Retention.
func (l *Log) Prune(ctx context.Context) (int64, error) {
	return l.events.DeleteBefore(ctx, l.now().Add(-Retention))
}
