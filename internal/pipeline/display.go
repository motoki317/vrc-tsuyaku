package pipeline

import (
	"context"
	"errors"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
)

type window struct {
	message chatbox.Message
	until   time.Time
}

type display struct {
	send        func(context.Context, string) error
	emit        func(Event)
	format      string
	visible     []window
	bubble      window
	firstID     uint64
	draftPhrase <-chan struct{}
	draftPage   string
}

func (d *display) breakJoin() { d.visible = nil; d.bubble = window{} }

func (d *display) joined(format string, m chatbox.Message) chatbox.Message {
	now := time.Now()
	for len(d.visible) > 0 && !now.Before(d.visible[0].until) {
		d.visible = d.visible[1:]
	}
	if d.format != format || d.bubble.message.SourceLang != m.SourceLang || d.bubble.message.TargetLang != m.TargetLang {
		d.breakJoin()
	}
	if len(d.visible) == 0 {
		return m
	}
	joined := d.visible[0].message
	for _, w := range d.visible[1:] {
		joined = joined.Join(w.message)
	}
	return joined.Join(m)
}

func (r result) message() chatbox.Message {
	return chatbox.Message{Original: r.original, Translation: r.translation, SourceLang: r.settings.SourceLang, TargetLang: r.settings.TargetLang}
}

func (d *display) write(ctx context.Context, ready []result) (int, error) {
	first := ready[0]
	format := first.settings.Template
	m := first.message()
	page, _, err := chatbox.Fit(format, m)
	if err != nil && d.send == nil {
		d.breakJoin()
		return 1, nil
	}
	if page == "" || err != nil {
		return 1, err
	}
	n := 1
	for _, r := range ready[1:] {
		next := r.message()
		if r.session != first.session || r.followsSkip || r.failed || r.settings.Template != format || next.SourceLang != m.SourceLang || next.TargetLang != m.TargetLang {
			break
		}
		if text, _, err := chatbox.Fit(format, next); err != nil || text == "" {
			break
		}
		joined := m.Join(next)
		text, _, err := chatbox.Fit(format, joined)
		if err != nil || text == "" {
			break
		}
		page, m = text, joined
		n++
	}
	joined := d.joined(format, m)
	if d.send != nil {
		if joined != m {
			if text, _, err := chatbox.Fit(format, joined); err == nil && text != "" {
				page = text
			} else {
				d.visible = nil
			}
		}
		if err := d.send(ctx, page); err != nil {
			return n, err
		}
	}
	shown := time.Now()
	d.format = format
	if d.send != nil {
		d.emit(Event{PhraseID: first.id, Kind: KindPage, Text: page, SourceLang: m.SourceLang, TargetLang: m.TargetLang})
	}
	for _, r := range ready[:n] {
		d.record(r, shown)
	}
	return n, nil
}

func (d *display) record(r result, shown time.Time) {
	m := r.message()
	w := window{m, shown.Add(r.settings.ReadingTime.Duration(m))}
	if d.send != nil {
		d.visible = append(d.visible, w)
	}
	if shown.Before(d.bubble.until) {
		joined := d.bubble.message.Join(m)
		if text, trimmed, err := chatbox.Fit(d.format, joined); err == nil && !trimmed && text != "" {
			d.bubble = window{joined, w.until}
			d.emit(Event{PhraseID: r.id, Kind: KindMerged, Into: d.firstID, Original: joined.Original, Text: joined.Translation, SourceLang: m.SourceLang, TargetLang: m.TargetLang})
			return
		}
	}
	d.bubble, d.firstID = w, r.id
}

func (d *display) tryPartial(r revision, send func(context.Context, string) (time.Time, error)) time.Time {
	if r.ctx.Err() != nil {
		return time.Time{}
	}
	m := chatbox.Message{Original: r.event.Original, Translation: r.event.Text, SourceLang: r.event.SourceLang, TargetLang: r.event.TargetLang}
	format := r.settings.Template
	page := chatbox.RenderPartial(format, m)
	if page == "" {
		return time.Time{}
	}
	if joined := d.joined(format, m); joined != m {
		if text := chatbox.RenderPartial(format, joined); text != "" {
			page = text
		}
	}
	if r.phraseDone == d.draftPhrase && page == d.draftPage {
		return time.Time{}
	}
	retry, err := send(r.ctx, page)
	if retry.IsZero() && !errors.Is(err, context.Canceled) {
		d.draftPhrase, d.draftPage = r.phraseDone, page
	}
	return retry
}
