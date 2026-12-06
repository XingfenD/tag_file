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

// Service 是视觉自动打标服务，按设置选择识图/整理端点。
// Extractor/Client/RefineClient 是可替换的外部依赖 seam（测试注入 fake，
// 无需 ffmpeg 或模型）；NewService 留空，各路径按任务从 Settings() 现建。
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

	// enqueueMu 串行化 Enqueue*/RetryTask 的“先快照后插入”门（库内无等价约束，
	// 并发双方都会判定“无既往任务”而重复入队）；整批持锁，按文件加锁挡不住
	// 快照插进别人批次空隙。worker 的认领有条件更新兜底，不走此锁。
	// 用指针是为了 WithTx 的浅拷贝仍共享同一道门。
	enqueueMu *sync.Mutex

	// changeBus is the broadcast behind SubscribeChange; every mutation of
	// task or suggestion state calls notifyChange, which subscribers turn into
	// pushed refreshes. A pointer so WithTx's shallow copy
	// of the service still publishes to the same subscribers.
	changeBus *eventbus.Bus
}

// SubscribeChange 注册“任务/建议状态变化”监听：通道容量 1 + 非阻塞发送，
// 突发合并为一次唤醒（订阅方只需重读现状，不计数）；cancel 可重复调用。
func (s *Service) SubscribeChange() (<-chan struct{}, func()) {
	return s.changeBus.Subscribe()
}

// notifyChange pokes every subscriber. The send never blocks:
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
