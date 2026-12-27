// Package services holds the factory's task board rules.
package services

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/alerting"
	"tools.xdoubleu.com/apps/factory/api/internal/ciagreement"
	"tools.xdoubleu.com/apps/factory/api/internal/jobaccounts"
	"tools.xdoubleu.com/apps/factory/api/internal/joblog"
	"tools.xdoubleu.com/apps/factory/api/internal/routines"
)

type Services struct {
	Tasks    *TaskService
	Repos    *RepoService
	Runners  *RunnerService
	Jobs     *JobService
	Routines *routines.Routines
	Alerting *alerting.Alerting
	Log      *joblog.Log
	Accounts *jobaccounts.Accounts
	CI       *ciagreement.Tally
	Board    *BoardService
	Reports  *ReportService
	// GitHub is the App client the services use; the local app sets it when the
	// App is entered in Settings.
	GitHub *GitHubRef
}

func New(
	stores Stores,
	tokens jobaccounts.Tokens,
	accounts jobaccounts.Store,
	github GitHub,
	notifier Notifier,
	webURL, release string,
) *Services {
	say := notices{out: notifier, webURL: webURL}
	wake := &wakeup{mu: sync.Mutex{}, ch: nil}
	stores.Jobs = wakingJobs{JobStore: stores.Jobs, w: wake}
	ref := NewGitHubRef(github)
	tasks := &TaskService{repo: stores.Tasks, repos: stores.Repos}
	accountsOf := jobaccounts.New(tokens, accounts, stores.Jobs)
	routineSet := routines.New(
		stores.Routines, stores.Jobs, stores.Repos, stores.Settings, accountsOf,
	)
	alerts := alerting.New(routineSet, stores.Repos, stores.Jobs, accountsOf)
	jobs := &JobService{
		jobs: stores.Jobs, tasks: stores.Tasks, repos: stores.Repos,
		accounts: accountsOf, github: ref, release: release,
		deploys: newDeployCache(), now: time.Now,
		say: say, runners: stores.Runners, settings: stores.Settings,
		linked:      stores.Linked,
		lingering:   stores.Lingering,
		routines:    routineSet,
		imageDigest: nil,
		alerting:    alerts,
		setup:       nil,
		wake:        wake,
		offlineMu:   sync.Mutex{}, alertedOffline: uuid.Nil, alertedStalled: uuid.Nil,
	}
	log := joblog.New(stores.Jobs, stores.Events)
	return &Services{
		GitHub:   ref,
		Tasks:    tasks,
		Repos:    &RepoService{repo: stores.Repos, github: ref},
		Runners:  &RunnerService{repo: stores.Runners, now: time.Now, say: say},
		Jobs:     jobs,
		Routines: routineSet,
		Alerting: alerts,
		Log:      log,
		Accounts: accountsOf,
		CI:       ciagreement.New(stores.CI),
		Board: &BoardService{
			tasks: tasks, jobs: jobs, log: log, accounts: accountsOf,
			routines: routineSet,
		},
		Reports: newReportService(tasks, stores.Repos),
	}
}
