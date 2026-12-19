package pipeline

import (
	"context"
	"sync"
)

// Share Priority across flows so a final interrupts drafts but not other finals.
type Priority struct {
	mu     sync.Mutex
	finals map[*Partials]int
	idle   chan struct{}
	drafts map[context.Context]context.CancelFunc
}

func (p *Priority) reserve(flow *Partials) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.finals == nil {
		p.finals = make(map[*Partials]int)
	}
	if len(p.finals) == 0 {
		p.idle = make(chan struct{})
		for _, cancel := range p.drafts {
			cancel()
		}
	}
	p.finals[flow]++
}

func (p *Priority) release(flow *Partials, all bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !all && p.finals[flow] > 1 {
		p.finals[flow]--
		return
	}
	delete(p.finals, flow)
	if len(p.finals) == 0 && p.idle != nil {
		close(p.idle)
		p.idle = nil
	}
}

func (p *Priority) try(parent context.Context) (context.Context, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.idle != nil {
		return nil, p.idle
	}
	ctx, cancel := context.WithCancel(parent)
	if p.drafts == nil {
		p.drafts = make(map[context.Context]context.CancelFunc)
	}
	p.drafts[ctx] = cancel
	return ctx, nil
}

func (p *Priority) finish(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drafts[ctx]()
	delete(p.drafts, ctx)
}
