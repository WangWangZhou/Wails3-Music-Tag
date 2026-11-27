// Package task 提供可取消、带节流进度的长任务管理。
//
// core 层不能 import Wails，因此事件出口通过 Emitter 注入：
// 绑定层把 app.Event.Emit 传进来，core 只负责产生事件。
package task

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// 任务种类。同一时刻同一种类只允许一个实例，避免扫描与保存在同一批文件上打架。
const (
	KindScan   = "scan"
	KindProbe  = "probe"
	KindTags   = "tags"
	KindSave   = "save"
	KindRename = "rename"
	// KindMatch 是在线匹配。它只读网络、只写内存缓存，与写盘任务不冲突，
	// 因此不并入 write 组：用户在匹配过程中应该还能保存别的曲目。
	KindMatch = "match"
)

// groupOf 把会互相破坏的任务归为一组。
//
// 保存与重命名都会动同一批文件的路径或内容：一边写临时文件、
// 一边把源文件改名，结果可能是临时文件写到了旧路径、rename 却找不到源。
// 二者必须互斥，而扫描与它们可以并行（只读）。
func groupOf(kind string) string {
	switch kind {
	case KindSave, KindRename:
		return "write"
	}
	return kind
}

// Emitter 是事件出口，签名与 Wails 的 Emit 保持一致以便直接注入。
type Emitter func(name string, payload any)

// 事件名。前端只监听这两个，不轮询。
const (
	EventProgress = "task:progress"
	EventDone     = "task:done"
)

// throttle 是进度事件的最小间隔。
// 一万首曲库若逐项推送，WebView 的消息队列会被打爆，界面直接卡死。
const throttle = 200 * time.Millisecond

type entry struct {
	mu       sync.Mutex
	state    model.TaskState
	cancel   context.CancelFunc
	lastEmit time.Time
	emitted  bool
}

// Manager 管理所有任务的生命周期。
type Manager struct {
	mu     sync.Mutex
	entries map[string]*entry
	active map[string]string // kind -> taskID，用于互斥
	emit   Emitter
	seq    atomic.Uint64
	now    func() time.Time
}

func NewManager(emit Emitter) *Manager {
	return &Manager{
		entries: make(map[string]*entry),
		active:  make(map[string]string),
		emit:    emit,
		now:     time.Now,
	}
}

// ErrBusy 表示同种类的任务正在运行。
type ErrBusy struct {
	Kind   string
	TaskID string
}

func (e *ErrBusy) Error() string {
	return fmt.Sprintf("任务 %s 正在运行（%s）", e.Kind, e.TaskID)
}

// Begin 启动任务。同种类任务已在运行时返回 ErrBusy，并带上已有任务 ID，
// 前端可以据此直接接管已有的进度条，而不是再发一次请求。
func (m *Manager) Begin(kind string, total int) (*Handle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	group := groupOf(kind)
	for activeKind, id := range m.active {
		if groupOf(activeKind) == group {
			return nil, &ErrBusy{Kind: activeKind, TaskID: id}
		}
	}

	id := fmt.Sprintf("%s-%d", kind, m.seq.Add(1))
	ctx, cancel := context.WithCancel(context.Background())
	e := &entry{
		state: model.TaskState{
			ID:        id,
			Kind:      kind,
			Status:    model.TaskStatusRunning,
			Total:     total,
			StartedAt: m.now().UnixMilli(),
		},
		cancel: cancel,
	}
	m.entries[id] = e
	m.active[kind] = id

	return &Handle{m: m, e: e, id: id, kind: kind, ctx: ctx, cancel: cancel}, nil
}

// Handle 是单个任务的句柄，方法对 nil 安全，方便调用方省去判空。
type Handle struct {
	m      *Manager
	e      *entry
	id     string
	kind   string
	ctx    context.Context
	cancel context.CancelFunc
}

func (h *Handle) ID() string {
	if h == nil {
		return ""
	}
	return h.id
}

