package ai

import (
	"log"
	"runtime/debug"
	"sync"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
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

// workerCore groups the worker lifecycle state: wake is the buffered "queue
// grew" signal (exists from construction, so an enqueue can always poke it),
// run is the current workerRun guarded by workerMu, and liveTaskID marks the
// task this process's goroutine is executing right now (0 when idle). The
// marker exists because a "running" row left by a dead process is
// byte-identical to a live one, and RetryTask must not re-queue the file the
// worker is busy with. Only the worker writes a non-zero liveTaskID.
type workerCore struct {
	wake     chan struct{}
	workerMu sync.Mutex
	run      *workerRun

	liveTaskMu sync.Mutex
	liveTaskID uint
}

func newWorkerCore() *workerCore {
	return &workerCore{wake: make(chan struct{}, 1)}
}

// StartWorker runs the restart sweep and launches the single recognition
// goroutine. One Service runs one worker at a time: start→stop→start is
// supported, and a second StartWorker while one is live is a no-op rather than
// a leaked goroutine. The sweep and the slot installation happen under
// workerMu, so a concurrent StartWorker cannot sweep a task the winner has
// already installed and claimed.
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

// StopWorker signals the worker and waits for its goroutine to return, so
// nothing touches the database afterwards. Idempotent per cycle, harmless
// before any worker started, correct again after a start→stop→start pair.
//
// Shutdown stops at the task boundary: no new task is claimed once stop is
// closed, queued rows stay queued for the next StartWorker, and an in-flight
// task runs to its end with its suggestions kept — this pipeline never leaves
// a half-written state behind.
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

// runWorker is the concurrency story: one goroutine, one task at a time, in
// claim (task_id) order. The vision model on the user's GPU is the scarcest
// resource, so there is no pool and no per-task goroutine. The stop check
// precedes each claim so shutdown lands at the task boundary; after a claim
// error the retry timer keeps the queue moving without a wake signal, and a
// processed task loops straight back to the claim instead of waiting on
// wake-ups.
func (s *Service) runWorker(run *workerRun) {
	defer close(run.done)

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
		case <-s.w.wake:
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

// notifyWake tells the worker that the queue grew. The send never blocks: a
// full buffer already means "there is unclaimed work", so no enqueue is ever
// delayed by the worker being busy.
func (s *Service) notifyWake() {
	select {
	case s.w.wake <- struct{}{}:
	default:
	}
}
