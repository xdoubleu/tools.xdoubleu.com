package sqlite

import (
	"context"
	"database/sql"
	"math"
	"regexp"
	"sort"
	"strconv"
	"time"

	"tools.xdoubleu.com/wardkeep/models"
)

const (
	maxRedListed   = 50
	maxNoPRListed  = 10
	medianFraction = 0.5
	p90Fraction    = 0.9
)

// phaseNames are the phases Stats lists, in order; each has a column in statsRow.
func phaseNames() []string {
	return []string{"pickup", "agent", "gates", "publish", "ci", "merge", "total"}
}

const day24 = 24 * time.Hour

// percentile is the interpolated percentile of sorted values (percentile_cont).
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return sorted[lo] + (sorted[hi]-sorted[lo])*(pos-float64(lo))
}

// dayStat is what Stats gathers per UTC day.
type dayStat struct {
	jobs       int
	totals     []float64
	green, red int
}

// Stats summarises the jobs created since the given time: where their time went per
// phase, a per-day trend with the first-CI verdicts, and the pull requests whose
// first settled CI run was red. Pickup is the wait from queued to started.
func (r *jobs) Stats(
	ctx context.Context,
	since time.Time,
) (*models.FactoryJobStats, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, COALESCE((SELECT number FROM tasks WHERE id = task_id), 0),
			pr_url, created_at,
			(started_at - created_at) / 1e6, agent_seconds, gates_seconds,
			publish_seconds, ci_seconds, merge_seconds, total_seconds, first_pr_ci
		FROM jobs WHERE created_at >= ? AND kind = 'task'
		ORDER BY created_at DESC`, micros(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := phaseNames()
	values := map[string][]float64{}
	days := map[time.Time]*dayStat{}
	out := models.FactoryJobStats{Phases: nil, Days: nil, Red: nil}
	for rows.Next() {
		var f models.RedFirstRun
		var created int64
		var first sql.NullString
		var phase [7]sql.NullFloat64
		if err = rows.Scan(&f.JobID, &f.TaskNumber, &f.PRURL, &created, &phase[0],
			&phase[1], &phase[2], &phase[3], &phase[4], &phase[5], &phase[6],
			&first); err != nil {
			return nil, err
		}
		f.CreatedAt = fromMicros(created)
		for i, v := range phase {
			if v.Valid {
				values[names[i]] = append(values[names[i]], v.Float64)
			}
		}
		at := f.CreatedAt.Truncate(day24)
		if days[at] == nil {
			days[at] = &dayStat{jobs: 0, totals: nil, green: 0, red: 0}
		}
		days[at].add(phase[6], first.String)
		if first.String == "failing" && len(out.Red) < maxRedListed {
			out.Red = append(out.Red, f)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	out.Phases = phaseStats(names, values)
	out.Days = dayStats(days)
	return &out, nil
}

func (d *dayStat) add(total sql.NullFloat64, firstCI string) {
	d.jobs++
	if total.Valid {
		d.totals = append(d.totals, total.Float64)
	}
	switch firstCI {
	case "passing":
		d.green++
	case "failing":
		d.red++
	}
}

func phaseStats(names []string, values map[string][]float64) []models.PhaseStat {
	var out []models.PhaseStat
	for _, name := range names {
		v := values[name]
		if len(v) == 0 {
			continue
		}
		sort.Float64s(v)
		out = append(out, models.PhaseStat{
			Phase: name, Jobs: len(v), Median: percentile(v, medianFraction),
			P90: percentile(v, p90Fraction),
		})
	}
	return out
}

func dayStats(days map[time.Time]*dayStat) []models.JobDay {
	keys := make([]time.Time, 0, len(days))
	for k := range days {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].Before(keys[j]) })
	var out []models.JobDay
	for _, k := range keys {
		d := days[k]
		sort.Float64s(d.totals)
		out = append(out, models.JobDay{
			Day: k, Jobs: d.jobs, MedianTotal: percentile(d.totals, medianFraction),
			FirstGreen: d.green, FirstRed: d.red,
		})
	}
	return out
}

// explained matches an outcome that deliberately ends without a pull request.
var explained = regexp.MustCompile(`(^|\n)\s*(Already-fixed|Sandbox-fix):`)

// notSuperseded drops jobs whose task has a later job that opened a pull request.
const notSuperseded = `NOT EXISTS (SELECT 1 FROM jobs later
	WHERE later.task_id = jobs.task_id AND later.pr_url <> ''
	AND later.finished_at >= jobs.finished_at)`

// FailureCounts counts open pull requests with failing CI, and the jobs that
// finished since the given time without a pull request or with an outcome that
// admits the work was not checked. Routine jobs are skipped, and so are jobs whose
// outcome deliberately ends without a pull request and jobs a later job of the task
// superseded. The tasks of the counted jobs are named.
func (r *jobs) FailureCounts(
	ctx context.Context,
	since, stuckBefore time.Time,
) (models.FailureCounts, error) {
	c := models.FailureCounts{
		RedPullRequests: 0, JobsWithoutPR: 0, NoPRTasks: []string{},
		UnverifiedOutcome: 0, StuckPullRequests: 0,
	}
	err := r.db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM linked_pull_requests
				WHERE state = 'open' AND ci = 'failing'),
			(SELECT count(*) FROM jobs
				WHERE finished_at >= ? AND routine = '' AND `+notSuperseded+`
				AND (outcome LIKE '%not verified%' OR outcome LIKE '%could not run%')),
			(SELECT count(*) FROM linked_pull_requests
				WHERE state = 'open' AND mergeable <> '' AND unmergeable_since < ?)`,
		micros(since), micros(stuckBefore),
	).Scan(&c.RedPullRequests, &c.UnverifiedOutcome, &c.StuckPullRequests)
	if err != nil {
		return models.FailureCounts{}, err
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT task_id, outcome,
			COALESCE((SELECT number FROM tasks WHERE id = task_id), 0)
		FROM jobs
		WHERE status = 'succeeded' AND pr_url = '' AND routine = ''
			AND finished_at >= ? AND `+notSuperseded, micros(since))
	if err != nil {
		return models.FailureCounts{}, err
	}
	defer rows.Close()
	numbers := map[int64]bool{}
	for rows.Next() {
		var task sql.NullString
		var outcome string
		var number int64
		if err = rows.Scan(&task, &outcome, &number); err != nil {
			return models.FailureCounts{}, err
		}
		if explained.MatchString(outcome) {
			continue
		}
		c.JobsWithoutPR++
		if task.Valid {
			numbers[number] = true
		}
	}
	if err = rows.Err(); err != nil {
		return models.FailureCounts{}, err
	}
	sorted := make([]int64, 0, len(numbers))
	for n := range numbers {
		sorted = append(sorted, n)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	for _, n := range sorted[:min(len(sorted), maxNoPRListed)] {
		c.NoPRTasks = append(c.NoPRTasks, "T-"+strconv.FormatInt(n, 10))
	}
	return c, nil
}
