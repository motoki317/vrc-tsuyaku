package main

import (
	"sync"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/config"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
	"github.com/motoki317/vrc-tsuyaku/internal/pipeline"
)

// eventHistorySize bounds the in-memory replay while giving a reconnecting page recent phrases.
const eventHistorySize = 256

const (
	// kindState carries the new flow or instance state, with empty text when the instance starts.
	kindState pipeline.Kind = "state"
	// kindSettings carries whether the app saved settings, loaded an external edit, or changed settings only in memory.
	kindSettings pipeline.Kind = "settings"
	kindChatbox  pipeline.Kind = "chatbox"
	// kindDownload tells the page to read the state of the downloads again.
	kindDownload pipeline.Kind = "download"
	// kindUpdate carries the result of the update check.
	kindUpdate pipeline.Kind = "update"
	// kindExit omits text and ends the stream when the app begins shutdown.
	kindExit pipeline.Kind = "exit"
)

type event struct {
	ID        uint64      `json:"id"`
	Time      time.Time   `json:"time"`
	Flow      config.Flow `json:"flow,omitempty"`
	Operation flowAction  `json:"operation,omitempty"`
	pipeline.Event
}

// events keeps transcripts in memory only.
type events struct {
	mu      sync.Mutex
	history []event
	// latest holds the draft of each flow, and the download refresh under the empty flow.
	// They change too often to share the replay with phrases.
	latest  map[config.Flow]event
	next    uint64
	changed chan struct{}
}

func (b *events) publish(flow config.Flow, e pipeline.Event) {
	b.publishEvent(event{Flow: flow, Event: e})
}

func (b *events) publishEvent(e event) {
	if e.Kind == pipeline.KindError && e.Code == "" {
		e.Code = errcode.Unknown
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	e.Time = time.Now()
	if e.Kind == pipeline.KindPartial || e.Kind == kindDownload {
		if b.latest == nil {
			b.latest = make(map[config.Flow]event)
		}
		b.latest[e.Flow] = e
	} else {
		b.next++
		e.ID = b.next
		b.history = append(b.history, e)
		if len(b.history) > eventHistorySize {
			copy(b.history, b.history[len(b.history)-eventHistorySize:])
			b.history = b.history[:eventHistorySize]
		}
	}
	if b.changed != nil {
		close(b.changed)
	}
	b.changed = make(chan struct{})
}

func (b *events) read(id uint64, seen map[config.Flow]event) ([]event, <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	var result []event
	for _, e := range b.history {
		if e.ID > id {
			result = append(result, e)
		}
	}
	if len(result) > 0 && result[0].ID > id+1 {
		clear(seen)
	}
	for flow, e := range b.latest {
		if e != seen[flow] && (e.Kind == kindDownload || e.Original != "" || seen[flow].Original != "") {
			result = append(result, e)
			seen[flow] = e
		}
	}
	return result, b.changed
}

func (a *app) emit(flow config.Flow, kind pipeline.Kind, text string) {
	a.events.publish(flow, pipeline.Event{Kind: kind, Text: text})
}

func (a *app) emitError(err error) {
	a.events.publish("", pipeline.Event{Kind: pipeline.KindError, Code: errcode.Of(err), Text: withDataDirHint(err).Error()})
}
