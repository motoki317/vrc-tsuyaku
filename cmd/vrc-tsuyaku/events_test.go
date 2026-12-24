package main

import (
	"testing"

	"github.com/motoki317/vrc-tsuyaku/internal/config"
	"github.com/motoki317/vrc-tsuyaku/internal/pipeline"
)

func (b *events) after(id uint64) ([]event, <-chan struct{}) {
	return b.read(id, make(map[config.Flow]event))
}

func TestDraftsDoNotConsumeReplay(t *testing.T) {
	var b events
	seen := make(map[config.Flow]event)
	b.publish(config.Self, pipeline.Event{Kind: pipeline.KindPartial, Original: "first"})
	records, _ := b.read(0, seen)
	if len(records) != 1 || records[0].ID != 0 || records[0].Original != "first" {
		t.Fatal(records)
	}
	for range eventHistorySize {
		b.publish(config.Self, pipeline.Event{Kind: pipeline.KindSpeech})
		b.publish(config.Self, pipeline.Event{Kind: pipeline.KindPartial, Original: "old"})
	}
	b.publish(config.Self, pipeline.Event{Kind: pipeline.KindPartial})
	records, _ = b.read(0, seen)
	if len(records) != eventHistorySize+1 || records[eventHistorySize].Kind != pipeline.KindPartial || records[eventHistorySize].Original != "" {
		t.Fatal(records)
	}
	records, _ = b.after(0)
	if len(records) != eventHistorySize {
		t.Fatal(len(records))
	}
	for i, e := range records {
		if e.ID != uint64(i+1) || e.Kind != pipeline.KindSpeech {
			t.Fatal(e)
		}
	}
}

func TestDownloadProgressKeepsPhrases(t *testing.T) {
	var b events
	seen := make(map[config.Flow]event)
	b.publish(config.Self, pipeline.Event{Kind: pipeline.KindTranslated, Text: "phrase"})
	for range eventHistorySize {
		b.publish("", pipeline.Event{Kind: kindDownload, Text: "model"})
	}
	records, _ := b.read(0, seen)
	if len(records) != 2 || records[0].Text != "phrase" || records[1].Kind != kindDownload {
		t.Fatalf("a page that connects during a download gets %+v", records)
	}
	b.publish("", pipeline.Event{Kind: kindDownload, Text: "model"})
	if records, _ = b.read(records[0].ID, seen); len(records) != 1 || records[0].Kind != kindDownload {
		t.Fatalf("a connected page gets %+v", records)
	}
}
