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
	jobStore := newJobRoles(stores.Jobs)
	jobStore.queue = wakingJobs{JobQueue: stores.Jobs, w: wake}
	chats := newChatRoles(stores.Chats)
	if stores.Chats != nil {
		chats.life = wakingChats{ChatLifecycle: stores.Chats, w: wake}
	}
	ref := NewGitHubRef(github)
	tasks := &TaskService{
		read: stores.Tasks, edit: stores.Tasks, stages: stores.Tasks,
		repos: stores.Repos,
	}
	jobs := &JobService{
		jobs: jobStore, tasks: newTaskRoles(stores.Tasks), repos: stores.Repos,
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
		Reports: newReportService(tasks, stores.Tasks, stores.Repos),
		Chats: &ChatService{
			chats: chats, repos: stores.Repos, tasks: stores.Tasks,
			runners: stores.Runners, accounts: accounts, now: time.Now,
			askPoll: askPollEvery,
		},
	}
}
