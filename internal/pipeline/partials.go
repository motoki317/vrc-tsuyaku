package pipeline

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/audio"
	"github.com/motoki317/vrc-tsuyaku/internal/vad"
)

const partialInterval = 2 * time.Second

// Partials belongs to one flow. Its zero value disables speculative recognition.
type Partials struct {
	mu      sync.Mutex
	enabled bool
	ctx     context.Context
	cancel  context.CancelFunc
	emit    func(Event)
	prefix  []float32
	next    time.Time
	shown   string
}

// Configure invalidates the current phrase even if the new settings still allow drafts.
func (p *Partials) Configure(enabled bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clear()
	p.enabled = enabled
}

func (p *Partials) clear() {
	if p.cancel != nil {
		p.cancel()
		p.ctx, p.cancel, p.prefix = nil, nil, nil
		if p.shown != "" {
			p.emit(Event{Kind: KindPartial})
			p.shown = ""
		}
		p.emit = nil
	}
}

func (p *Partials) end() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clear()
}

func (p *Partials) begin(ctx context.Context, emit func(Event)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.enabled {
		p.ctx, p.cancel = context.WithCancel(ctx)
		p.emit = emit
	}
}

func (p *Partials) offer(segmenter *vad.Segmenter) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx == nil {
		return false
	}
	p.prefix = segmenter.Prefix(int(partialInterval * audio.SampleRate / time.Second))
	return p.prefix != nil && !time.Now().Before(p.next)
}

func (p *Partials) take() ([]float32, context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prefix == nil || time.Now().Before(p.next) {
		return nil, nil
	}
	return slices.Clone(p.prefix), p.ctx
}

func (p *Partials) start(ctx context.Context) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil || p.prefix == nil {
		return false
	}
	p.prefix = nil
	p.next = time.Now().Add(partialInterval)
	return true
}

func (p *Partials) publish(ctx context.Context, text string, settings PhraseSettings) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil || text == p.shown {
		return
	}
	p.shown = text
	p.emit(Event{Kind: KindPartial, Original: text, SourceLang: settings.SourceLang, TargetLang: settings.TargetLang})
}
