// Package services holds the factory's task board rules.
package services

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

type Services struct {
	Tasks   *TaskService
	Repos   *RepoService
	Runners *RunnerService
	Jobs    *JobService
	Board   *BoardService
	Chats   *ChatService
	Reports *ReportService
	// GitHub is the App client the services use; the local app sets it when the
	// App is entered in Settings.
	GitHub *GitHubRef
}

func New(
	stores Stores,
	accounts JobAccounts,
	github GitHub,
	notifier Notifier,
	webURL, release string,
) *Services {
	say := notices{out: notifier, webURL: webURL}
	wake := &wakeup{mu: sync.Mutex{}, ch: nil}
	stores.Jobs = wakingJobs{JobStore: stores.Jobs, w: wake}
	if stores.Chats != nil {
		stores.Chats = wakingChats{ChatStore: stores.Chats, w: wake}
	}
	ref := NewGitHubRef(github)
	tasks := &TaskService{repo: stores.Tasks, repos: stores.Repos}
	jobs := &JobService{
		jobs: stores.Jobs, tasks: stores.Tasks, repos: stores.Repos,
		events: stores.Events, accounts: accounts, github: ref, release: release,
		deploys: newDeployCache(), now: time.Now,
		say: say, runners: stores.Runners, settings: stores.Settings,
		linked:       stores.Linked,
		lingering:    stores.Lingering,
		routines:     stores.Routines,
		chats:        stores.Chats,
		ciAgreements: stores.CI,
		imageDigest:  nil,
		threads:      nil,
		setup:        nil,
		wake:         wake,
		offlineMu:    sync.Mutex{}, alertedOffline: uuid.Nil, alertedStalled: uuid.Nil,
	}
	return &Services{
		GitHub:  ref,
		Tasks:   tasks,
		Repos:   &RepoService{repo: stores.Repos, github: ref},
		Runners: &RunnerService{repo: stores.Runners, now: time.Now, say: say},
		Jobs:    jobs,
		Board:   &BoardService{tasks: tasks, jobs: jobs},
		Reports: newReportService(tasks, stores.Repos),
		Chats: &ChatService{
			chats: stores.Chats, repos: stores.Repos, tasks: stores.Tasks,
			runners: stores.Runners, accounts: accounts, now: time.Now,
			askPoll: askPollEvery,
		},
	}
}
