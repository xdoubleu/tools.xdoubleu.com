package services

// Services are the app's use cases, shared by its adapters.
type Services struct {
	Scope   *ScopeService
	Reads   *ReadService
	Backlog *BacklogService
	Triage  *TriageService
	// BacklogRefresh feeds the background refresh job.
	BacklogRefresh *BacklogRefreshService
	Shows          *ShowService
	Profiles       *ProfileService
	Picks          *RecommendService
	Notify         *NotifyService
}
