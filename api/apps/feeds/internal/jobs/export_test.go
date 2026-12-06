package jobs

import "time"

// SetNow fixes the job's clock.
func (j *DailyEmailJob) SetNow(now func() time.Time) { j.now = now }
