package ai

import (
	"fmt"
	"sync"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/service/serr"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/pkg/eventbus"
)

// Service is the vision auto-tagging service, recognising through whichever
// provider the settings select (Ollama, OpenAI, Anthropic).
//
// Extractor, Client and RefineClient are the exported seams to the outside
// world (frame extraction, the vision model, the stage-two refine model) so
// tests can substitute fakes and `make test` runs without ffmpeg or a model
// present. NewService leaves the clients nil: each path builds one per task
// out of Settings(). See refine.go.
type Service struct {
	aiRepo      *repoAI.Repository
	fileSvc     *fileSvc.Service
	tagSvc      *tagSvc.Service
	categorySvc *categorySvc.Service
	configSvc   *configSvc.Service

	Extractor FrameExtractor
	Client    VisionClient

	RefineClient VisionClient

	// w groups the worker lifecycle state (wake signal, live run, in-flight
	// task marker); see worker.go's workerCore.
	w *workerCore

	// enqueueMu serialises the snapshot-then-insert gate of the Enqueue*
	// entry points and RetryTask. There is no database-level guard behind
	// that gate: two concurrent callers that both snapshot before either
	// inserts conclude "this file has no previous task" and queue it twice,
	// costing two model runs and two sets of duplicate proposals. Held across
	// a whole batch on purpose — a per-file lock would let a second caller's
	// snapshot land between two rows of the first one's batch. The worker
	// needs no part of this lock: its claim is guarded by a conditional DB update.
	//
	// A pointer because WithTx hands out a shallow copy of the service for one
	// transaction, and the gate must stay shared across those copies.
	enqueueMu *sync.Mutex

	// changeBus is the broadcast behind SubscribeChange; every mutation of
	// task or suggestion state calls notifyChange, which the WebUI's SSE
	// endpoint turns into pushed refreshes. A pointer so WithTx's shallow copy
	// of the service still publishes to the same subscribers.
	changeBus *eventbus.Bus
}

// SubscribeChange registers one listener for "task or suggestion state changed".
// The channel is buffered with room for exactly one signal and receives a
// non-blocking send per mutation, so a burst of changes coalesces into one
// wake-up: the subscriber's job is to re-read the current state, not to count
// events. The returned cancel removes the subscription and must be called when
// the listener goes away (an SSE connection closing); calling it twice is safe.
func (s *Service) SubscribeChange() (<-chan struct{}, func()) {
	return s.changeBus.Subscribe()
}

// notifyChange pokes every subscriber. Like notifyWake, the send never blocks:
// a full buffer already means "there is a change you have not looked at", so no
// mutation is ever delayed by a slow or stalled listener.
func (s *Service) notifyChange() {
	s.changeBus.Publish()
}

func NewService(
	aiRepo *repoAI.Repository,
	fileS *fileSvc.Service,
	tagS *tagSvc.Service,
	categoryS *categorySvc.Service,
	configS *configSvc.Service,
) *Service {
	return &Service{
		aiRepo:      aiRepo,
		fileSvc:     fileS,
		tagSvc:      tagS,
		categorySvc: categoryS,
		configSvc:   configS,

		Extractor: NewFFmpegExtractor(),

		w:         newWorkerCore(),
		enqueueMu: &sync.Mutex{},
		changeBus: &eventbus.Bus{},
	}
}

// withTask loads one task and runs fn under the enqueue lock. Every task
// mutation is a read-then-write on ai_tasks, so sharing the load and the lock
// keeps a concurrent enqueue from seeing a half-updated latest row.
func (s *Service) withTask(taskID uint, fn func(*model.AITask) error) error {
	s.enqueueMu.Lock()
	defer s.enqueueMu.Unlock()

	task, err := s.aiRepo.FindTask(taskID)
	if err != nil {
		return fmt.Errorf("查询识别任务失败: %w", err)
	}
	if task == nil {
		return serr.NotFoundf("识别任务 %d 不存在", taskID)
	}
	return fn(task)
}
