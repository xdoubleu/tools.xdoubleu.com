package boardmcp

//nolint:lll // struct tags can't wrap
type listTasksArgs struct {
	Status string `json:"status,omitempty"  jsonschema:"only tasks in this column: backlog, ready, in_progress, in_review, needs_you, testing or done"`
	RepoID string `json:"repo_id,omitempty" jsonschema:"only tasks of this repo id or owner/name"`
	Label  string `json:"label,omitempty"   jsonschema:"only tasks with this label, ignoring case"`
	Query  string `json:"query,omitempty"   jsonschema:"only tasks whose title or body contains this text, ignoring case"`
	Signal string `json:"signal,omitempty"  jsonschema:"only tasks whose source event signal matches: a source such as sentry, an external id, or source:external_id"`
}

//nolint:lll // struct tags can't wrap
type jobArgs struct {
	JobID string `json:"job_id"         jsonschema:"job id, from factory_get_task"`
	Tail  int    `json:"tail,omitempty" jsonschema:"how many of the job's last log events to return; default 50, at most 200"`
}

//nolint:lll // struct tags can't wrap
type jobStatsArgs struct {
	Days int `json:"days,omitempty" jsonschema:"window in days, by job creation; default 7, at most 90"`
}

type taskArgs struct {
	ID string `json:"id" jsonschema:"task id, such as T-142"`
}

//nolint:lll // struct tags can't wrap
type createTaskArgs struct {
	RepoID   string   `json:"repo_id"            jsonschema:"repo id, or owner/name"`
	Title    string   `json:"title"              jsonschema:"short task title"`
	Body     string   `json:"body,omitempty"     jsonschema:"what to do, in markdown"`
	Priority string   `json:"priority,omitempty" jsonschema:"p0, p1 or p2; default p2"`
	Labels   []string `json:"labels,omitempty"   jsonschema:"labels, at most 10"`
	Status   string   `json:"status,omitempty"   jsonschema:"start column: backlog or ready; default: an agent's bug, factory-retro or routine-found task starts in ready, anyone else's in backlog"`
	// Slice and DependsOn are for a job splitting its own task.
	Slice     bool     `json:"slice,omitempty"      jsonschema:"a job only: file this as a slice of the job's own task; it inherits the task's labels (epic, product, feature) and bug or factory-sandbox are never added"`
	DependsOn []string `json:"depends_on,omitempty" jsonschema:"slice only: task ids it waits on; written as a Depends on line, and a Ready slice needs them unless it is the first"`
}

type commentArgs struct {
	TaskID string `json:"task_id" jsonschema:"task id, such as T-142"`
	Body   string `json:"body"    jsonschema:"comment text"`
}

//nolint:lll // struct tags can't wrap
type moveArgs struct {
	ID     string `json:"id"     jsonschema:"task id, such as T-142"`
	Status string `json:"status" jsonschema:"target column: backlog, ready, in_progress, in_review, needs_you, testing or done; waiting puts a wait on the task in its column"`
	// The wait of a move to waiting.
	WaitKind     string   `json:"wait_kind,omitempty"      jsonschema:"required for status waiting: tasks, deploy or owner (owner is for a person only)"`
	WaitText     string   `json:"wait_text,omitempty"      jsonschema:"required for status waiting: the reason"`
	WaitTasks    []string `json:"wait_task_ids,omitempty"  jsonschema:"for wait_kind tasks: the task ids waited on; for deploy: the tasks whose deploy is waited on"`
	WaitReviewAt string   `json:"wait_review_at,omitempty" jsonschema:"RFC3339 time to look at the wait again"`
}

//nolint:lll // struct tags can't wrap
type updateArgs struct {
	ID           string   `json:"id"                      jsonschema:"task id, such as T-142"`
	Title        string   `json:"title,omitempty"         jsonschema:"new title; omit to keep it"`
	Body         string   `json:"body,omitempty"          jsonschema:"new body in markdown, replacing the old one; omit to keep it"`
	Priority     string   `json:"priority,omitempty"      jsonschema:"p0, p1 or p2; omit to keep it"`
	AddLabels    []string `json:"add_labels,omitempty"    jsonschema:"labels to add"`
	RemoveLabels []string `json:"remove_labels,omitempty" jsonschema:"labels to remove, ignoring case"`
}

//nolint:lll // struct tags can't wrap
type moveManyArgs struct {
	IDs    []string `json:"ids"    jsonschema:"task ids such as T-142, at most 200"`
	Status string   `json:"status" jsonschema:"target column: backlog, ready, in_progress, in_review, needs_you, testing or done; waiting puts a wait on the task in its column"`
}

//nolint:lll // struct tags can't wrap
type setRoutineArgs struct {
	Name            string `json:"name"             jsonschema:"routine name: lower-case letters, digits and dashes; the runner only runs names it knows"`
	RepoID          string `json:"repo_id"          jsonschema:"repo id, or owner/name; a routine exists once per repo"`
	Enabled         bool   `json:"enabled"          jsonschema:"whether the schedule queues it; enabling is the approval to run unattended"`
	IntervalMinutes int    `json:"interval_minutes" jsonschema:"minutes between runs, 0 for manual only, at most a month"`
}

type deleteRoutineArgs struct {
	Name   string `json:"name"    jsonschema:"routine name, from factory_list_routines"`
	RepoID string `json:"repo_id" jsonschema:"the routine's repo id, or owner/name"`
}

type runRoutineArgs struct {
	Name   string `json:"name"    jsonschema:"routine name, from factory_list_routines"`
	RepoID string `json:"repo_id" jsonschema:"the routine's repo id, or owner/name"`
}

//nolint:lll // struct tags can't wrap
type chatAskArgs struct {
	Question string   `json:"question,omitempty"     jsonschema:"the question to put to the person; required unless ask_id is set"`
	Options  []string `json:"options,omitempty"      jsonschema:"2 to 4 short options to choose from; two options make a confirmation. The person can also type another answer."`
	Multi    bool     `json:"multi_select,omitempty" jsonschema:"whether the person may choose several options"`
	AskID    int      `json:"ask_id,omitempty"       jsonschema:"the ask_id of a question still waiting, to keep waiting for its answer; leave out for a new question"`
}

type progressArgs struct {
	Text string `json:"text" jsonschema:"the progress line to post"`
}
