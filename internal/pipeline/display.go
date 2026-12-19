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

func (d *display) show(ctx context.Context, id uint64, format string, reading chatbox.ReadingTime, m chatbox.Message) error {
	page, _, err := chatbox.Fit(format, m)
	if err != nil && d.send == nil {
		d.breakJoin()
		return nil
	}
	if page == "" || err != nil {
		return err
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
			return err
		}
	}
	shown := time.Now()
	w := window{m, shown.Add(reading.Duration(m))}
	if d.send != nil {
		d.visible = append(d.visible, w)
		d.emit(Event{PhraseID: id, Kind: KindPage, Text: page, SourceLang: m.SourceLang, TargetLang: m.TargetLang})
	}
	d.format = format
	if shown.Before(d.bubble.until) {
		joined := d.bubble.message.Join(m)
		if text, trimmed, err := chatbox.Fit(format, joined); err == nil && !trimmed && text != "" {
			d.bubble = window{joined, w.until}
			d.emit(Event{PhraseID: id, Kind: KindMerged, Into: d.firstID, Original: joined.Original, Text: joined.Translation, SourceLang: m.SourceLang, TargetLang: m.TargetLang})
			return nil
		}
	}
	d.bubble, d.firstID = w, id
	return nil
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
