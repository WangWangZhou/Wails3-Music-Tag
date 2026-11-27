package provider

import (
	"context"
	"sync"
	"time"
)

// Limiter 是"两次请求之间至少间隔 interval"的节流器。
//
// 为什么不用令牌桶：在线源的限制通常是"每秒 N 次"这种硬上限，
// 而我们的请求量本来就很低（一次搜索一条），用最简单的间隔控制
// 就能满足要求，也不会因为突发桶容量而触发封禁。
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

func NewLimiter(interval time.Duration) *Limiter {
	return &Limiter{interval: interval}
}

// Wait 阻塞到允许发起下一次请求为止。
func (l *Limiter) Wait(ctx context.Context) error {
	if l == nil || l.interval <= 0 {
		return nil
	}

	l.mu.Lock()
	now := time.Now()
	wait := time.Duration(0)
	if l.next.After(now) {
		wait = l.next.Sub(now)
	}
	// 先把下一次的可用时间往后推，再释放锁：
	// 否则并发调用会同时读到同一个 next，一起放行。
	l.next = now.Add(wait + l.interval)
	l.mu.Unlock()

	if wait <= 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Semaphore 限制同一源的并发请求数。
//
// 批量匹配时 500 首会同时开跑，若不加限制，对单个源的瞬时压力
// 等于曲目数，必然被限流甚至封禁。
type Semaphore struct {
	ch chan struct{}
}

func NewSemaphore(n int) *Semaphore {
	if n <= 0 {
		n = 1
	}
	return &Semaphore{ch: make(chan struct{}, n)}
}

func (s *Semaphore) Acquire(ctx context.Context) error {
	select {
	case s.ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Semaphore) Release() {
	select {
	case <-s.ch:
	default:
	}
}
