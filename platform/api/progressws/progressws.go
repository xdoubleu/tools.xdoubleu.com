// Package progressws broadcasts background-job progress over WebSockets,
// keyed by job-ID topics.
package progressws

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	wstools "tools.xdoubleu.com/platform/api/communication/wstools"
	"tools.xdoubleu.com/platform/api/jobqueue"
)

// SubscribeMessageDto names the job-ID topic to subscribe to.
type SubscribeMessageDto struct {
	Subject string `json:"subject"`
}

// StateMessageDto is the server → client state broadcast.
type StateMessageDto struct {
	LastRefresh  *time.Time `json:"lastRefresh"`
	IsRefreshing bool       `json:"isRefreshing"`
	// Processed and Total give long jobs an "X of N" count; omitted otherwise.
	Processed *int `json:"processed,omitempty"`
	Total     *int `json:"total,omitempty"`
}

func (dto SubscribeMessageDto) Topic() string {
	return dto.Subject
}

func (dto SubscribeMessageDto) Validate() (bool, map[string]string) {
	return true, make(map[string]string)
}

type progressCount struct {
	processed int
	total     int
}

type Service struct {
	allowedOrigins []string
	handler        *wstools.WebSocketHandler[SubscribeMessageDto]
	jobQueue       *jobqueue.JobQueue
	mu             sync.RWMutex
	topics         map[string]*wstools.Topic
	progress       map[string]progressCount
}

func NewService(
	ctx context.Context,
	logger *slog.Logger,
	allowedOrigins []string,
	jobQueue *jobqueue.JobQueue,
) *Service {
	service := Service{
		allowedOrigins: allowedOrigins,
		handler:        nil,
		jobQueue:       jobQueue,
		mu:             sync.RWMutex{},
		topics:         make(map[string]*wstools.Topic),
		progress:       make(map[string]progressCount),
	}

	const topicWorkers = 1
	const topicQueueSize = 100
	handler := wstools.CreateWebSocketHandler[SubscribeMessageDto](
		ctx,
		logger,
		topicWorkers,
		topicQueueSize,
	)

	service.handler = &handler

	return &service
}

func (service *Service) Handler() http.HandlerFunc {
	return service.handler.Handler()
}

func (service *Service) UpdateState(
	id string,
	isRunning bool,
	lastRunTime *time.Time,
) {
	service.mu.Lock()
	if !isRunning {
		delete(service.progress, id)
	}
	topic, ok := service.topics[id]
	service.mu.Unlock()
	if !ok {
		return
	}

	topic.EnqueueEvent(StateMessageDto{
		IsRefreshing: isRunning,
		LastRefresh:  lastRunTime,
		Processed:    nil,
		Total:        nil,
	})
}

// UpdateProgress broadcasts a mid-run "X of N" event with IsRefreshing true.
func (service *Service) UpdateProgress(
	id string,
	processed, total int,
) {
	service.mu.Lock()
	service.progress[id] = progressCount{processed: processed, total: total}
	topic, ok := service.topics[id]
	service.mu.Unlock()
	if !ok {
		return
	}

	topic.EnqueueEvent(StateMessageDto{
		IsRefreshing: true,
		LastRefresh:  nil,
		Processed:    &processed,
		Total:        &total,
	})
}

// Progress returns the latest "X of N" count reported for a job.
func (service *Service) Progress(id string) (int, int, bool) {
	service.mu.RLock()
	defer service.mu.RUnlock()
	got, ok := service.progress[id]
	return got.processed, got.total, ok
}

func (service *Service) ForceRun(id string) {
	service.jobQueue.ForceRun(id)
}

func (service *Service) RegisterTopics(topics []string) {
	service.mu.Lock()
	defer service.mu.Unlock()
	for _, topic := range topics {
		registeredTopic, err := service.handler.AddTopic(
			topic,
			service.allowedOrigins,
			func(_ context.Context, tp *wstools.Topic) (any, error) {
				return service.fetchState(tp), nil
			},
		)
		if err != nil {
			panic(err)
		}
		service.topics[topic] = registeredTopic
	}
}

func (service *Service) fetchState(topic *wstools.Topic) StateMessageDto {
	isRefreshing, lastRefresh := service.jobQueue.FetchState(topic.Name)

	return StateMessageDto{
		IsRefreshing: isRefreshing,
		LastRefresh:  lastRefresh,
		Processed:    nil,
		Total:        nil,
	}
}
