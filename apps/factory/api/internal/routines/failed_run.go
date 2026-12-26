package routines

// FailedRun is a CI run that finished red, from a workflow_run event.
type FailedRun struct {
	Owner, Name string
	Branch      string
	ByBot       bool
}
