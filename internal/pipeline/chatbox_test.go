package pipeline

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/chatbox"
	"github.com/motoki317/vrc-tsuyaku/internal/vad"
)

type fakeChatbox struct {
	start   time.Time
	times   []int64
	packets [][]byte
}

func (b *fakeChatbox) Write(packet []byte) (int, error) {
	b.times = append(b.times, time.Since(b.start).Milliseconds())
	b.packets = append(b.packets, packet)
	return len(packet), nil
}
func (*fakeChatbox) Close() error { return nil }

func liveStages(b *fakeChatbox) Stages {
	s := fakeStages()
	s.Partials = new(Partials)
	s.Partials.Configure(true)
	q := chatbox.NewQueue(b)
	s.Send, s.TryPartial = q.Send, q.TryPartial
	return s
}

func TestChatboxBackToBack(t *testing.T) {
	for _, join := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			b := &fakeChatbox{start: time.Now()}
			s := liveStages(b)
			var log eventLog
			s.Emit = log.emit
			phrase := "A"
			s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
				if x[len(x)-1] != 0 {
					time.Sleep(60 * time.Millisecond)
					return phrase + " draft", nil
				}
				return phrase, nil
			}
			s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) {
				time.Sleep(550 * time.Millisecond)
				return "pair", nil
			}
			s.Translate = func(_ context.Context, text string, _ PhraseSettings) (string, error) {
				time.Sleep(888 * time.Millisecond)
				if text == "A" || join {
					return strings.Repeat(text, 60), nil
				}
				return strings.Repeat(text, 80), nil
			}
			s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
				for _, name := range []string{"A", "B"} {
					phrase = name
					time.Sleep(2 * time.Second)
					if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
						return err
					}
					time.Sleep(2512 * time.Millisecond)
					if err := consume(phraseAudio(0, 16*vad.WindowSamples)); err != nil {
						return err
					}
					synctest.Wait()
				}
				return nil
			})
			if err := Run(t.Context(), s); err != nil {
				t.Fatal(err)
			}
			last := int64(13560)
			if join {
				last = 9912
			}
			if !slices.Equal(b.times, []int64{2060, 4060, 5560, last}) || !bytes.Contains(b.packets[0], []byte("A draft\x00")) || !bytes.Contains(b.packets[1], []byte("pair\x00")) {
				t.Fatalf("writes at %v: %q", b.times, b.packets)
			}
			if len(log.ofKind("sent")) != 2 || len(log.ofKind("page")) != 2 || (len(log.ofKind("merged")) == 1) != join {
				t.Fatal(log.entries)
			}
		})
	}
}

func TestChatboxFinalWinsDraftDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) {
			time.Sleep(time.Second)
			return "upgrade", nil
		}
		s.Translate = func(context.Context, string, PhraseSettings) (string, error) {
			time.Sleep(500 * time.Millisecond)
			return "final", nil
		}
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
				return err
			}
			time.Sleep(1500 * time.Millisecond)
			return consume(phraseAudio(0, 16*vad.WindowSamples))
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 2000}) || !bytes.Contains(b.packets[1], []byte("final")) {
			t.Fatal(b.times, b.packets)
		}
	})
}

func TestChatboxLatestAfterBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.Settings = func() PhraseSettings {
			return PhraseSettings{Template: "{{.Original}}", ReadingTime: chatbox.ReadingTime{Base: 2 * time.Second}}
		}
		var log eventLog
		s.Emit = log.emit
		release := make(chan struct{})
		s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
			switch phraseNumber(x) {
			case 1:
				<-release
				return strings.Repeat("a", 288), nil
			case 3:
				return "...", nil
			case 4:
				return "last", nil
			default:
				if x[len(x)-1] == 0 {
					return "", nil
				}
				if phraseNumber(x) == 63-phraseNumberWindowOffset {
					return "old", nil
				}
				return "latest", nil
			}
		}
		s.TranslatePartial = s.Translate
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			for i := 1; i <= 4; i++ {
				if err := consume(numberedPhrase(i, 16*vad.WindowSamples)); err != nil {
					return err
				}
				synctest.Wait()
			}
			close(release)
			synctest.Wait()
			for range 2 {
				if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
					return err
				}
				time.Sleep(2100 * time.Millisecond)
			}
			time.Sleep(2 * time.Second)
			return consume(phraseAudio(0, 16*vad.WindowSamples))
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 2000, 3500, 5500}) || !bytes.Contains(b.packets[3], []byte("latest")) || len(log.ofKind("skipped")) != 1 || len(log.ofKind("sent")) != 2 {
			t.Fatalf("writes at %v: %q, events %v", b.times, b.packets, log.entries)
		}
	})
}

func TestChatboxRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.TranslatePartial = func(context.Context, string, PhraseSettings) (string, error) {
			time.Sleep(100 * time.Millisecond)
			return "upgrade", nil
		}
		for run := range 2 {
			ctx, cancel := context.WithCancel(t.Context())
			s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
				if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
					return err
				}
				if run == 0 {
					time.Sleep(2100 * time.Millisecond)
				} else {
					time.Sleep(2000 * time.Millisecond)
				}
				cancel()
				return ctx.Err()
			})
			if err := Run(ctx, s); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		}
		if !slices.Equal(b.times, []int64{0, 2000, 4000}) || !bytes.Contains(b.packets[2], []byte("upgrade")) {
			t.Fatal(b.times, b.packets)
		}
	})
}

func TestChatboxReservationAcrossTranslationHandoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeChatbox{start: time.Now()}
		s := liveStages(b)
		s.Settings = func() PhraseSettings { return PhraseSettings{Template: chatbox.DefaultTemplate} }
		translated, release := make(chan struct{}), make(chan struct{})
		s.Emit = func(e Event) {
			if e.Kind == KindTranslated {
				close(translated)
				<-release
			}
		}
		s.Recognize = func(_ context.Context, x []float32, _ PhraseSettings) (string, error) {
			if x[len(x)-1] != 0 {
				return "draft", nil
			}
			if phraseNumber(x) == 1 {
				return "first", nil
			}
			return "", nil
		}
		s.Source = sourceFunc(func(_ context.Context, consume func([]float32) error) error {
			if err := consume(numberedPhrase(1, 16*vad.WindowSamples)); err != nil {
				return err
			}
			<-translated
			if err := consume(phraseAudio(63*vad.WindowSamples, 0)); err != nil {
				return err
			}
			synctest.Wait()
			close(release)
			time.Sleep(1600 * time.Millisecond)
			return consume(phraseAudio(0, 16*vad.WindowSamples))
		})
		if err := Run(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(b.times, []int64{0, 1500}) || !bytes.Contains(b.packets[0], []byte("first")) || !bytes.Contains(b.packets[1], []byte("draft")) {
			t.Fatal(b.times, b.packets)
		}
	})
}
