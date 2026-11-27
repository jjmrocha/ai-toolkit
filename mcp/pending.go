package mcp

import (
	"context"
	"sync"
	"time"
)

type resettableTimeout struct {
	cancel context.CancelCauseFunc
	timer  *time.Timer
}

type pendingRequest struct {
	mu       sync.Mutex
	timeout  time.Duration
	requests map[string]resettableTimeout
}

func newPendingRequest(timeout time.Duration) *pendingRequest {
	return &pendingRequest{
		timeout:  timeout,
		requests: make(map[string]resettableTimeout),
	}
}

func (p *pendingRequest) newResettableTimeout(parent context.Context, token string) context.Context {
	p.mu.Lock()
	defer p.mu.Unlock()

	ctx, cancel := context.WithCancelCause(parent)

	timer := time.AfterFunc(p.timeout, func() {
		cancel(ErrRequestTimeout)
	})

	p.requests[token] = resettableTimeout{
		cancel: cancel,
		timer:  timer,
	}

	return ctx
}

func (p *pendingRequest) reset(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	r, ok := p.requests[token]
	if !ok || !r.timer.Stop() {
		return
	}

	r.timer.Reset(p.timeout)
}

func (p *pendingRequest) stop(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	r, ok := p.requests[token]
	if !ok {
		return
	}

	delete(p.requests, token)
	r.timer.Stop()
	r.cancel(context.Canceled)
}
