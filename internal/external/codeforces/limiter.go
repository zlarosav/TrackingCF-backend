package codeforces

import (
	"context"
	"time"
)

type priorityKey struct{}

// WithInteractivePriority marks a context as high-priority (user verification or manual admin action),
// allowing it to jump ahead of background cron jobs in the Codeforces API pacer.
func WithInteractivePriority(ctx context.Context) context.Context {
	return context.WithValue(ctx, priorityKey{}, true)
}

func IsInteractivePriority(ctx context.Context) bool {
	v, _ := ctx.Value(priorityKey{}).(bool)
	return v
}

type waiter struct {
	ctx   context.Context
	ready chan struct{}
}

// PriorityLimiter enforces a strict minimum interval between outgoing Codeforces API requests
// while prioritizing interactive requests ahead of background cron requests.
type PriorityLimiter struct {
	minInterval time.Duration
	highCh      chan waiter
	lowCh       chan waiter
	stopCh      chan struct{}
}

func NewPriorityLimiter(minInterval time.Duration) *PriorityLimiter {
	if minInterval < 0 {
		minInterval = 0
	}
	l := &PriorityLimiter{
		minInterval: minInterval,
		highCh:      make(chan waiter, 256),
		lowCh:       make(chan waiter, 1024),
		stopCh:      make(chan struct{}),
	}
	go l.loop()
	return l
}

func (l *PriorityLimiter) Close() {
	select {
	case <-l.stopCh:
	default:
		close(l.stopCh)
	}
}

func (l *PriorityLimiter) Acquire(ctx context.Context) error {
	if l == nil || l.minInterval == 0 {
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	w := waiter{
		ctx:   ctx,
		ready: make(chan struct{}),
	}

	target := l.lowCh
	if IsInteractivePriority(ctx) {
		target = l.highCh
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.stopCh:
		return nil
	case target <- w:
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.stopCh:
		return nil
	case <-w.ready:
		return nil
	}
}

func (l *PriorityLimiter) loop() {
	var lastAllowed time.Time

	grant := func(w waiter) {
		// Skip waiters whose caller context was already cancelled while queued.
		if w.ctx.Err() != nil {
			return
		}
		if !lastAllowed.IsZero() {
			waitDur := l.minInterval - time.Since(lastAllowed)
			if waitDur > 0 {
				timer := time.NewTimer(waitDur)
				select {
				case <-l.stopCh:
					timer.Stop()
					return
				case <-w.ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}
		if w.ctx.Err() != nil {
			return
		}
		lastAllowed = time.Now()
		close(w.ready)
	}

	for {
		// Always drain high-priority requests before picking any low-priority request.
		select {
		case <-l.stopCh:
			return
		case w := <-l.highCh:
			grant(w)
			continue
		default:
		}

		select {
		case <-l.stopCh:
			return
		case w := <-l.highCh:
			grant(w)
		case w := <-l.lowCh:
			grant(w)
		}
	}
}
