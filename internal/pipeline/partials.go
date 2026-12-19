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
	mu        sync.Mutex
	enabled   bool
	ctx       context.Context
	cancel    context.CancelFunc
	emit      func(Event)
	prefix    []float32
	next      time.Time
	shown     string
	supersede context.CancelFunc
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
		p.supersede = nil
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

func (p *Partials) take(priority *Priority) ([]float32, context.Context, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prefix == nil || time.Now().Before(p.next) {
		return nil, nil, nil
	}
	ctx, idle := priority.try(p.ctx)
	if idle != nil {
		return nil, nil, idle
	}
	return slices.Clone(p.prefix), ctx, nil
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

func (p *Partials) publish(ctx context.Context, text string, settings PhraseSettings, drafts chan revision) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() != nil || text == p.shown {
		return
	}
	if p.supersede != nil {
		p.supersede()
		p.supersede = nil
	}
	p.shown = text
	e := Event{Kind: KindPartial, Original: text, SourceLang: settings.SourceLang, TargetLang: settings.TargetLang}
	p.emit(e)
	if text != "" && drafts != nil {
		revisionCtx, cancel := context.WithCancel(p.ctx)
		p.supersede = cancel
		select {
		case <-drafts:
		default:
		}
		drafts <- revision{revisionCtx, e, settings}
	}
}

type revision struct {
	ctx      context.Context
	event    Event
	settings PhraseSettings
}

func (s Stages) translateDraft(r revision) {
	r.settings = r.settings.forTranslation()
	for r.ctx.Err() == nil {
		ctx, idle := s.Priority.try(r.ctx)
		if idle != nil {
			select {
			case <-idle:
			case <-r.ctx.Done():
			}
			continue
		}
		text, err := s.TranslatePartial(ctx, r.event.Original, r.settings)
		p := s.Partials
		p.mu.Lock()
		interrupted := ctx.Err() != nil
		if !interrupted && err == nil && text != "" {
			r.event.Text = text
			p.emit(r.event)
		}
		p.mu.Unlock()
		s.Priority.finish(ctx)
		if !interrupted {
			return
		}
	}
}