func (h *Handle) Context() context.Context {
	if h == nil {
		return context.Background()
	}
	return h.ctx
}

// SetTotal 在总量确定后回填。扫描任务启动时还不知道要遍历多少文件，
// 先收集路径再设置总数，避免进度条从"0/0"直接跳到"完成"。
func (h *Handle) SetTotal(total int) {
	if h == nil {
		return
	}
	h.e.mu.Lock()
	h.e.state.Total = total
	h.e.mu.Unlock()
}

// Progress 更新进度。current 是当前处理的文件名，仅用于展示。
// 事件按 200ms 节流，但最后一项一定会推送。
func (h *Handle) Progress(done, failed int, current string) {
	if h == nil {
		return
	}
	h.e.mu.Lock()
	h.e.state.Done = done
	h.e.state.Failed = failed
	h.e.state.Current = current

	now := h.m.now()
	due := !h.e.emitted || now.Sub(h.e.lastEmit) >= throttle || (h.e.state.Total > 0 && done >= h.e.state.Total)
	if !due {
		h.e.mu.Unlock()
		return
	}
	h.e.emitted = true
	h.e.lastEmit = now
	payload := model.TaskProgress{
		TaskID:  h.id,
		Kind:    h.kind,
		Status:  h.e.state.Status,
		Total:   h.e.state.Total,
		Done:    h.e.state.Done,
		Failed:  h.e.state.Failed,
		Current: h.e.state.Current,
	}
	h.e.mu.Unlock()

	h.emit(EventProgress, payload)
}

// Finish 结束任务并广播终态。重复调用只生效一次。
func (h *Handle) Finish(status, errMsg string) {
	if h == nil {
		return
	}
	h.e.mu.Lock()
	if h.e.state.Status != model.TaskStatusRunning {
		h.e.mu.Unlock()
		return
	}
	h.e.state.Status = status
	h.e.state.EndedAt = h.m.now().UnixMilli()
	h.e.state.Error = errMsg
	payload := model.TaskDone{
		TaskID: h.id,
		Kind:   h.kind,
		Status: status,
		Total:  h.e.state.Total,
		Done:   h.e.state.Done,
		Failed: h.e.state.Failed,
		Error:  errMsg,
	}
	h.e.mu.Unlock()

	h.cancel()
	h.m.release(h.kind, h.id)
	h.emit(EventDone, payload)
}

func (h *Handle) emit(name string, payload any) {
	if h.m.emit != nil {
		h.m.emit(name, payload)
	}
}

// Cancel 取消任务。只发出取消信号，真正的收尾由任务自身调用 Finish 完成，
// 这样进度条的终态一定来自执行方，不会出现状态错乱。
func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	e, ok := m.entries[id]
	m.mu.Unlock()
	if !ok {
		return model.NewError(model.CodeNotFound, id, "任务不存在")
	}
	e.mu.Lock()
	running := e.state.Status == model.TaskStatusRunning
	e.mu.Unlock()
	if !running {
		return nil
	}
	e.cancel()
	return nil
}

// CancelAll 用于窗口关闭时兜底，避免后台 goroutine 拖住进程退出。
func (m *Manager) CancelAll() {
	m.mu.Lock()
	entries := make([]*entry, 0, len(m.entries))
	for _, e := range m.entries {
		entries = append(entries, e)
	}
	m.mu.Unlock()
	for _, e := range entries {
		e.cancel()
	}
}

// Get 返回任务快照。
func (m *Manager) Get(id string) (model.TaskState, bool) {
	m.mu.Lock()
	e, ok := m.entries[id]
	m.mu.Unlock()
	if !ok {
		return model.TaskState{}, false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state, true
}

// Active 返回指定种类正在运行的任务 ID，没有则返回空串。
func (m *Manager) Active(kind string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active[kind]
}

func (m *Manager) release(kind, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// 只清理自己的登记，避免误删后启动的同种类任务。
	if m.active[kind] == id {
		delete(m.active, kind)
	}
}
