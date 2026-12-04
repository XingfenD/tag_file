package ai

import (
	"log"
	"runtime/debug"
	"sync"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/pkg/eventbus"
)

// restartInterruptReason is the Error text of every task a previous process
// left "running": the sweep at startup turns those rows into retryable
// failures. The string is shown in the review UI, hence fixed.
const restartInterruptReason = "重启中断"

// claimRetryDelay is how long the worker waits before re-claiming after a
// claim errored. A failing claim would otherwise stall already-queued tasks
// until some unrelated enqueue poked the worker; the timer re-arms the claim,
// and it is armed only on an actual error, so an empty queue still waits on
// stop/wake alone.
const claimRetryDelay = 5 * time.Second

// workerRun is the lifecycle state of one start→stop cycle: stop is closed by
// StopWorker, done by the worker goroutine on return. The sync.Once belongs to
// the run, so a repeated StopWorker within one cycle cannot double-close.
type workerRun struct {
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

// workerCore 收拢 worker 生命周期：wakeBus 是“队列变长”广播（构造即存在，无订阅者
// 发布也安全）；run 是 workerMu 守护的当前 workerRun；liveTaskID 标出本进程正在跑的
// 任务（空闲 0）——死进程遗留的 running 行与活行字节无差，RetryTask 靠它不误发在飞任务。
type workerCore struct {
	wakeBus  eventbus.Bus
	workerMu sync.Mutex
	run      *workerRun

	liveTaskMu sync.Mutex
	liveTaskID uint
}

func newWorkerCore() *workerCore {
	return &workerCore{}
}

// StartWorker 先做重启清扫再启动单识别协程：支持 start→stop→start，活跃期间的重复
// 启动是无害 no-op；清扫与槽位安装在同一把 workerMu 内，输家不会扫走赢家已认领的任务。
func (s *Service) StartWorker() {
	s.w.workerMu.Lock()
	defer s.w.workerMu.Unlock()
	if s.w.run != nil {
		return
	}

	if _, err := s.aiRepo.FailRunning(restartInterruptReason); err != nil {
		// A failed sweep must not cost this process its queue: the stale rows
		// stay "running" (visible, retryable by hand) and consumption continues.
		log.Printf("[ai] 启动时清扫中断任务失败: %v", err)
	}

	run := &workerRun{stop: make(chan struct{}), done: make(chan struct{})}
	s.w.run = run
	go s.runWorker(run)
}

// StopWorker 唤醒并等待协程退出（每轮幂等、未启动时 harmless）；关停停在任务边界：
// 关闭 stop 后不再认领，queued 行留给下次启动，在飞任务跑完且建议保留。
func (s *Service) StopWorker() {
	s.w.workerMu.Lock()
	run := s.w.run
	s.w.workerMu.Unlock()
	if run == nil {
		return
	}
	run.stopOnce.Do(func() { close(run.stop) })
	<-run.done

	// Clearing under the lock makes the next StartWorker see a free slot
	// while a concurrent second StartWorker still sees the live run.
	s.w.workerMu.Lock()
	if s.w.run == run {
		s.w.run = nil
	}
	s.w.workerMu.Unlock()
}

// runWorker 单协程、一次一任务、按 claim（task_id）序——用户 GPU 上的模型是最稀缺
// 资源，不建池；stop 检查在每次 claim 之前（关停落在任务边界），claim 失败靠定时器
// 重试，处理完直接回到 claim 不等唤醒。
func (s *Service) runWorker(run *workerRun) {
	defer close(run.done)

	wake, cancelWake := s.w.wakeBus.Subscribe()
	defer cancelWake()

	for {
		select {
		case <-run.stop:
			return
		default:
		}

		var retry <-chan time.Time
		task, err := s.claimNextTask()
		if err != nil {
			log.Printf("[ai] 认领下一个识别任务失败: %v", err)
			retry = time.After(claimRetryDelay)
		}
		if task != nil {
			// The claim and the live marker were recorded together under the
			// marker's mutex, so a concurrent delete/retry can never see the
			// row "running" while the marker still reads 0.
			s.notifyChange()
			s.runTask(task)
			continue
		}

		// Idle: wait for an enqueue, the retry timer, or shutdown. A nil retry
		// never fires, and every wake-up is caused by real work, a shutdown, or
		// the once-per-delay error retry — nothing spins here.
		select {
		case <-run.stop:
			return
		case <-wake:
		case <-retry:
		}
	}
}

// runTask recognizes one claimed task and owns the invariants around it: the
// live-task marker (already set by the claim path, cleared by defer so neither
// an error nor a panic leaves it behind), the operator's log line for a task
// that did not end "done", and a last-resort recover.
func (s *Service) runTask(task *model.AITask) {
	defer s.setLiveTask(0)

	// Reaching here means a panic escaped processTask's own failure write;
	// repeating it would only panic again. Keep the worker alive and leave the
	// row as it is — the marker is gone, so RetryTask accepts it again.
	defer func() {
		if p := recover(); p != nil {
			log.Printf("[ai] 任务 %d 的失败处理自身 panic, 状态未能写入: %v\n%s", task.TaskID, p, debug.Stack())
		}
	}()

	if err := s.processTask(task); err != nil {
		// The reason is already in the task's Error column for the UI; this
		// line is the operator's copy of the same fact.
		log.Printf("[ai] 识别任务 %d 未完成: %v", task.TaskID, err)
	}
	// The task reached its terminal state; processTask's deferred failure
	// write has already landed by this point.
	s.notifyChange()
}

// claimNextTask claims the next queued row and records it as live under one
// lock: DeleteTask/RetryTask read the marker under the same lock, so the window
// between the status write and the marker is not observable to them.
func (s *Service) claimNextTask() (*model.AITask, error) {
	s.w.liveTaskMu.Lock()
	defer s.w.liveTaskMu.Unlock()
	task, err := s.aiRepo.ClaimNextQueued()
	if err != nil || task == nil {
		return task, err
	}
	s.w.liveTaskID = task.TaskID
	return task, nil
}

// setLiveTask records (or clears, with 0) the task this process is recognising.
func (s *Service) setLiveTask(taskID uint) {
	s.w.liveTaskMu.Lock()
	s.w.liveTaskID = taskID
	s.w.liveTaskMu.Unlock()
}

// liveTask is the id setLiveTask last recorded, 0 when the worker is idle.
func (s *Service) liveTask() uint {
	s.w.liveTaskMu.Lock()
	defer s.w.liveTaskMu.Unlock()
	return s.w.liveTaskID
}
